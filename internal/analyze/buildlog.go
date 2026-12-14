package analyze

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	tsRe       = regexp.MustCompile(`\[(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2})\.(\d+)\]`)
	spawnRe    = regexp.MustCompile(`\$ .*fccompile_external\.exe -i `)
	exitRe     = regexp.MustCompile(`fccompile exited with code (\d+)`)
	runtimeRe  = regexp.MustCompile(`RuntimeDataUrl:`)
	packagesRe = regexp.MustCompile(`load cache /packages/`)
	buildRe    = regexp.MustCompile(`build game`)
)

// Signatures are the warn/error markers the v2 patches suppress.
var Signatures = []string{
	"Send UpdateResourceByData to Unity",
	"MapLoadingProgress",
	"Failed to create CustomUI",
	"invalid wire type",
	"updateCommandTrackers",
	"[patchmod]",
}

// SegFloat marshals like Python's round(x, 1) float JSON: always one
// decimal place (20.0, 3.4).
type SegFloat float64

func (f SegFloat) MarshalJSON() ([]byte, error) {
	return []byte(strconv.FormatFloat(float64(f), 'f', 1, 64)), nil
}

func (f SegFloat) String() string {
	return strconv.FormatFloat(float64(f), 'f', 1, 64)
}

func round1(v float64) SegFloat {
	return SegFloat(math.Round(v*10) / 10)
}

type sigCount struct {
	Name  string
	Count int
}

// Segment is one spawn segment in the build-log analysis.
type Segment struct {
	Spawn              int       `json:"spawn"`
	Start              string    `json:"start"`
	DurS               *SegFloat `json:"dur_s"`
	Code               *string   `json:"code"`
	GapFromPrevExitS   *SegFloat `json:"gap_from_prev_exit_s,omitempty"`
	ExitToRuntimeS     *SegFloat `json:"exit_to_runtime_s,omitempty"`
	RuntimeToPackagesS *SegFloat `json:"runtime_to_packages_s,omitempty"`
}

// FileResult is the per-file analysis (JSON field order mirrors the
// Python dict).
type FileResult struct {
	File                    string     `json:"file"`
	Lines                   int        `json:"lines"`
	Spawns                  int        `json:"spawns"`
	BuildGameLinesInFileLog int        `json:"build_game_lines_in_file_log"`
	Signatures              []sigCount `json:"signatures"`
	Segments                []Segment  `json:"segments"`
}

func (r FileResult) MarshalJSON() ([]byte, error) {
	// Preserve Python dict key order and the signatures mapping order
	// (first-seen) in JSON output.
	sigObj := orderedSigObject(r.Signatures)
	return marshalOrdered([]fieldKV{
		{"file", r.File},
		{"lines", r.Lines},
		{"spawns", r.Spawns},
		{"build_game_lines_in_file_log", r.BuildGameLinesInFileLog},
		{"signatures", sigObj},
		{"segments", r.Segments},
	})
}

type fieldKV struct {
	key string
	val any
}

func marshalOrdered(fields []fieldKV) ([]byte, error) {
	var buf strings.Builder
	buf.WriteString("{")
	for i, f := range fields {
		if i > 0 {
			buf.WriteString(",")
		}
		keyJSON, _ := json.Marshal(f.key)
		valJSON, err := marshalValue(f.val)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&buf, "\n  %s: %s", keyJSON, valJSON)
	}
	buf.WriteString("\n}")
	// Indentation of nested values is handled by the outer encoder in
	// MarshalIndent mode; here we produce compact-ish ordered JSON and
	// let callers re-indent via json.Indent if they need pretty output.
	return []byte(buf.String()), nil
}

// orderedSigObject renders signatures as an ordered JSON object via a
// raw-message wrapper.
type sigObject []sigCount

func (s sigObject) MarshalJSON() ([]byte, error) {
	var buf strings.Builder
	buf.WriteString("{")
	for i, sc := range s {
		if i > 0 {
			buf.WriteString(",")
		}
		keyJSON, _ := json.Marshal(sc.Name)
		fmt.Fprintf(&buf, "%s:%d", keyJSON, sc.Count)
	}
	buf.WriteString("}")
	return []byte(buf.String()), nil
}

func orderedSigObject(sigs []sigCount) sigObject { return sigObject(sigs) }

func marshalValue(v any) ([]byte, error) {
	switch t := v.(type) {
	case string:
		return json.Marshal(t)
	case int:
		return []byte(strconv.Itoa(t)), nil
	case []Segment:
		var buf strings.Builder
		buf.WriteString("[")
		for i, seg := range t {
			if i > 0 {
				buf.WriteString(",")
			}
			b, err := json.Marshal(seg)
			if err != nil {
				return nil, err
			}
			buf.Write(b)
		}
		buf.WriteString("]")
		return []byte(buf.String()), nil
	default:
		return json.Marshal(v)
	}
}

// formatPyDateTime mirrors Python str(datetime): fractional seconds
// (6-digit microseconds) are omitted when zero.
func formatPyDateTime(t time.Time) string {
	base := t.Format("2006-01-02 15:04:05")
	if micro := t.Nanosecond() / 1000; micro != 0 {
		return fmt.Sprintf("%s.%06d", base, micro)
	}
	return base
}

func parseTS(line string) (time.Time, bool) {
	m := tsRe.FindStringSubmatch(line)
	if m == nil {
		return time.Time{}, false
	}
	frac := (m[2] + "000")[:3]
	ms, _ := strconv.Atoi(frac)
	t, err := time.ParseInLocation("2006-01-02 15:04:05.999", m[1]+"."+fmt.Sprintf("%03d", ms), time.Local)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

type spawnRec struct {
	start time.Time
	exit  *time.Time
	code  *string
}

// AnalyzeFile parses one FE log and returns per-spawn timing segments
// plus signature counts.
func AnalyzeFile(path string) (FileResult, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return FileResult{}, err
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if len(raw) == 0 {
		lines = []string{}
	}
	var spawns []*spawnRec
	var openSpawn *spawnRec
	var runtimeMarks, packagesMarks, buildMarks []time.Time
	counts := map[string]int{}
	var countOrder []string
	for _, line := range lines {
		for _, sig := range Signatures {
			if strings.Contains(line, sig) {
				if counts[sig] == 0 {
					countOrder = append(countOrder, sig)
				}
				counts[sig]++
			}
		}
		ts, ok := parseTS(line)
		if !ok {
			continue
		}
		if spawnRe.MatchString(line) {
			openSpawn = &spawnRec{start: ts}
			spawns = append(spawns, openSpawn)
		} else if m := exitRe.FindStringSubmatch(line); m != nil {
			if openSpawn != nil && openSpawn.exit == nil {
				t := ts
				openSpawn.exit = &t
				code := m[1]
				openSpawn.code = &code
				openSpawn = nil
			}
		}
		if runtimeRe.MatchString(line) {
			runtimeMarks = append(runtimeMarks, ts)
		}
		if packagesRe.MatchString(line) {
			packagesMarks = append(packagesMarks, ts)
		}
		if buildRe.MatchString(line) {
			buildMarks = append(buildMarks, ts)
		}
	}
	var segments []Segment
	for i, s := range spawns {
		seg := Segment{
			Spawn: i + 1,
			Start: formatPyDateTime(s.start),
			Code:  s.code,
		}
		if s.exit != nil {
			d := round1(s.exit.Sub(s.start).Seconds())
			seg.DurS = &d
		}
		if i > 0 && spawns[i-1].exit != nil {
			g := round1(s.start.Sub(*spawns[i-1].exit).Seconds())
			seg.GapFromPrevExitS = &g
		}
		if s.exit != nil {
			var nxtRuntime *time.Time
			for _, r := range runtimeMarks {
				if !r.Before(*s.exit) {
					rr := r
					nxtRuntime = &rr
					break
				}
			}
			if nxtRuntime != nil {
				v := round1(nxtRuntime.Sub(*s.exit).Seconds())
				seg.ExitToRuntimeS = &v
				for _, p := range packagesMarks {
					if !p.Before(*nxtRuntime) {
						pv := round1(p.Sub(*nxtRuntime).Seconds())
						seg.RuntimeToPackagesS = &pv
						break
					}
				}
			}
		}
		segments = append(segments, seg)
	}
	if segments == nil {
		segments = []Segment{}
	}
	var sigs []sigCount
	for _, s := range countOrder {
		sigs = append(sigs, sigCount{Name: s, Count: counts[s]})
	}
	if sigs == nil {
		sigs = []sigCount{}
	}
	return FileResult{
		File:                    path,
		Lines:                   len(lines),
		Spawns:                  len(spawns),
		BuildGameLinesInFileLog: len(buildMarks),
		Signatures:              sigs,
		Segments:                segments,
	}, nil
}

// DefaultBuildLogPaths returns the newest 3 FE logs.
func DefaultBuildLogPaths() []string {
	home, _ := os.UserHomeDir()
	logdir := filepath.Join(home, "AppData", "Roaming", "FE", "logs")
	if info, err := os.Stat(logdir); err != nil || !info.IsDir() {
		logdir = filepath.Join(os.Getenv("APPDATA"), "FE", "logs")
	}
	matches, _ := filepath.Glob(filepath.Join(logdir, "*.log"))
	type timed struct {
		path string
		mt   time.Time
	}
	var list []timed
	for _, p := range matches {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			list = append(list, timed{p, info.ModTime()})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].mt.After(list[j].mt) })
	var out []string
	for i, t := range list {
		if i >= 3 {
			break
		}
		out = append(out, t.path)
	}
	return out
}

// AnalyzeBuildLogs mirrors analyze_build_log.main: prints per-file
// segments and signatures, optionally writes JSON. Returns 0.
func AnalyzeBuildLogs(paths []string, jsonOut string, out io.Writer, errOut io.Writer) int {
	if errOut == nil {
		errOut = out
	}
	if len(paths) == 0 {
		paths = DefaultBuildLogPaths()
	}
	var results []FileResult
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			fmt.Fprintf(errOut, "WARN not found: %s\n", p)
			continue
		}
		r, err := AnalyzeFile(p)
		if err != nil {
			fmt.Fprintf(errOut, "WARN cannot analyse %s: %v\n", p, err)
			continue
		}
		results = append(results, r)
		fmt.Fprintf(out, "== %s (%d lines, %d spawns, build-game-lines=%d)\n",
			filepath.Base(p), r.Lines, r.Spawns, r.BuildGameLinesInFileLog)
		for _, seg := range r.Segments {
			dur := "None"
			if seg.DurS != nil {
				dur = seg.DurS.String()
			}
			code := "None"
			if seg.Code != nil {
				code = *seg.Code
			}
			startClock := seg.Start
			if len(startClock) >= 19 {
				startClock = startClock[11:19]
			}
			bits := []string{fmt.Sprintf("spawn#%d @%s dur=%ss code=%s", seg.Spawn, startClock, dur, code)}
			if seg.GapFromPrevExitS != nil {
				bits = append(bits, fmt.Sprintf("gap_from_prev_exit_s=%ss", seg.GapFromPrevExitS.String()))
			}
			if seg.ExitToRuntimeS != nil {
				bits = append(bits, fmt.Sprintf("exit_to_runtime_s=%ss", seg.ExitToRuntimeS.String()))
			}
			if seg.RuntimeToPackagesS != nil {
				bits = append(bits, fmt.Sprintf("runtime_to_packages_s=%ss", seg.RuntimeToPackagesS.String()))
			}
			fmt.Fprintf(out, "   %s\n", strings.Join(bits, "  "))
		}
		var sigParts []string
		sortedSigs := append([]sigCount{}, r.Signatures...)
		sort.Slice(sortedSigs, func(i, j int) bool { return sortedSigs[i].Name < sortedSigs[j].Name })
		for _, s := range sortedSigs {
			sigParts = append(sigParts, fmt.Sprintf("%s=%d", s.Name, s.Count))
		}
		sigText := strings.Join(sigParts, ", ")
		if sigText == "" {
			sigText = "(none)"
		}
		fmt.Fprintf(out, "   signatures: %s\n", sigText)
	}
	if jsonOut != "" {
		data, err := marshalResults(results)
		if err == nil {
			_ = os.WriteFile(jsonOut, data, 0o644)
			fmt.Fprintf(out, "wrote %s\n", jsonOut)
		}
	}
	return 0
}

func marshalResults(results []FileResult) ([]byte, error) {
	// Build via ordered objects then re-indent for stable formatting.
	var buf strings.Builder
	buf.WriteString("[")
	for i, r := range results {
		if i > 0 {
			buf.WriteString(",")
		}
		b, err := marshalOrdered([]fieldKV{
			{"file", r.File},
			{"lines", r.Lines},
			{"spawns", r.Spawns},
			{"build_game_lines_in_file_log", r.BuildGameLinesInFileLog},
			{"signatures", orderedSigObject(r.Signatures)},
			{"segments", r.Segments},
		})
		if err != nil {
			return nil, err
		}
		buf.Write(b)
	}
	buf.WriteString("]")
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, []byte(buf.String()), "", "  "); err != nil {
		return []byte(buf.String()), nil
	}
	return pretty.Bytes(), nil
}

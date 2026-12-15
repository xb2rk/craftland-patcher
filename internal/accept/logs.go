// Package accept implements the app.asar acceptance checkers,
// ported from the former Python acceptance checkers
// (asar-patches/acceptance/, pre-move). Both are read-only with respect to the project;
// the packages snapshot is the only file written (to a caller path).
package accept

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Marker is the registration suffix key (sic: REGISTERATION).
const Marker = "EDITOR_GEN_RESOURCE_REGISTERATION_ID"

var (
	suffixRe    = regexp.MustCompile(`EDITOR_GEN_RESOURCE_REGISTERATION_ID([A-Za-z0-9_-]+)`)
	suffixReTxt = suffixRe
)

// CompiledMaxBytes bounds compiled blobs scanned for the suffix.
const CompiledMaxBytes = 6 * 1024 * 1024

// Patterns are the literal, case-sensitive log counters.
var Patterns = []string{
	"Send UpdateResourceByData",
	"load cache",
	"[tier3]",
	"GameDataSplitter",
	"Failed to read cache",
	"no prefab registered",
	Marker,
	"Map not initialized",
}

var examplePatterns = func() []string {
	var out []string
	for _, p := range Patterns {
		if p != "Send UpdateResourceByData" && p != "load cache" {
			out = append(out, p)
		}
	}
	return out
}()

var riskPatterns = []string{"Failed to read cache", "no prefab registered", "Map not initialized"}

// LocalISO formats a timestamp as local ISO time (seconds).
func LocalISO(t time.Time) string {
	return t.Local().Format("2006-01-02T15:04:05-07:00")
}

// LatestFELog returns the newest FE log under %APPDATA%\FE\logs, or "".
func LatestFELog() string {
	appdata := os.Getenv("APPDATA")
	if appdata == "" {
		home, _ := os.UserHomeDir()
		appdata = filepath.Join(home, "AppData", "Roaming")
	}
	logDir := filepath.Join(appdata, "FE", "logs")
	entries, err := filepath.Glob(filepath.Join(logDir, "*.log"))
	if err != nil {
		return ""
	}
	best := ""
	var bestTime time.Time
	for _, p := range entries {
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			continue
		}
		if best == "" || info.ModTime().After(bestTime) {
			best, bestTime = p, info.ModTime()
		}
	}
	return best
}

// AnalyseLogText counts marker patterns and extracts the first
// example line per diagnostic pattern (240-char cap, stripped).
func AnalyseLogText(text string) (map[string]int, map[string]string) {
	counts := map[string]int{}
	for _, p := range Patterns {
		counts[p] = strings.Count(text, p)
	}
	examples := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		for _, p := range examplePatterns {
			if _, done := examples[p]; !done && strings.Contains(line, p) {
				s := strings.TrimSpace(line)
				if runes := []rune(s); len(runes) > 240 {
					s = string(runes[:240])
				}
				examples[p] = s
			}
		}
		if len(examples) == len(examplePatterns) {
			break
		}
	}
	return counts, examples
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func counterString(m map[string]int) string {
	var parts []string
	for _, s := range sortedKeys(m) {
		parts = append(parts, fmt.Sprintf("%sx%d", s, m[s]))
	}
	return strings.Join(parts, ", ")
}

// SuffixFromSymbol extracts the registration suffix from EditorGenSymbol.json.
func SuffixFromSymbol(project string) (suffix, note string) {
	path := filepath.Join(project, "Temp", "UGCLanguage", "editorGen", "EditorGenSymbol.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Sprintf("MISSING (%s)", path)
		}
		return "", fmt.Sprintf("UNREADABLE (%s): %v", path, err)
	}
	m := suffixReTxt.FindSubmatch(data)
	if m == nil {
		return "", fmt.Sprintf("marker not found in %s", path)
	}
	info, _ := os.Stat(path)
	return string(m[1]), fmt.Sprintf("%s mtime=%s", path, LocalISO(info.ModTime()))
}

// SuffixesFromCompiled collects suffixes from compiled blobs < 6MB.
func SuffixesFromCompiled(project string) (map[string]int, int, int, string) {
	folder := filepath.Join(project, "Temp", "UGCLanguage", "compiled")
	entries, err := os.ReadDir(folder)
	if err != nil {
		return map[string]int{}, 0, 0, fmt.Sprintf("MISSING (%s)", folder)
	}
	counter := map[string]int{}
	scanned, withMarker := 0, 0
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		path := filepath.Join(folder, name)
		info, err := os.Stat(path)
		if err != nil || info.Size() >= CompiledMaxBytes {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		scanned++
		found := suffixRe.FindAllSubmatch(data, -1)
		if len(found) > 0 {
			withMarker++
			for _, f := range found {
				counter[string(f[1])]++
			}
		}
	}
	note := fmt.Sprintf("%s files_scanned(<6MB)=%d files_with_marker=%d", folder, scanned, withMarker)
	if scanned == 0 {
		note += " (empty: compile in progress or not compiled yet -> INCONCLUSIVE, re-check later)"
	}
	return counter, scanned, withMarker, note
}

func readVarint(data []byte, pos *int) (uint64, error) {
	var result uint64
	var shift uint
	for *pos < len(data) {
		b := data[*pos]
		*pos++
		result |= uint64(b&0x7F) << shift
		if b&0x80 == 0 {
			return result, nil
		}
		shift += 7
	}
	return 0, fmt.Errorf("truncated varint")
}

// ProtobufField2Payload returns the bytes of the first top-level
// field 2 (length-delimited), or nil when absent.
func ProtobufField2Payload(data []byte) ([]byte, error) {
	pos := 0
	for pos < len(data) {
		tag, err := readVarint(data, &pos)
		if err != nil {
			return nil, err
		}
		fieldNo := tag >> 3
		wire := tag & 7
		switch wire {
		case 0:
			if _, err := readVarint(data, &pos); err != nil {
				return nil, err
			}
		case 2:
			length, err := readVarint(data, &pos)
			if err != nil {
				return nil, err
			}
			if pos+int(length) > len(data) {
				return nil, fmt.Errorf("field 2 length exceeds file size")
			}
			if fieldNo == 2 {
				return data[pos : pos+int(length)], nil
			}
			pos += int(length)
		case 1:
			pos += 8
		case 5:
			pos += 4
		default:
			return nil, fmt.Errorf("unsupported wire type %d", wire)
		}
	}
	return nil, nil
}

// SuffixesFromFEFile returns suffix counts from gunzipped field 2.
func SuffixesFromFEFile(path string) (map[string]int, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	payload, err := ProtobufField2Payload(data)
	if err != nil {
		return nil, "", err
	}
	if payload == nil {
		return nil, "", fmt.Errorf("no protobuf field 2 found")
	}
	if len(payload) < 2 || payload[0] != 0x1f || payload[1] != 0x8b {
		hexPrefix := ""
		for _, b := range payload[:min(4, len(payload))] {
			hexPrefix += fmt.Sprintf("%02x", b)
		}
		return nil, "", fmt.Errorf("field 2 payload is not gzip (first bytes %s)", hexPrefix)
	}
	raw, err := gunzipBytes(payload)
	if err != nil {
		return nil, "", err
	}
	counter := map[string]int{}
	total := 0
	for _, f := range suffixRe.FindAllSubmatch(raw, -1) {
		counter[string(f[1])]++
		total++
	}
	info, _ := os.Stat(path)
	detail := fmt.Sprintf("size=%d mtime=%s field2_gzip_bytes=%d gunzipped_bytes=%d marker_occurrences=%d",
		info.Size(), LocalISO(info.ModTime()), len(payload), len(raw), total)
	return counter, detail, nil
}

func gunzipBytes(data []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

// FECandidates lists FEUserLevelData.bytes candidates under Temp/*.
func FECandidates(project string) []string {
	tempDir := filepath.Join(project, "Temp")
	if info, err := os.Stat(tempDir); err != nil || !info.IsDir() {
		return nil
	}
	matches, _ := filepath.Glob(filepath.Join(tempDir, "*", "FEUserLevelData.bytes"))
	sort.Strings(matches)
	return matches
}

// CheckSuffixes prints the suffix section and returns (verdict, exitCode).
func CheckSuffixes(project string, out io.Writer) (string, int) {
	fmt.Fprintf(out, "SUFFIX CHECK project=%s\n", project)
	symbolSuffix, symbolNote := SuffixFromSymbol(project)
	symbolShown := symbolSuffix
	if symbolShown == "" {
		symbolShown = "-"
	}
	fmt.Fprintf(out, "  [1] EditorGenSymbol.json : suffix=%s  (%s)\n", symbolShown, symbolNote)

	compCounter, _, _, compNote := SuffixesFromCompiled(project)
	compStr := counterString(compCounter)
	if compStr == "" {
		compStr = "-"
	}
	fmt.Fprintf(out, "  [2] compiled blobs       : suffixes={%s}  (%s)\n", compStr, compNote)

	candidates := FECandidates(project)
	type feResult struct {
		counter map[string]int
		detail  string
		errText string
	}
	feResults := map[string]feResult{}
	for _, p := range candidates {
		counter, detail, err := SuffixesFromFEFile(p)
		if err != nil {
			feResults[p] = feResult{errText: "ERROR: " + err.Error()}
		} else {
			feResults[p] = feResult{counter: counter, detail: detail}
		}
	}
	debugPath := filepath.Join(project, "Temp", "Debug", "FEUserLevelData.bytes")
	var primary string
	if r, ok := feResults[debugPath]; ok && r.errText == "" {
		primary = debugPath
	} else if len(candidates) > 0 {
		var bestTime time.Time
		for _, p := range candidates {
			if feResults[p].errText != "" {
				continue
			}
			info, err := os.Stat(p)
			if err != nil {
				continue
			}
			if primary == "" || info.ModTime().After(bestTime) {
				primary, bestTime = p, info.ModTime()
			}
		}
	}
	if primary != "" {
		r := feResults[primary]
		feStr := counterString(r.counter)
		if feStr == "" {
			feStr = "- (marker not found)"
		}
		fmt.Fprintf(out, "  [3] FEUserLevelData primary: suffixes={%s}  (%s; %s)\n", feStr, primary, r.detail)
	} else {
		fmt.Fprintln(out, "  [3] FEUserLevelData primary: -  (no readable FEUserLevelData.bytes under Temp\\<Variant>\\)")
	}

	if len(candidates) > 1 {
		fmt.Fprintln(out, "      FE variants (info only; packaging snapshots may legitimately be stale):")
		for _, p := range candidates {
			r := feResults[p]
			variant := filepath.Base(filepath.Dir(p))
			if r.errText != "" {
				fmt.Fprintf(out, "        %s: %s\n", variant, r.errText)
			} else {
				suffixes := strings.Join(sortedKeys(r.counter), ", ")
				if suffixes == "" {
					suffixes = "-"
				}
				stale := ""
				if p != primary {
					stale = " stale-info"
				}
				fmt.Fprintf(out, "        %s: suffixes={%s}%s\n", variant, suffixes, stale)
			}
		}
	}

	symbolSet := map[string]bool{}
	if symbolSuffix != "" {
		symbolSet[symbolSuffix] = true
	}
	primarySet := map[string]bool{}
	if primary != "" {
		for s := range feResults[primary].counter {
			primarySet[s] = true
		}
	}
	sources := []struct {
		name string
		vals map[string]bool
	}{
		{"EditorGenSymbol.json", symbolSet},
		{"compiled", counterKeysSet(compCounter)},
		{"FEUserLevelData(Debug/primary)", primarySet},
	}
	var missing []string
	for _, s := range sources {
		if len(s.vals) == 0 {
			missing = append(missing, s.name)
		}
	}
	if len(missing) > 0 {
		fmt.Fprintf(out, "  VERDICT: INCONCLUSIVE (missing source(s): %s; do not Run on this evidence - wait for compile to finish / close the editor and re-check)\n", strings.Join(missing, ", "))
		return "INCONCLUSIVE", 1
	}
	distinct := map[string]bool{}
	for _, s := range sources {
		for v := range s.vals {
			distinct[v] = true
		}
	}
	if len(distinct) == 1 {
		only := sortedKeysBool(distinct)[0]
		fmt.Fprintf(out, "  VERDICT: MATCH (all three sources agree on suffix '%s')\n", only)
		return "MATCH", 0
	}
	var details []string
	for _, s := range sources {
		details = append(details, fmt.Sprintf("%s={%s}", s.name, strings.Join(sortedKeysBool(s.vals), ", ")))
	}
	fmt.Fprintf(out, "  VERDICT: MISMATCH (%s) - DO NOT Run; regenerate compile+export in one generation, then re-check\n", strings.Join(details, "; "))
	return "MISMATCH", 1
}

func counterKeysSet(m map[string]int) map[string]bool {
	out := map[string]bool{}
	for k := range m {
		out[k] = true
	}
	return out
}

func sortedKeysBool(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// LogsOptions configures RunLogs.
type LogsOptions struct {
	LogPath string
	Project string
	Out     io.Writer
	ErrOut  io.Writer
}

// RunLogs mirrors check_logs.main: returns process exit code.
func RunLogs(opts LogsOptions) int {
	out := opts.Out
	if out == nil {
		out = io.Discard
	}
	errOut := opts.ErrOut
	if errOut == nil {
		errOut = io.Discard
	}
	project := ""
	if opts.Project != "" {
		expanded := expandUser(opts.Project)
		if info, err := os.Stat(expanded); err != nil || !info.IsDir() {
			fmt.Fprintf(errOut, "ERROR: project folder not found: %s\n", expanded)
			return 2
		}
		if resolved, err := filepath.Abs(expanded); err == nil {
			project = resolved
		} else {
			project = expanded
		}
	}
	logPath := opts.LogPath
	if logPath != "" {
		logPath = filepath.Clean(expandUser(logPath))
	} else {
		logPath = LatestFELog()
	}
	var raw []byte
	if logPath == "" {
		fmt.Fprintln(errOut, "ERROR: FE log not found: (no *.log under %APPDATA%\\FE\\logs)")
		return 2
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Fprintf(errOut, "ERROR: FE log not found: %s\n", logPath)
			return 2
		}
		fmt.Fprintf(errOut, "ERROR: cannot read log %s: %v\n", logPath, err)
		return 2
	}
	raw = data
	text := decodeUTF8Ignore(raw)
	info, _ := os.Stat(logPath)
	fmt.Fprintf(out, "LOG %s size=%d mtime=%s\n", logPath, len(raw), LocalISO(info.ModTime()))
	fmt.Fprintln(out, "PATTERN COUNTS (literal, case-sensitive):")
	counts, examples := AnalyseLogText(text)
	for _, pat := range Patterns {
		fmt.Fprintf(out, "  %s: %d\n", pat, counts[pat])
	}
	for _, pat := range examplePatterns {
		if ex, ok := examples[pat]; ok {
			fmt.Fprintf(out, "  example[%s]: %s\n", pat, ex)
		}
	}
	var risk []string
	for _, p := range riskPatterns {
		if counts[p] > 0 {
			risk = append(risk, fmt.Sprintf("%s=%d", p, counts[p]))
		}
	}
	tier3Example := examples["[tier3]"]
	if strings.Contains(strings.ToLower(tier3Example), "fail") {
		risk = append(risk, "[tier3] failure example (see above)")
	}
	if len(risk) > 0 {
		fmt.Fprintf(out, "RISK FLAGS present: %s  (check example timestamps are inside the Run window before judging the round)\n", strings.Join(risk, ", "))
	} else {
		fmt.Fprintln(out, "RISK FLAGS: none (Failed to read cache / no prefab registered / Map not initialized all 0, no [tier3] failure example)")
	}
	if counts["[tier3]"] > 0 && !strings.Contains(strings.ToLower(tier3Example), "fail") {
		fmt.Fprintln(out, "NOTE: [tier3] lines present - inspect the example above; failures are a FAIL for the tier3 round.")
	}
	if project == "" {
		fmt.Fprintln(out, "SUFFIX CHECK: SKIPPED (pass --project <path> to enable)")
		return 0
	}
	_, code := CheckSuffixes(project, out)
	return code
}

// decodeUTF8Ignore mirrors Python bytes.decode("utf-8", "ignore").
func decodeUTF8Ignore(data []byte) string {
	var b strings.Builder
	s := string(data)
	for _, r := range s {
		if r == '\uFFFD' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func expandUser(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, _ := os.UserHomeDir()
		if len(p) == 1 {
			return home
		}
		return filepath.Join(home, p[2:])
	}
	if strings.HasPrefix(p, "%USERPROFILE%") {
		home, _ := os.UserHomeDir()
		rest := strings.TrimPrefix(p, "%USERPROFILE%")
		rest = strings.TrimPrefix(rest, `\`)
		rest = strings.TrimPrefix(rest, "/")
		if rest == "" {
			return home
		}
		return filepath.Join(home, filepath.FromSlash(rest))
	}
	return p
}

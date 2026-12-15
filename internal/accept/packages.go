package accept

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// SidecarSuffix is the atlas sidecar suffix counted by the checker.
const SidecarSuffix = ".fp.json"

// FileRecord is one inventory entry (rel_path, size, sha256, mtime_utc).
type FileRecord struct {
	RelPath  string  `json:"rel_path"`
	Size     int64   `json:"size"`
	SHA256   *string `json:"sha256"`
	MtimeUTC string  `json:"mtime_utc"`
}

// FileError is one unreadable-file inventory error.
type FileError struct {
	RelPath string `json:"rel_path"`
	Error   string `json:"error"`
}

// SidecarStats summarises .fp.json coverage.
type SidecarStats struct {
	FPJSONCount                   int      `json:"fp_json_count"`
	FPJSONInPackages              int      `json:"fp_json_in_packages"`
	FPJSONInAtlas                 int      `json:"fp_json_in_atlas"`
	PackagesPayloadCount          int      `json:"packages_payload_count"`
	PackagesPayloadWithoutSidecar []string `json:"packages_payload_without_sidecar"`
	AtlasPckCount                 int      `json:"atlas_pck_count"`
	AtlasPckWithoutSidecar        []string `json:"atlas_pck_without_sidecar"`
}

// AreaCounts summarises entries per top-level area, in Python order.
type AreaCounts struct {
	Packages int `json:"Cache/packages"`
	Atlas    int `json:"Cache/Atlas"`
}

// Snapshot is the check_packages snapshot document (schema_version 1,
// readable by both the Python and Go compare implementations).
type Snapshot struct {
	SchemaVersion int    `json:"schema_version"`
	Tool          string `json:"tool"`
	CreatedAtUTC  string `json:"created_at_utc"`
	Project       string `json:"project"`
	Options       struct {
		NoHash               bool `json:"no_hash"`
		IncludeAllAtlasFiles bool `json:"include_all_atlas_files"`
	} `json:"options"`
	MissingScopes []string    `json:"missing_scopes"`
	Errors        []FileError `json:"errors"`
	Summary       struct {
		FileCount  int        `json:"file_count"`
		TotalBytes int64      `json:"total_bytes"`
		ByArea     AreaCounts `json:"by_area"`
		SidecarStats
	} `json:"summary"`
	Files []FileRecord `json:"files"`
}

// IsoUTC formats mtime as UTC ISO like Python's iso_utc: fractional
// microseconds are printed (6 digits) only when nonzero.
func IsoUTC(t time.Time) string {
	// Match stat.st_mtime (float seconds) followed by datetime.fromtimestamp
	// rounding to the nearest microsecond, including carry into the next second.
	seconds, fraction := math.Modf(float64(t.Unix()) + float64(t.Nanosecond())/1e9)
	u := time.Unix(int64(seconds), int64(math.RoundToEven(fraction*1e6))*1000).UTC()
	base := u.Format("2006-01-02T15:04:05")
	micro := u.Nanosecond() / 1000
	if micro != 0 {
		return fmt.Sprintf("%s.%06dZ", base, micro)
	}
	return base + "Z"
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.CopyBuffer(h, f, make([]byte, 1024*1024)); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func iterFiles(project string, includeAllAtlas bool) [][2]string {
	var out [][2]string
	collect := func(root, area string, keep func(name string) bool) {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if keep(d.Name()) {
				out = append(out, [2]string{path, area})
			}
			return nil
		})
	}
	packages := filepath.Join(project, "Cache", "packages")
	if info, err := os.Stat(packages); err == nil && info.IsDir() {
		collect(packages, "Cache/packages", func(string) bool { return true })
	}
	atlas := filepath.Join(project, "Cache", "Atlas")
	if info, err := os.Stat(atlas); err == nil && info.IsDir() {
		collect(atlas, "Cache/Atlas", func(name string) bool {
			return includeAllAtlas || strings.HasSuffix(name, ".pck") || strings.HasSuffix(name, ".pck.fp.json")
		})
	}
	return out
}

// Inventory builds the package/atlas inventory for a project.
func Inventory(project string, noHash, includeAllAtlas bool) ([]FileRecord, []FileError, []string) {
	var missing []string
	for _, sub := range []string{"Cache/packages", "Cache/Atlas"} {
		if info, err := os.Stat(filepath.Join(project, filepath.FromSlash(sub))); err != nil || !info.IsDir() {
			missing = append(missing, sub)
		}
	}
	files := []FileRecord{}
	errs := []FileError{}
	if len(missing) == 2 {
		return files, errs, missing
	}
	for _, pair := range iterFiles(project, includeAllAtlas) {
		path := pair[0]
		rel, rerr := filepath.Rel(project, path)
		if rerr != nil {
			continue
		}
		relPosix := filepath.ToSlash(rel)
		info, err := os.Stat(path)
		if err != nil {
			errs = append(errs, FileError{RelPath: relPosix, Error: err.Error()})
			continue
		}
		var digest *string
		if !noHash {
			d, herr := hashFile(path)
			if herr != nil {
				errs = append(errs, FileError{RelPath: relPosix, Error: herr.Error()})
				continue
			}
			digest = &d
		}
		files = append(files, FileRecord{
			RelPath:  relPosix,
			Size:     info.Size(),
			SHA256:   digest,
			MtimeUTC: IsoUTC(info.ModTime()),
		})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].RelPath < files[j].RelPath })
	if files == nil {
		files = []FileRecord{}
	}
	if errs == nil {
		errs = []FileError{}
	}
	return files, errs, missing
}

func baseName(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}

// SidecarStatsFor computes .fp.json coverage statistics.
func SidecarStatsFor(files []FileRecord) SidecarStats {
	relSet := map[string]bool{}
	for _, f := range files {
		relSet[f.RelPath] = true
	}
	stats := SidecarStats{
		PackagesPayloadWithoutSidecar: []string{},
		AtlasPckWithoutSidecar:        []string{},
	}
	for _, f := range files {
		rel := f.RelPath
		isSidecar := strings.HasSuffix(baseName(rel), SidecarSuffix)
		if isSidecar {
			stats.FPJSONCount++
			if strings.HasPrefix(rel, "Cache/packages/") {
				stats.FPJSONInPackages++
			}
			if strings.HasPrefix(rel, "Cache/Atlas/") {
				stats.FPJSONInAtlas++
			}
		}
		if strings.HasPrefix(rel, "Cache/packages/") && !isSidecar {
			stats.PackagesPayloadCount++
			if !relSet[rel+SidecarSuffix] {
				stats.PackagesPayloadWithoutSidecar = append(stats.PackagesPayloadWithoutSidecar, rel)
			}
		}
		if strings.HasPrefix(rel, "Cache/Atlas/") && strings.HasSuffix(baseName(rel), ".pck") {
			stats.AtlasPckCount++
			if !relSet[rel+SidecarSuffix] {
				stats.AtlasPckWithoutSidecar = append(stats.AtlasPckWithoutSidecar, rel)
			}
		}
	}
	return stats
}

func areaCounts(files []FileRecord) AreaCounts {
	var c AreaCounts
	for _, f := range files {
		if strings.HasPrefix(f.RelPath, "Cache/packages/") {
			c.Packages++
		} else if strings.HasPrefix(f.RelPath, "Cache/Atlas/") {
			c.Atlas++
		}
	}
	return c
}

func printSidecarSummary(out io.Writer, stats SidecarStats, counts AreaCounts) {
	fmt.Fprintf(out, "  Cache/packages: files=%d\n", counts.Packages)
	fmt.Fprintf(out, "  Cache/Atlas:    files=%d\n", counts.Atlas)
	fmt.Fprintf(out, "  sidecar .fp.json: total=%d (packages=%d, Atlas=%d)\n", stats.FPJSONCount, stats.FPJSONInPackages, stats.FPJSONInAtlas)
	fmt.Fprintf(out, "  packages payload without sidecar: %d/%d\n", len(stats.PackagesPayloadWithoutSidecar), stats.PackagesPayloadCount)
	fmt.Fprintf(out, "  Atlas .pck without sidecar:       %d/%d\n", len(stats.AtlasPckWithoutSidecar), stats.AtlasPckCount)
}

// BuildSnapshot creates the snapshot document for a project.
func BuildSnapshot(project string, noHash, includeAllAtlas bool) Snapshot {
	files, errs, missing := Inventory(project, noHash, includeAllAtlas)
	stats := SidecarStatsFor(files)
	var snap Snapshot
	snap.SchemaVersion = 1
	snap.Tool = "crafttool accept packages"
	snap.CreatedAtUTC = IsoUTC(time.Now())
	snap.Project = project
	snap.Options.NoHash = noHash
	snap.Options.IncludeAllAtlasFiles = includeAllAtlas
	if missing == nil {
		missing = []string{}
	}
	snap.MissingScopes = missing
	snap.Errors = errs
	var total int64
	for _, f := range files {
		total += f.Size
	}
	snap.Summary.FileCount = len(files)
	snap.Summary.TotalBytes = total
	snap.Summary.ByArea = areaCounts(files)
	snap.Summary.SidecarStats = stats
	snap.Files = files
	return snap
}

// PackagesOptions configures RunPackages.
type PackagesOptions struct {
	Project       string
	SnapshotPath  string // write snapshot here (snapshot mode)
	ComparePath   string // baseline snapshot (compare mode)
	NoHash        bool
	AllAtlasFiles bool
	Out           io.Writer
	ErrOut        io.Writer
}

// RunPackages mirrors check_packages.main exit codes:
// 0 ok, 1 compare diffs, 2 usage/IO error.
func RunPackages(opts PackagesOptions) int {
	out := opts.Out
	if out == nil {
		out = io.Discard
	}
	errOut := opts.ErrOut
	if errOut == nil {
		errOut = io.Discard
	}
	expanded := expandUser(opts.Project)
	if info, err := os.Stat(expanded); err != nil || !info.IsDir() {
		fmt.Fprintf(errOut, "ERROR: project folder not found: %s\n", expanded)
		return 2
	}
	project := expanded
	if resolved, err := filepath.Abs(expanded); err == nil {
		project = resolved
	}
	if opts.SnapshotPath != "" {
		return runSnapshot(opts, project, out, errOut)
	}
	return runCompare(opts, project, out, errOut)
}

func runSnapshot(opts PackagesOptions, project string, out, errOut io.Writer) int {
	snap := BuildSnapshot(project, opts.NoHash, opts.AllAtlasFiles)
	if len(snap.MissingScopes) == 2 {
		fmt.Fprintln(errOut, "ERROR: neither Cache\\packages nor Cache\\Atlas exists under project")
		return 2
	}
	outPath := expandUser(opts.SnapshotPath)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(snap); err != nil {
		fmt.Fprintf(errOut, "ERROR: cannot write snapshot %s: %v\n", outPath, err)
		return 2
	}
	if dir := filepath.Dir(outPath); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fmt.Fprintf(errOut, "ERROR: cannot write snapshot %s: %v\n", outPath, err)
			return 2
		}
	}
	if err := os.WriteFile(outPath, buf.Bytes(), 0o644); err != nil {
		fmt.Fprintf(errOut, "ERROR: cannot write snapshot %s: %v\n", outPath, err)
		return 2
	}
	for _, sub := range snap.MissingScopes {
		fmt.Fprintf(errOut, "WARNING: %s not found under project (recorded in snapshot)\n", sub)
	}
	for _, e := range snap.Errors {
		fmt.Fprintf(errOut, "WARNING: unreadable file skipped: %s: %s\n", e.RelPath, e.Error)
	}
	fmt.Fprintf(out, "SNAPSHOT files=%d -> %s\n", snap.Summary.FileCount, outPath)
	printSidecarSummary(out, snap.Summary.SidecarStats, snap.Summary.ByArea)
	return 0
}

type baselineSnapshot struct {
	Files   []FileRecord `json:"files"`
	Options *struct {
		NoHash               bool `json:"no_hash"`
		IncludeAllAtlasFiles bool `json:"include_all_atlas_files"`
	} `json:"options"`
	Summary *struct {
		FPJSONCount *int `json:"fp_json_count"`
	} `json:"summary"`
}

func fmtChangeDetail(base, cur FileRecord) string {
	var parts []string
	if base.MtimeUTC != cur.MtimeUTC {
		parts = append(parts, fmt.Sprintf("mtime %s -> %s", base.MtimeUTC, cur.MtimeUTC))
	}
	if base.Size != cur.Size {
		parts = append(parts, fmt.Sprintf("size %d -> %d", base.Size, cur.Size))
	}
	if base.SHA256 != nil && cur.SHA256 != nil && *base.SHA256 != *cur.SHA256 {
		parts = append(parts, fmt.Sprintf("sha256 %s... -> %s...", short(*base.SHA256), short(*cur.SHA256)))
	}
	return strings.Join(parts, " ")
}

func short(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

func runCompare(opts PackagesOptions, project string, out, errOut io.Writer) int {
	basePath := expandUser(opts.ComparePath)
	data, err := os.ReadFile(basePath)
	if err != nil {
		fmt.Fprintf(errOut, "ERROR: cannot read baseline snapshot %s: %v\n", basePath, err)
		return 2
	}
	var baseline baselineSnapshot
	if err := json.Unmarshal(data, &baseline); err != nil {
		fmt.Fprintf(errOut, "ERROR: cannot read baseline snapshot %s: %v\n", basePath, err)
		return 2
	}
	var rawCheck map[string]json.RawMessage
	_ = json.Unmarshal(data, &rawCheck)
	if _, ok := rawCheck["files"]; !ok || baseline.Files == nil {
		fmt.Fprintf(errOut, "ERROR: %s is not a check_packages.py snapshot (no 'files' list)\n", basePath)
		return 2
	}
	noHash := opts.NoHash
	includeAll := opts.AllAtlasFiles
	if baseline.Options != nil {
		noHash = noHash || baseline.Options.NoHash
		includeAll = includeAll || baseline.Options.IncludeAllAtlasFiles
	}
	files, errs, missing := Inventory(project, noHash, includeAll)
	for _, sub := range missing {
		fmt.Fprintf(errOut, "WARNING: %s not found under project\n", sub)
	}
	for _, e := range errs {
		fmt.Fprintf(errOut, "WARNING: unreadable file skipped: %s: %s\n", e.RelPath, e.Error)
	}
	baseMap := map[string]FileRecord{}
	for _, row := range baseline.Files {
		if _, dup := baseMap[row.RelPath]; dup {
			fmt.Fprintf(errOut, "ERROR: duplicate rel_path in baseline: %s\n", row.RelPath)
			return 2
		}
		baseMap[row.RelPath] = row
	}
	curMap := map[string]FileRecord{}
	for _, f := range files {
		curMap[f.RelPath] = f
	}
	type diff struct{ status, rel, detail string }
	var diffs []diff
	unchanged := 0
	var curRels []string
	for rel := range curMap {
		curRels = append(curRels, rel)
	}
	sort.Strings(curRels)
	for _, rel := range curRels {
		cur := curMap[rel]
		base, ok := baseMap[rel]
		if !ok {
			diffs = append(diffs, diff{"ADDED", rel, fmt.Sprintf("size %d mtime %s", cur.Size, cur.MtimeUTC)})
			continue
		}
		same := base.MtimeUTC == cur.MtimeUTC && base.Size == cur.Size
		if base.SHA256 != nil && cur.SHA256 != nil {
			same = same && *base.SHA256 == *cur.SHA256
		}
		if same {
			unchanged++
		} else {
			diffs = append(diffs, diff{"CHANGED", rel, fmtChangeDetail(base, cur)})
		}
	}
	var baseRels []string
	for rel := range baseMap {
		baseRels = append(baseRels, rel)
	}
	sort.Strings(baseRels)
	for _, rel := range baseRels {
		if _, ok := curMap[rel]; !ok {
			b := baseMap[rel]
			diffs = append(diffs, diff{"DELETED", rel, fmt.Sprintf("size %d mtime %s", b.Size, b.MtimeUTC)})
		}
	}
	sort.Slice(diffs, func(i, j int) bool {
		if diffs[i].rel != diffs[j].rel {
			return diffs[i].rel < diffs[j].rel
		}
		return diffs[i].status < diffs[j].status
	})
	countStatus := func(s string) int {
		n := 0
		for _, d := range diffs {
			if d.status == s {
				n++
			}
		}
		return n
	}
	for _, d := range diffs {
		fmt.Fprintln(out, strings.TrimRight(fmt.Sprintf("%s %s %s", d.status, d.rel, d.detail), " "))
	}
	fmt.Fprintf(out, "SUMMARY unchanged=%d changed=%d added=%d deleted=%d totalNow=%d\n",
		unchanged, countStatus("CHANGED"), countStatus("ADDED"), countStatus("DELETED"), len(files))
	curStats := SidecarStatsFor(files)
	baseFP := "?"
	if baseline.Summary != nil && baseline.Summary.FPJSONCount != nil {
		baseFP = fmt.Sprintf("%d", *baseline.Summary.FPJSONCount)
	}
	fmt.Fprintf(out, "SIDECAR .fp.json now=%d baseline=%s packagesPayloadWithoutSidecar=%d atlasPckWithoutSidecar=%d\n",
		curStats.FPJSONCount, baseFP,
		len(curStats.PackagesPayloadWithoutSidecar), len(curStats.AtlasPckWithoutSidecar))
	if len(diffs) > 0 {
		return 1
	}
	return 0
}

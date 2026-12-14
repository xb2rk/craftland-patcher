// Package ops implements read-only operational inspection of the
// live install versus the pinned release manifest: `crafttool
// status` and `crafttool doctor`. Nothing here writes to the Studio
// install or the cache; it only reads and hashes files.
package ops

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"craftland/internal/release"
)

// ArtifactStatus is one live-vs-pinned comparison.
type ArtifactStatus struct {
	Name        string
	Path        string
	ExpectedSHA string
	ActualSHA   string
	State       string // match | mismatch | missing
}

// CacheEntry is one top-level cache entry size.
type CacheEntry struct {
	Name  string
	Bytes int64
}

// StatusReport summarises live install state.
type StatusReport struct {
	Version      string
	ManifestPath string
	StudioDir    string
	Artifacts    []ArtifactStatus
	RealExePath  string
	RealExeState string // present | missing | stock-match | stock-mismatch
	AppAsarLive  string // candidate | loader | stock | unknown | missing
	Patchmods    string // disabled | present <ids> | absent
	CacheRoot    string
	CacheBytes   int64
	CacheTop     []CacheEntry
	CacheExists  bool
}

func artifactState(path, expectedSHA string) ArtifactStatus {
	st := ArtifactStatus{Path: path, ExpectedSHA: expectedSHA, State: "missing"}
	actual, err := release.SHA256File(path)
	if err != nil {
		return st
	}
	st.ActualSHA = actual
	if expectedSHA != "" && strings.EqualFold(actual, expectedSHA) {
		st.State = "match"
	} else {
		st.State = "mismatch"
	}
	return st
}

// CollectStatus compares the live install under studioDir with the
// manifest for the repo VERSION. Unreadable live files are reported
// as missing/mismatch, never as errors: status is diagnostic.
func CollectStatus(root, studioDir, cacheRoot string) (*StatusReport, error) {
	versionBytes, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		return nil, err
	}
	version := strings.TrimSpace(string(versionBytes))
	manifestPath := filepath.Join(root, "releases", "v"+version+".json")
	man, err := release.LoadManifest(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("load manifest %s: %w", manifestPath, err)
	}
	rep := &StatusReport{
		Version:      version,
		ManifestPath: manifestPath,
		StudioDir:    studioDir,
		CacheRoot:    cacheRoot,
	}
	releaseDir := filepath.Join(studioDir, "resources", "LocalData", "Utilities", "UGCLanguage", "release")
	wrapperLive := artifactState(filepath.Join(releaseDir, "fccompile_external.exe"), man.Artifacts["fccompile_wrapper"].SHA256)
	wrapperLive.Name = "fccompile_wrapper (live)"
	rep.Artifacts = append(rep.Artifacts, wrapperLive)

	rep.RealExePath = filepath.Join(releaseDir, "fccompile_external.real.exe")
	if _, err := os.Stat(rep.RealExePath); err != nil {
		rep.RealExeState = "missing"
	} else {
		actual, err := release.SHA256File(rep.RealExePath)
		if err == nil && man.Stock.FCCompileReal.SHA256 != "" && strings.EqualFold(actual, man.Stock.FCCompileReal.SHA256) {
			rep.RealExeState = "stock-match"
		} else {
			rep.RealExeState = "present (hash differs from stock pin)"
		}
	}

	liveAsar := filepath.Join(studioDir, "resources", "app.asar")
	asarStatus := artifactState(liveAsar, man.Artifacts["app_asar_candidate"].SHA256)
	asarStatus.Name = "app.asar (live)"
	rep.Artifacts = append(rep.Artifacts, asarStatus)
	switch {
	case asarStatus.State == "missing":
		rep.AppAsarLive = "missing"
	case man.Artifacts["app_asar_candidate"].SHA256 != "" && strings.EqualFold(asarStatus.ActualSHA, man.Artifacts["app_asar_candidate"].SHA256):
		rep.AppAsarLive = "combined candidate"
	case man.Artifacts["app_asar_loader"].SHA256 != "" && strings.EqualFold(asarStatus.ActualSHA, man.Artifacts["app_asar_loader"].SHA256):
		rep.AppAsarLive = "loader candidate"
	case man.Stock.AppASAR.SHA256 != "" && strings.EqualFold(asarStatus.ActualSHA, man.Stock.AppASAR.SHA256):
		rep.AppAsarLive = "stock"
	default:
		rep.AppAsarLive = "unknown (older/other build)"
	}

	patchmodsDir := filepath.Join(studioDir, "resources", "LocalData", "Utilities", "_patchmods")
	rep.Patchmods = patchmodsState(patchmodsDir)

	if cacheRoot != "" {
		if info, err := os.Stat(cacheRoot); err == nil && info.IsDir() {
			rep.CacheExists = true
			rep.CacheBytes, rep.CacheTop = cacheSizes(cacheRoot)
		}
	}
	return rep, nil
}

func patchmodsState(dir string) string {
	if _, err := os.Stat(filepath.Join(dir, "DISABLE")); err == nil {
		return "DISABLED (kill switch present)"
	}
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return "absent"
	}
	var man struct {
		Modules []struct {
			ID string `json:"id"`
		} `json:"modules"`
	}
	if err := json.Unmarshal(data, &man); err != nil {
		return "present (manifest unparseable)"
	}
	var ids []string
	for _, m := range man.Modules {
		ids = append(ids, m.ID)
	}
	return fmt.Sprintf("present: %s", strings.Join(ids, ", "))
}

func cacheSizes(root string) (int64, []CacheEntry) {
	var total int64
	top := map[string]int64{}
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		total += info.Size()
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return nil
		}
		first := strings.Split(rel, string(filepath.Separator))[0]
		top[first] += info.Size()
		return nil
	})
	entries := make([]CacheEntry, 0, len(top))
	for name, size := range top {
		entries = append(entries, CacheEntry{Name: name, Bytes: size})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Bytes > entries[j].Bytes })
	if len(entries) > 8 {
		entries = entries[:8]
	}
	return total, entries
}

// DefaultCacheRoot mirrors the wrapper's cache-root resolution for
// the common case: $FCC_CACHE_DIR, else UserCacheDir/craftland-fccompile-cache.
func DefaultCacheRoot() string {
	if env := os.Getenv("FCC_CACHE_DIR"); env != "" {
		if filepath.IsAbs(env) {
			return env
		}
		if cwd, err := os.Getwd(); err == nil {
			return filepath.Join(cwd, env)
		}
		return env
	}
	if dir, err := os.UserCacheDir(); err == nil && dir != "" {
		return filepath.Join(dir, "craftland-fccompile-cache")
	}
	return ""
}

// Check is one doctor result line.
type Check struct {
	Name   string
	Status string // ok | warn | fail
	Detail string
}

// CollectDoctor runs environment checks. It never modifies anything.
func CollectDoctor(root string) []Check {
	var checks []Check
	add := func(name, status, detail string) {
		checks = append(checks, Check{Name: name, Status: status, Detail: detail})
	}

	versionBytes, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		add("version", "fail", fmt.Sprintf("cannot read VERSION: %v", err))
	} else if _, err := release.LoadManifest(filepath.Join(root, "releases", "v"+strings.TrimSpace(string(versionBytes))+".json")); err != nil {
		add("release manifest", "fail", err.Error())
	} else {
		add("release manifest", "ok", "v"+strings.TrimSpace(string(versionBytes))+".json loads")
	}

	add("go toolchain", "ok", runtime.Version())
	if node, err := exec.LookPath("node"); err != nil {
		add("node", "warn", "not on PATH (needed for loader tests/harnesses)")
	} else {
		detail := node
		if out, err := exec.Command(node, "--version").Output(); err == nil {
			detail = strings.TrimSpace(string(out)) + " (" + node + ")"
		}
		add("node", "ok", detail)
	}

	studio := release.StudioDir()
	if info, err := os.Stat(studio); err != nil || !info.IsDir() {
		add("studio dir", "fail", fmt.Sprintf("%s not found (set CRAFTLAND_STUDIO_DIR)", studio))
	} else {
		add("studio dir", "ok", studio)
	}

	if stock, err := release.FindStockAsar(true); err != nil {
		add("stock app.asar", "fail", firstLine(err.Error()))
	} else if stock == "" {
		add("stock app.asar", "warn", "not found (set CRAFTLAND_STOCK_ASAR for asar builds)")
	} else {
		add("stock app.asar", "ok", stock)
	}

	checks = append(checks, editorRunningCheck())

	if out, err := exec.Command("git", "-C", root, "status", "--porcelain").Output(); err != nil {
		add("git tree", "warn", "git status unavailable")
	} else if n := countLines(string(out)); n > 0 {
		add("git tree", "warn", fmt.Sprintf("%d uncommitted change(s)", n))
	} else {
		add("git tree", "ok", "clean")
	}
	return checks
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func countLines(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}

// ShadowRecord is the subset of a shadow-v2.jsonl line explain needs.
type ShadowRecord struct {
	TS            string   `json:"ts"`
	Key12         string   `json:"key12"`
	Wrapper       string   `json:"wrapper"`
	Mode          string   `json:"mode"`
	Verdict       string   `json:"verdict"`
	WouldVerdict  string   `json:"wouldVerdict"`
	Path          string   `json:"path"`
	Exit          int      `json:"exit"`
	HashMs        int64    `json:"hashMs"`
	LockMs        int64    `json:"lockMs"`
	GateMs        int64    `json:"gateMs"`
	ServeMs       int64    `json:"serveMs"`
	CompilerCalls int32    `json:"compilerCalls"`
	Reasons       []string `json:"reasons"`
	Gates         []struct {
		Name   string `json:"name"`
		Pass   bool   `json:"pass"`
		Reason string `json:"reason"`
	} `json:"gates"`
}

// ParseShadowTail parses shadow-v2 lines, keeps those whose key12 has
// the given prefix (empty = all), and returns the last n (n<=0 = 10).
// Malformed lines are skipped: the log is append-only diagnostic data
// written under failure-swallowing semantics, so partial tail lines
// after a killed process are expected.
func ParseShadowTail(data []byte, key12Prefix string, n int) []ShadowRecord {
	if n <= 0 {
		n = 10
	}
	var matched []ShadowRecord
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var rec ShadowRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			continue
		}
		if key12Prefix != "" && !strings.HasPrefix(rec.Key12, key12Prefix) {
			continue
		}
		matched = append(matched, rec)
	}
	if len(matched) > n {
		matched = matched[len(matched)-n:]
	}
	return matched
}

func editorRunningCheck() Check {
	if runtime.GOOS != "windows" {
		return Check{Name: "editor running", Status: "warn", Detail: "check only implemented on Windows"}
	}
	out, err := exec.Command("tasklist", "/FI", "IMAGENAME eq Craftland Studio.exe", "/NH").Output()
	if err != nil {
		return Check{Name: "editor running", Status: "warn", Detail: "tasklist unavailable"}
	}
	if strings.Contains(string(out), "Craftland Studio.exe") {
		return Check{Name: "editor running", Status: "warn", Detail: "RUNNING (close the editor before publish/install)"}
	}
	return Check{Name: "editor running", Status: "ok", Detail: "not running"}
}

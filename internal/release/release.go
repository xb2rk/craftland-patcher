// Package release holds the single implementation of Studio
// discovery, stock asar lookup, file hashing and release-manifest
// reading, replacing the copies that historically lived in
// scripts/build_all.py and scripts/publish_live.py.
package release

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// StockSHAPrefix is the pinned SHA-256 prefix of the genuine stock
// app.asar this toolchain builds against (Studio 1.20.4813431, OB56).
const StockSHAPrefix = "50f8678cf434c15d"

// StockBackupName is the conventional backup filename for the pinned
// stock app.asar under the Studio resources dir. Single source for
// the literal (previously repeated in cli/asar_build.go,
// cli/build.go and loader/build.go).
func StockBackupName() string { return "app.asar.stock-" + StockSHAPrefix[:8] }

// StudioDir resolves the Craftland Studio install directory:
// $CRAFTLAND_STUDIO_DIR, else %LOCALAPPDATA%\Programs\Craftland Studio.
func StudioDir() string {
	if env := os.Getenv("CRAFTLAND_STUDIO_DIR"); env != "" {
		return env
	}
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Craftland Studio")
}

// StudioCompilerPath matches GetCompilerPath in the shipped editor chunk.
func StudioCompilerPath(dir string) string {
	external := filepath.Join(dir, "fccompile_external.exe")
	if _, err := os.Stat(external); err == nil {
		return external
	}
	return filepath.Join(dir, "fccompile.exe")
}

// DefaultCacheRoot mirrors the wrapper's cache-root resolution for
// the common case: $FCC_CACHE_DIR (absolute, or joined to cwd when
// relative), else UserCacheDir/craftland-fccompile-cache. Diagnostic
// tools (status/explain/parity) use it; it lives here with StudioDir
// because the cache location is a release-domain fact, not a doctor
// UI concern. (Moved from internal/ops in refactor P4.)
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

// ImageRunning reports whether a Windows process image is currently
// running (tasklist). Non-Windows always reports false. Shared by
// publish (refusal gate) and diag doctor (advisory check) since P4;
// previously duplicated in both packages.
func ImageRunning(image string) bool {
	if runtime.GOOS != "windows" {
		return false
	}
	out, err := exec.Command("tasklist", "/FI", "IMAGENAME eq "+image, "/NH").Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), image)
}

// SHA256File streams a file through SHA-256 and returns hex.
func SHA256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// FindStockAsar locates the stock app.asar by pinned SHA-256 prefix,
// mirroring scripts/build_all.py: $CRAFTLAND_STOCK_ASAR, then
// app.asar.stock-<tag>, app.asar.pre-<tag>, then the live app.asar
// under the Studio resources dir. A patched app.asar is rejected. When
// allowMissing is set and nothing exists (and no env override is set)
// it returns ("", nil).
func FindStockAsar(allowMissing bool) (string, error) {
	return findStockAsarWithPrefix(StockSHAPrefix, allowMissing)
}

// findStockAsarWithPrefix is FindStockAsar with an explicit pin prefix
// so tests can exercise the accept path without a real stock file
// whose hash starts with the production prefix.
func findStockAsarWithPrefix(prefix string, allowMissing bool) (string, error) {
	env := os.Getenv("CRAFTLAND_STOCK_ASAR")
	var cands []string
	if env != "" {
		cands = append(cands, env)
	}
	res := filepath.Join(StudioDir(), "resources")
	tag := prefix[:8]
	cands = append(cands,
		filepath.Join(res, "app.asar.stock-"+tag),
		filepath.Join(res, "app.asar.pre-"+tag),
		filepath.Join(res, "app.asar"),
	)
	var rejected []string
	for _, cand := range cands {
		info, err := os.Stat(cand)
		if err != nil || info.IsDir() {
			continue
		}
		digest, err := SHA256File(cand)
		if err != nil {
			return "", err
		}
		if strings.HasPrefix(digest, prefix) {
			abs, err := filepath.Abs(cand)
			if err != nil {
				return "", err
			}
			return abs, nil
		}
		rejected = append(rejected, fmt.Sprintf("%s (%s)", cand, digest[:16]))
	}
	if allowMissing && len(rejected) == 0 && env == "" {
		return "", nil
	}
	found := "no files"
	if len(rejected) > 0 {
		found = strings.Join(rejected, ", ")
	}
	return "", fmt.Errorf("expected original app.asar SHA-256 %s...; found %s. "+
		"Set CRAFTLAND_STOCK_ASAR to the original file, not a patched ASAR. "+
		"For a different Studio version see docs/UPDATE-STUDIO.md", prefix, found)
}

// Manifest is a releases/<version>.json document (subset we consume).
type Manifest struct {
	Features  []string                    `json:"features"`
	Version   string                      `json:"version"`
	Artifacts map[string]ManifestArtifact `json:"artifacts"`
	Stock     ManifestStock               `json:"stock"`
	// Runtime is the combined-set pin (app.asar candidate + staged
	// _patchmods inventory); absent on legacy pins (consumers must
	// treat missing runtime inventory as legacy evidence level, never
	// invent hashes).
	Runtime []ManifestRuntimeFile      `json:"runtime,omitempty"`
	Raw     map[string]json.RawMessage `json:"-"`
}

// ManifestStock pins the genuine stock artifacts the build targets.
type ManifestStock struct {
	AppASAR           ManifestArtifact `json:"app_asar"`
	FCCompileReal     ManifestArtifact `json:"fccompile_real"`
	FCCompileRealLive ManifestArtifact `json:"fccompile_real_live"`
}

func (s ManifestStock) CompilerSHA() (string, error) {
	parked, live := s.FCCompileReal.SHA256, s.FCCompileRealLive.SHA256
	if parked != "" && live != "" && !strings.EqualFold(parked, live) {
		return "", fmt.Errorf("conflicting genuine compiler pins")
	}
	if parked != "" {
		return parked, nil
	}
	return live, nil
}

// ManifestArtifact is one pinned artifact entry.
type ManifestArtifact struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Mode   string `json:"mode,omitempty"`
	Size   int64  `json:"size,omitempty"`
}

// ManifestRuntimeFile pins one managed _patchmods file of a combined
// candidate (relative path with forward slashes, content hash, size).
type ManifestRuntimeFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// LoadManifest reads a release manifest JSON file.
func LoadManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &m, nil
}

// InventoryRuntime walks dir (a staged _patchmods tree) and returns the
// sorted managed inventory: every regular file recursively, relative
// paths with forward slashes. A root-level DISABLE file is user data,
// not managed payload, and is excluded.
func InventoryRuntime(dir string) ([]ManifestRuntimeFile, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s: not a directory", dir)
	}
	out := []ManifestRuntimeFile{}
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		slash := filepath.ToSlash(rel)
		if slash == "DISABLE" {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		digest, err := SHA256File(path)
		if err != nil {
			return err
		}
		out = append(out, ManifestRuntimeFile{Path: slash, SHA256: digest, Size: fi.Size()})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// VerifyRuntimeInventory checks dir against inv: every inventoried file
// present with matching SHA256+Size, and no extra managed files present
// (root DISABLE ignored). Errors name the first few offending paths
// (missing / mismatch / extra) deterministically sorted.
func VerifyRuntimeInventory(dir string, inv []ManifestRuntimeFile) error {
	actual, err := InventoryRuntime(dir)
	if err != nil {
		return err
	}
	actualByPath := make(map[string]ManifestRuntimeFile, len(actual))
	for _, f := range actual {
		actualByPath[f.Path] = f
	}
	wantByPath := make(map[string]ManifestRuntimeFile, len(inv))
	for _, f := range inv {
		wantByPath[normalizeRuntimePath(f.Path)] = f
	}
	var missing, mismatch []string
	for path, want := range wantByPath {
		got, ok := actualByPath[path]
		if !ok {
			missing = append(missing, path)
			continue
		}
		if got.SHA256 != want.SHA256 || got.Size != want.Size {
			mismatch = append(mismatch, path)
		}
	}
	var extra []string
	for path := range actualByPath {
		if _, ok := wantByPath[path]; !ok {
			extra = append(extra, path)
		}
	}
	if len(missing) == 0 && len(mismatch) == 0 && len(extra) == 0 {
		return nil
	}
	sort.Strings(missing)
	sort.Strings(mismatch)
	sort.Strings(extra)
	var parts []string
	if len(missing) > 0 {
		parts = append(parts, "missing ["+joinFirstFew(missing)+"]")
	}
	if len(mismatch) > 0 {
		parts = append(parts, "mismatch ["+joinFirstFew(mismatch)+"]")
	}
	if len(extra) > 0 {
		parts = append(parts, "extra ["+joinFirstFew(extra)+"]")
	}
	return fmt.Errorf("runtime inventory mismatch: %s", strings.Join(parts, "; "))
}

func normalizeRuntimePath(p string) string {
	return filepath.ToSlash(strings.ReplaceAll(p, "\\", "/"))
}

func joinFirstFew(paths []string) string {
	const maxNamed = 3
	if len(paths) > maxNamed {
		return strings.Join(paths[:maxNamed], ", ") + fmt.Sprintf(", +%d more", len(paths)-maxNamed)
	}
	return strings.Join(paths, ", ")
}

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
	"os"
	"path/filepath"
	"strings"
)

// StockSHAPrefix is the pinned SHA-256 prefix of the genuine stock
// app.asar this toolchain builds against (Studio 1.19.4689915).
const StockSHAPrefix = "d3105967bad905d2"

// StudioDir resolves the Craftland Studio install directory:
// $CRAFTLAND_STUDIO_DIR, else %LOCALAPPDATA%\Programs\Craftland Studio.
func StudioDir() string {
	if env := os.Getenv("CRAFTLAND_STUDIO_DIR"); env != "" {
		return env
	}
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Craftland Studio")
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
	Raw       map[string]json.RawMessage  `json:"-"`
}

// ManifestStock pins the genuine stock artifacts the build targets.
type ManifestStock struct {
	AppASAR       ManifestArtifact `json:"app_asar"`
	FCCompileReal ManifestArtifact `json:"fccompile_real"`
}

// ManifestArtifact is one pinned artifact entry.
type ManifestArtifact struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Mode   string `json:"mode,omitempty"`
	Size   int64  `json:"size,omitempty"`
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

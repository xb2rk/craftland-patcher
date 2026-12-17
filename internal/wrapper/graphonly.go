package wrapper

import (
	"bytes"
	"craftland/internal/compwire"
	"craftland/internal/generation"
	"craftland/internal/store"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Graph-only projects have numeric bindings but no assembly name table.
// Trust only a successful full compiler generation, never an isolated merge.
func graphOnlyOutput(dir string, hashes map[string]string) bool {
	found := false
	for path := range hashes {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".fcc":
			return false
		case ".fcg":
			found = true
		}
	}
	files, err := os.ReadDir(dir)
	if err != nil || !found {
		return false
	}
	for _, e := range files {
		if strings.EqualFold(filepath.Ext(e.Name()), extFCCB) {
			return false
		}
	}
	return true
}

// Bind the complete compiled and editorGen trees, including the manifest,
// to the full compile key. Recheck before restoring any live files.
func graphSeal(key, compiled, egen string) (string, error) {
	return graphTreeDigest("graph-only-v1", key, compiled, egen)
}

func graphTreeDigest(scope, key string, dirs ...string) (string, error) {
	h := sha256.New()
	fmt.Fprintf(h, "%s:%q;", scope, key)
	for i, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if e.IsDir() {
				return nil
			}
			if !e.Type().IsRegular() {
				return fmt.Errorf("unexpected snapshot file %s", path)
			}
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(h, "%d:%q:%x;", i, rel, sha256.Sum256(b))
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func exactHUDInput(egen, out string) string {
	if os.Getenv("FCC_EDITORGEN_READY") != "1" || os.Getenv("FCC_BUILD_KIND") != "preview" || !inspectSymbol(egen).onlyEmptyHUD() {
		return ""
	}
	return exactHUDDigest(egen, out)
}

func exactHUDDigest(egen, out string) string {
	digest, err := graphTreeDigest("graph-only-exact-hud-v1", "", egen)
	if err != nil {
		return ""
	}
	collection, err := generation.HashFileHex(filepath.Join(out, generation.StringCollectionName))
	if err != nil && !os.IsNotExist(err) {
		return ""
	}
	return digest + ":" + collection
}

func checkGraphOnly(ctx *generation.Context, dir, original string, remap *store.CopyRemap) (replicationStats, error) {
	var stats replicationStats
	m, err := generation.LoadManifest(filepath.Join(dir, scriptManifestName))
	if err != nil {
		return stats, err
	}
	deps, _ := m["ScriptDepend"].(map[string]any)
	paths := generation.GraphID2Path(m)
	if len(paths) == 0 || deps == nil {
		return stats, fmt.Errorf("missing graph bindings")
	}
	if original != "" {
		a, err := os.ReadFile(filepath.Join(original, scriptManifestName))
		if err != nil {
			return stats, err
		}
		b, err := os.ReadFile(filepath.Join(dir, scriptManifestName))
		if err != nil || !bytes.Equal(a, b) {
			return stats, fmt.Errorf("registration changed manifest")
		}
	}
	for gid, rel := range paths {
		if !strings.HasSuffix(rel, ".fcg") || !filepath.IsLocal(gid) || filepath.Base(gid) != gid {
			return stats, fmt.Errorf("invalid graph %q", rel)
		}
		b, err := os.ReadFile(filepath.Join(dir, gid))
		if err != nil {
			return stats, err
		}
		if len(b) == 0 {
			return stats, fmt.Errorf("empty graph %s", rel)
		}
		if original != "" {
			src, err := os.ReadFile(filepath.Join(original, gid))
			if err != nil {
				return stats, err
			}
			expected := src
			if remap != nil {
				expected, _ = store.RemapIDInBytes(src, remap.OldID, remap.NewID)
			}
			if !bytes.Equal(expected, b) {
				return stats, fmt.Errorf("%s: unexpected graph bytes", rel)
			}
			if !bytes.Equal(src, b) && (generation.HasPropertyCall(ctx, src) || generation.HasPropertyCall(ctx, b)) {
				before, after := compwire.DecodeMsg(compwire.UnwrapBlob(src), "Graph"), compwire.DecodeMsg(compwire.UnwrapBlob(b), "Graph")
				if before == nil || after == nil || !sameReplication(ctx, before, after, nil, nil) {
					return stats, fmt.Errorf("%s: registration changed replication", rel)
				}
			}
		}
		if !generation.HasPropertyCall(ctx, b) {
			continue
		}
		entry, _ := deps[gid].(map[string]any)
		// Built-in-only calls may have no dependency row. An empty
		// allowlist still rejects every custom operand.
		if err := generation.ValidateBindings(ctx, rel, b, entry, nil, nil, true); err != nil {
			return stats, err
		}
		stats.Checked++
	}
	return stats, nil
}

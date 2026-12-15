package asarbuild

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"craftland/internal/release"
	"craftland/internal/specs"
)

// copyFile copies one file's bytes, creating no parent directories
// (callers stage into an existing directory).
func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}

// copyCatalogFile copies src to dst unless dst already holds identical
// bytes. A same-name file with different bytes is a catalog collision.
func copyCatalogFile(src, dst string) error {
	if _, err := os.Stat(dst); err == nil {
		a, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(dst)
		if err != nil {
			return err
		}
		if bytes.Equal(a, b) {
			return nil
		}
		return fmt.Errorf("catalog file %s collides with a staged file of the same name (%s)", filepath.Base(src), dst)
	}
	return copyFile(src, dst)
}

// StageCombined stages the full production spec catalog into
// <work>/_specs: every asar-patches/specs/*.json (specs, aux jsons and
// active.json), every asar-patches/specs/trials/*.json, and the loader
// spec (asar-loader/specs/loader.spec.json). Selection is NOT decided
// here; active.json travels with the catalog and Build resolves it.
//
// After copying, validateCatalog checks the guard spirit of the old
// cli.checkFeatures: the loader spec must be staged and loadable, and
// every id named by active.json must exist among the staged specs.
// The old required list (no-throttle, atlas-skip, editorgen-trace and
// the promoted trials incl. trial-r16, the automatic-HUD guard) is a
// subset of active.json, and LoadSpecs enforces exactly-once ids with
// non-empty files, so catalog validation preserves those checks
// semantically while naming any missing id.
func StageCombined(root, work string) (string, error) {
	staging := filepath.Join(work, "_specs")
	if err := os.RemoveAll(staging); err != nil {
		return "", err
	}
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return "", err
	}
	entries, err := filepath.Glob(filepath.Join(root, "asar-patches", "specs", "*.json"))
	if err != nil {
		return "", err
	}
	sort.Strings(entries)
	for _, src := range entries {
		if err := copyFile(src, filepath.Join(staging, filepath.Base(src))); err != nil {
			return "", err
		}
	}
	trials, err := filepath.Glob(filepath.Join(root, "asar-patches", "specs", "trials", "*.json"))
	if err != nil {
		return "", err
	}
	sort.Strings(trials)
	for _, src := range trials {
		if err := copyCatalogFile(src, filepath.Join(staging, filepath.Base(src))); err != nil {
			return "", err
		}
	}
	loaderSpec := filepath.Join(root, "asar-loader", "specs", "loader.spec.json")
	if _, err := os.Stat(loaderSpec); err != nil {
		return "", fmt.Errorf("loader spec not found: %s (run crafttool loader gen-spec)", loaderSpec)
	}
	if err := copyFile(loaderSpec, filepath.Join(staging, "loader.spec.json")); err != nil {
		return "", err
	}
	if err := validateCatalog(staging); err != nil {
		return "", err
	}
	return staging, nil
}

// validateCatalog verifies a staged catalog: the loader spec is
// present and loadable, and every active.json id resolves to a staged
// spec (errors name the missing id via specs.SelectActive).
func validateCatalog(staging string) error {
	loaderStaged := filepath.Join(staging, "loader.spec.json")
	if _, err := os.Stat(loaderStaged); err != nil {
		return fmt.Errorf("catalog validation: loader spec missing in staging: %s", loaderStaged)
	}
	all, err := specs.LoadSpecs(staging)
	if err != nil {
		return err
	}
	foundLoader := false
	for _, sp := range all {
		if filepath.Base(sp.Source) == "loader.spec.json" {
			foundLoader = true
			break
		}
	}
	if !foundLoader {
		return fmt.Errorf("catalog validation: loader spec (loader.spec.json) not loadable from staging %s", staging)
	}
	ids, present, err := specs.ActiveSelection(staging)
	if err != nil {
		return err
	}
	if !present {
		return nil
	}
	if _, _, err := specs.SelectActive(all, ids); err != nil {
		return err
	}
	return nil
}

// StageTrial stages production specs plus every trial spec into
// <dir-of-prodStaging>/_specs-trial for the trial-extended candidate
// build. The production active.json is dropped so it cannot restrict
// the trial build to the promoted subset.
func StageTrial(root, prodStaging string) (string, error) {
	trialStaging := filepath.Join(filepath.Dir(prodStaging), "_specs-trial")
	if err := os.RemoveAll(trialStaging); err != nil {
		return "", err
	}
	if err := os.MkdirAll(trialStaging, 0o755); err != nil {
		return "", err
	}
	prodFiles, err := filepath.Glob(filepath.Join(prodStaging, "*.json"))
	if err != nil {
		return "", err
	}
	sort.Strings(prodFiles)
	for _, src := range prodFiles {
		if err := copyFile(src, filepath.Join(trialStaging, filepath.Base(src))); err != nil {
			return "", err
		}
	}
	_ = os.Remove(filepath.Join(trialStaging, "active.json"))
	trialFiles, err := filepath.Glob(filepath.Join(root, "asar-patches", "specs", "trials", "*.json"))
	if err != nil {
		return "", err
	}
	sort.Strings(trialFiles)
	for _, src := range trialFiles {
		dst := filepath.Join(trialStaging, filepath.Base(src))
		if _, err := os.Stat(dst); err == nil {
			a, e := os.ReadFile(src)
			b, f := os.ReadFile(dst)
			if e == nil && f == nil && bytes.Equal(a, b) {
				continue
			}
			return "", fmt.Errorf("trial spec %s collides with a production spec of the same name", filepath.Base(src))
		}
		if err := copyFile(src, dst); err != nil {
			return "", err
		}
	}
	return trialStaging, nil
}

// SelectedIDs returns the ids a production build from dir would apply,
// in apply order (active.json when present, else glob order). It is
// the manifest's features list.
func SelectedIDs(dir string) ([]string, error) {
	all, err := specs.LoadSpecs(dir)
	if err != nil {
		return nil, err
	}
	selected, _, err := selectSpecs(dir, all, nil, nil, true)
	if err != nil {
		return nil, err
	}
	return specs.IDs(selected), nil
}

type runtimeSourceFile struct {
	src string
	rel string // forward-slash path relative to asar-loader/
}

// runtimeSourceFiles lists manifest.json + modules/** (files only)
// under <root>/asar-loader. A missing manifest means no runtime
// staging at all (custom/diagnostic roots): ok=false, nil error.
func runtimeSourceFiles(root string) (files []runtimeSourceFile, ok bool, err error) {
	srcDir := filepath.Join(root, "asar-loader")
	manifest := filepath.Join(srcDir, "manifest.json")
	if _, err := os.Stat(manifest); err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	files = append(files, runtimeSourceFile{src: manifest, rel: "manifest.json"})
	modulesDir := filepath.Join(srcDir, "modules")
	if _, err := os.Stat(modulesDir); err == nil {
		err := filepath.WalkDir(modulesDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(srcDir, path)
			if err != nil {
				return err
			}
			files = append(files, runtimeSourceFile{src: path, rel: filepath.ToSlash(rel)})
			return nil
		})
		if err != nil {
			return nil, false, err
		}
	} else if !os.IsNotExist(err) {
		return nil, false, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].rel < files[j].rel })
	return files, true, nil
}

func runtimeInventory(root string) ([]release.ManifestRuntimeFile, error) {
	files, ok, err := runtimeSourceFiles(root)
	if err != nil || !ok {
		return nil, err
	}
	var inv []release.ManifestRuntimeFile
	for _, f := range files {
		sha, err := release.SHA256File(f.src)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(f.src)
		if err != nil {
			return nil, err
		}
		inv = append(inv, release.ManifestRuntimeFile{
			Path:   f.rel,
			SHA256: sha,
			Size:   info.Size(),
		})
	}
	sort.Slice(inv, func(i, j int) bool { return inv[i].Path < inv[j].Path })
	return inv, nil
}

// StageRuntimePatchmods copies <root>/asar-loader/manifest.json and
// modules/** (files only, relative paths preserved) into
// <dir-of-outPath>/staging/_patchmods and returns that dir plus the
// sorted inventory (forward-slash paths, SHA256 via release.SHA256File,
// Size from Stat). When manifest.json is missing it skips silently
// ("", nil, nil) so custom/diagnostic fixtures without asar-loader
// never break a build.
func StageRuntimePatchmods(root, outPath string) (string, []release.ManifestRuntimeFile, error) {
	files, ok, err := runtimeSourceFiles(root)
	if err != nil {
		return "", nil, err
	}
	if !ok {
		return "", nil, nil
	}
	if strings.TrimSpace(outPath) == "" {
		inv, err := runtimeInventory(root)
		return "", inv, err
	}
	dest := filepath.Join(filepath.Dir(outPath), "staging", "_patchmods")
	if err := os.RemoveAll(dest); err != nil {
		return "", nil, err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return "", nil, err
	}
	var inv []release.ManifestRuntimeFile
	for _, f := range files {
		dst := filepath.Join(dest, filepath.FromSlash(f.rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", nil, err
		}
		if err := copyFile(f.src, dst); err != nil {
			return "", nil, err
		}
		sha, err := release.SHA256File(f.src)
		if err != nil {
			return "", nil, err
		}
		info, err := os.Stat(f.src)
		if err != nil {
			return "", nil, err
		}
		inv = append(inv, release.ManifestRuntimeFile{
			Path:   f.rel,
			SHA256: sha,
			Size:   info.Size(),
		})
	}
	sort.Slice(inv, func(i, j int) bool { return inv[i].Path < inv[j].Path })
	return dest, inv, nil
}

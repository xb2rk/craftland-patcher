// Package specs loads, validates, selects and applies app.asar patch
// specs (JSON). It is a Go port of the former Python builder asar-patches/tools/build_asar.py (now internal/asarbuild)
// (load_specs + apply_specs) and validate_specs.py, preserving their
// validation rules, selection semantics, ADR-004 deny-list, and error
// contexts. Text replacement goes through internal/asar so both
// toolchains apply identical semantics.
package specs

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"craftland/internal/asar"
)

// DenyList holds ADR-004 rejected spec ids. Building with any of them
// selected is refused unless explicitly overridden.
var DenyList = map[string]bool{
	"cache-server-v2":  true,
	"cache-server":     true,
	"cache-ram":        true,
	"cache-headers":    true,
	"cache-diagnostic": true,
	"server-tuning":    true,
}

// Replacement is one find/replace/count rule in a spec file entry.
// Count is a pointer so validation can distinguish a missing count
// (apply defaults to 1) from an explicit invalid value, mirroring
// validate_specs.py.
type Replacement struct {
	Find    string `json:"find"`
	Replace string `json:"replace"`
	Count   *int   `json:"count"`
}

// CountOrDefault returns the expected occurrence count (default 1).
func (r Replacement) CountOrDefault() int {
	if r.Count == nil {
		return 1
	}
	return *r.Count
}

// ReplaceFile replaces a whole leaf from a source file whose SHA256 is pinned.
type ReplaceFile struct {
	Source string `json:"source"`
	SHA256 string `json:"sha256"`
}

// FileEntry targets one leaf path in the stock asar, with exactly one
// of Replacements or ReplaceFile.
type FileEntry struct {
	Path         string        `json:"path"`
	Kind         string        `json:"kind"`
	Replacements []Replacement `json:"replacements"`
	ReplaceFile  *ReplaceFile  `json:"replace_file"`
}

// MaxFormat is the highest spec format version this builder
// understands. Absent "format" means 0 (the original shape).
const MaxFormat = 1

// Spec is one patch-spec JSON document.
type Spec struct {
	Format int         `json:"format"`
	ID     string      `json:"id"`
	Title  string      `json:"title"`
	Risk   string      `json:"risk"`
	Files  []FileEntry `json:"files"`
	Source string      `json:"-"`
}

func nonEmptyStr(s string) bool { return strings.TrimSpace(s) != "" }

// ValidateDir validates every *.json spec in a directory
// (non-recursive) and returns all errors, mirroring validate_specs.py.
func ValidateDir(dir string) []string {
	var errors []string
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []string{fmt.Sprintf("specs dir not found: %s", dir)}
	}
	var paths []string
	for _, e := range entries {
		// active.json (selection), signatures.json (B1 registry) and
		// anchor-allowlist.json (B7) are builder aux data, not specs.
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") && !IsAuxSpecFile(e.Name()) {
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		return []string{fmt.Sprintf("no *.json specs found in %s", dir)}
	}
	seenIDs := map[string]string{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			errors = append(errors, fmt.Sprintf("%s: %v", path, err))
			continue
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			errors = append(errors, fmt.Sprintf("%s: invalid JSON: %v", path, err))
			continue
		}
		if raw == nil {
			errors = append(errors, fmt.Sprintf("%s: top level must be a JSON object", path))
			continue
		}
		var spec Spec
		if err := json.Unmarshal(data, &spec); err != nil {
			errors = append(errors, fmt.Sprintf("%s: invalid JSON: %v", path, err))
			continue
		}
		if spec.Format < 0 || spec.Format > MaxFormat {
			errors = append(errors, fmt.Sprintf("%s: unsupported spec format %d (max %d)", path, spec.Format, MaxFormat))
		}
		sid := spec.ID
		if !nonEmptyStr(sid) {
			errors = append(errors, fmt.Sprintf("%s: missing or empty 'id'", path))
		} else if prev, dup := seenIDs[sid]; dup {
			errors = append(errors, fmt.Sprintf("duplicate spec id '%s' in %s and %s", sid, prev, path))
		} else {
			seenIDs[sid] = path
		}
		if !nonEmptyStr(spec.Title) {
			errors = append(errors, fmt.Sprintf("%s: missing or empty 'title'", path))
		}
		if !nonEmptyStr(spec.Risk) {
			errors = append(errors, fmt.Sprintf("%s: missing or empty 'risk'", path))
		}
		if len(spec.Files) == 0 {
			errors = append(errors, fmt.Sprintf("%s: 'files' must be a non-empty list", path))
			continue
		}
		findsByPath := map[string]map[string]int{}
		for _, entry := range spec.Files {
			fpath := entry.Path
			if !nonEmptyStr(fpath) {
				errors = append(errors, fmt.Sprintf("%s: file entry missing 'path'", path))
				continue
			}
			hasRepl := entry.Replacements != nil
			// Presence of the key matters, mirroring Python: a nil slice
			// after JSON unmarshal means the key was absent, an empty
			// array unmarshals to a non-nil empty slice.
			hasFile := entry.ReplaceFile != nil
			if hasRepl == hasFile {
				errors = append(errors, fmt.Sprintf("%s: %s: give exactly one of 'replacements' / 'replace_file'", path, fpath))
				continue
			}
			if hasFile {
				if entry.ReplaceFile.Source == "" {
					errors = append(errors, fmt.Sprintf("%s: %s: 'replace_file' must be an object with a 'source'", path, fpath))
				}
				continue
			}
			if len(entry.Replacements) == 0 {
				errors = append(errors, fmt.Sprintf("%s: %s: 'replacements' must be a non-empty list", path, fpath))
				continue
			}
			seenFinds, ok := findsByPath[fpath]
			if !ok {
				seenFinds = map[string]int{}
				findsByPath[fpath] = seenFinds
			}
			for idx, r := range entry.Replacements {
				where := fmt.Sprintf("%s: %s replacements[%d]", path, fpath, idx)
				if r.Find == "" {
					errors = append(errors, fmt.Sprintf("%s: missing or empty 'find'", where))
				} else if prev, dup := seenFinds[r.Find]; dup {
					errors = append(errors, fmt.Sprintf("%s: %s: duplicate 'find' at replacements[%d] (first at replacements[%d]): %s", path, fpath, idx, prev, preview(r.Find)))
				} else {
					seenFinds[r.Find] = idx
				}
				if r.Count == nil {
					errors = append(errors, fmt.Sprintf("%s: missing 'count'", where))
				} else if *r.Count < 1 {
					errors = append(errors, fmt.Sprintf("%s: 'count' must be an integer >= 1, got %d", where, *r.Count))
				}
			}
		}
	}
	// Aux builder data beside the specs is schema-validated here too,
	// so `asar validate` catches a broken registry/allowlist before a
	// strict build does.
	if _, _, err := LoadSignatureRegistry(dir); err != nil {
		errors = append(errors, err.Error())
	}
	if _, _, err := LoadAnchorAllowlist(dir); err != nil {
		errors = append(errors, err.Error())
	}
	if _, _, err := LoadDupAllowlist(dir); err != nil {
		errors = append(errors, err.Error())
	}
	return errors
}

func preview(s string) string {
	r := []rune(s)
	if len(r) > 90 {
		return fmt.Sprintf("%q", string(r[:90]))
	}
	return fmt.Sprintf("%q", s)
}

// LoadSpecs loads and lightly validates every spec JSON in a directory
// (fail-fast), mirroring build_asar.load_specs. Files are returned in
// sorted path order, which is also the application order.
func LoadSpecs(dir string) ([]*Spec, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("specs dir not found: %s", dir)
	}
	var paths []string
	for _, e := range entries {
		// active.json (selection), signatures.json (B1 registry) and
		// anchor-allowlist.json (B7) are builder aux data, not specs.
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") && !IsAuxSpecFile(e.Name()) {
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		return nil, fmt.Errorf("no *.json specs found in %s", dir)
	}
	var specs []*Spec
	seen := map[string]string{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var spec Spec
		if err := json.Unmarshal(data, &spec); err != nil {
			return nil, fmt.Errorf("%s: invalid JSON: %v", path, err)
		}
		if spec.Format < 0 || spec.Format > MaxFormat {
			return nil, fmt.Errorf("%s: unsupported spec format %d (max %d)", path, spec.Format, MaxFormat)
		}
		if spec.ID == "" {
			return nil, fmt.Errorf("%s: missing 'id'", path)
		}
		if prev, dup := seen[spec.ID]; dup {
			return nil, fmt.Errorf("duplicate spec id '%s' in %s and %s", spec.ID, prev, path)
		}
		seen[spec.ID] = path
		if len(spec.Files) == 0 {
			return nil, fmt.Errorf("%s: 'files' must be a non-empty list", path)
		}
		for _, entry := range spec.Files {
			if entry.Path == "" {
				return nil, fmt.Errorf("%s: file entry missing 'path'", path)
			}
			hasRepl := entry.Replacements != nil
			hasFile := entry.ReplaceFile != nil
			if hasRepl == hasFile {
				return nil, fmt.Errorf("%s: %s: give exactly one of 'replacements' / 'replace_file'", path, entry.Path)
			}
			if hasRepl && len(entry.Replacements) == 0 {
				return nil, fmt.Errorf("%s: %s: empty 'replacements'", path, entry.Path)
			}
		}
		spec.Source = path
		s := spec
		specs = append(specs, &s)
	}
	return specs, nil
}

// IDs returns the spec ids in load order.
func IDs(list []*Spec) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = s.ID
	}
	return out
}

// Select applies --only then --exclude selection, mirroring the Python
// builder, and reports unknown ids as errors.
func Select(all []*Spec, only, exclude []string) ([]*Spec, []string, error) {
	known := map[string]bool{}
	for _, s := range all {
		known[s.ID] = true
	}
	for _, sid := range append(append([]string{}, exclude...), only...) {
		if !known[sid] {
			return nil, nil, fmt.Errorf("unknown spec id '%s' (known: %s)", sid, strings.Join(IDs(all), ", "))
		}
	}
	onlySet := map[string]bool{}
	for _, id := range only {
		onlySet[id] = true
	}
	excludeSet := map[string]bool{}
	for _, id := range exclude {
		excludeSet[id] = true
	}
	var selected, skipped []*Spec
	var skippedIDs []string
	for _, s := range all {
		keep := true
		if len(only) > 0 && !onlySet[s.ID] {
			keep = false
		}
		if excludeSet[s.ID] {
			keep = false
		}
		if keep {
			selected = append(selected, s)
		} else {
			skipped = append(skipped, s)
			skippedIDs = append(skippedIDs, s.ID)
		}
	}
	_ = skipped
	return selected, skippedIDs, nil
}

// ActiveSelection reads dir/active.json: {"selected": [spec ids in
// apply order]}. present=false means the directory has no selection
// manifest and callers fall back to glob+exclude selection. The file
// is copied through staging like every other *.json in specs/, so a
// production build always carries its selection explicitly.
func ActiveSelection(dir string) (ids []string, present bool, err error) {
	data, err := os.ReadFile(filepath.Join(dir, "active.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var doc struct {
		Selected []string `json:"selected"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, true, fmt.Errorf("active.json: invalid JSON: %v", err)
	}
	if len(doc.Selected) == 0 {
		return nil, true, fmt.Errorf("active.json: 'selected' must be a non-empty list")
	}
	return doc.Selected, true, nil
}

// SelectActive resolves an explicit selection list against loaded
// specs, preserving list order as apply order. Unknown or duplicated
// ids are errors; specs present but not listed are reported skipped.
func SelectActive(all []*Spec, ids []string) ([]*Spec, []string, error) {
	byID := map[string]*Spec{}
	for _, s := range all {
		byID[s.ID] = s
	}
	seen := map[string]bool{}
	var selected []*Spec
	for _, id := range ids {
		if seen[id] {
			return nil, nil, fmt.Errorf("active.json: duplicate selected id '%s'", id)
		}
		seen[id] = true
		s, ok := byID[id]
		if !ok {
			return nil, nil, fmt.Errorf("active.json: unknown spec id '%s' (known: %s)", id, strings.Join(IDs(all), ", "))
		}
		selected = append(selected, s)
	}
	var skipped []string
	for _, s := range all {
		if !seen[s.ID] {
			skipped = append(skipped, s.ID)
		}
	}
	return selected, skipped, nil
}

// DeniedSelected returns deny-listed ids among selected specs.
func DeniedSelected(selected []*Spec) []string {
	var out []string
	for _, s := range selected {
		if DenyList[s.ID] {
			out = append(out, s.ID)
		}
	}
	return out
}

// PerSpec summarises one applied spec for build reporting.
type PerSpec struct {
	ID       string
	Files    int
	Entries  int
	Expected int
}

// Apply applies selected specs cumulatively onto blobs (leaf path ->
// stock bytes), mirroring apply_specs semantics: replace_file sources
// resolve relative to repoRoot when not absolute and are SHA-pinned;
// text replacements see the output of earlier specs on the same leaf.
// log receives progress lines (may be nil).
func Apply(selected []*Spec, blobs map[string][]byte, repoRoot string, log func(string)) (map[string][]byte, []string, []PerSpec, error) {
	return ApplyWithChunks(selected, blobs, nil, repoRoot, log)
}

// ApplyWithChunks is Apply with a caller-computed chunk map (nil means
// compute lazily as before), so a build that already resolved chunk
// addresses for its gates does not pay a second full ChunkMap scan.
func ApplyWithChunks(selected []*Spec, blobs map[string][]byte, chunksIn map[string]string, repoRoot string, log func(string)) (map[string][]byte, []string, []PerSpec, error) {
	if log == nil {
		log = func(string) {}
	}
	repls := map[string][]byte{}
	chunkMap := chunksIn
	var chunkErr error
	resolvePath := func(p string) (string, error) {
		if strings.HasPrefix(p, "chunk:") && chunkMap == nil && chunkErr == nil {
			chunkMap, chunkErr = ChunkMap(blobs)
		}
		if chunkErr != nil {
			return "", chunkErr
		}
		return resolveSpecPath(p, blobs, chunkMap)
	}
	var patchedPaths []string
	var perSpec []PerSpec
	for _, spec := range selected {
		nEntries, expected := 0, 0
		for _, entry := range spec.Files {
			nEntries += len(entry.Replacements)
			for _, r := range entry.Replacements {
				expected += r.CountOrDefault()
			}
			path, rerr := resolvePath(entry.Path)
			if rerr != nil {
				return nil, nil, nil, fmt.Errorf("[%s] %s: %v", spec.ID, entry.Path, rerr)
			}
			if _, ok := blobs[path]; !ok {
				return nil, nil, nil, fmt.Errorf("[%s] path not in stock asar: %s", spec.ID, path)
			}
			if entry.ReplaceFile != nil {
				rf := entry.ReplaceFile
				source := rf.Source
				if !filepath.IsAbs(source) {
					source = filepath.Join(repoRoot, source)
				}
				data, err := os.ReadFile(source)
				if err != nil {
					return nil, nil, nil, fmt.Errorf("[%s] replace_file source not found: %s", spec.ID, source)
				}
				pin := rf.SHA256
				if pin == "" {
					return nil, nil, nil, fmt.Errorf("[%s] %s: replace_file.sha256 pin missing", spec.ID, path)
				}
				sum := sha256.Sum256(data)
				got := hex.EncodeToString(sum[:])
				if !strings.EqualFold(got, pin) {
					return nil, nil, nil, fmt.Errorf("[%s] %s: sha256 mismatch for %s\n  expected %s\n  got      %s", spec.ID, path, source, strings.ToLower(pin), got)
				}
				log(fmt.Sprintf("[%s] replace_file %s <- %s (%d bytes, sha256 %s... OK)", spec.ID, path, rf.Source, len(data), got[:16]))
				repls[path] = data
			} else {
				src, ok := repls[path]
				if !ok {
					src = blobs[path]
				}
				if !utf8.Valid(src) {
					return nil, nil, nil, fmt.Errorf("[%s] %s: leaf is not valid UTF-8", spec.ID, path)
				}
				origLen := utf8.RuneCount(src)
				rules := make([]asar.TextReplacement, len(entry.Replacements))
				for i, r := range entry.Replacements {
					rules[i] = asar.TextReplacement{Find: r.Find, Replace: r.Replace, Count: r.CountOrDefault()}
				}
				newData, err := asar.ApplyTextReplacements(src, rules)
				if err != nil {
					return nil, nil, nil, fmt.Errorf("[%s] %s: %v", spec.ID, path, err)
				}
				log(fmt.Sprintf("[%s] patched %s: %d -> %d chars", spec.ID, path, origLen, utf8.RuneCount(newData)))
				repls[path] = newData
			}
			found := false
			for _, p := range patchedPaths {
				if p == path {
					found = true
					break
				}
			}
			if !found {
				patchedPaths = append(patchedPaths, path)
			}
		}
		perSpec = append(perSpec, PerSpec{ID: spec.ID, Files: len(spec.Files), Entries: nEntries, Expected: expected})
	}
	return repls, patchedPaths, perSpec, nil
}

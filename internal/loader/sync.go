package loader

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Sync exit categories mirroring sync_patchmods.py: usage/validation
// failures exit 2, post-copy hash-verification failures exit 1.
var (
	ErrSyncUsage  = errors.New("sync usage/validation error")
	ErrSyncVerify = errors.New("sync hash verification failed")
)

type syncError struct {
	kind error
	msg  string
}

func (e *syncError) Error() string { return e.msg }
func (e *syncError) Is(target error) bool {
	return e.kind == target
}

func usageErr(format string, args ...any) error {
	return &syncError{kind: ErrSyncUsage, msg: fmt.Sprintf(format, args...)}
}

func verifyErr(format string, args ...any) error {
	return &syncError{kind: ErrSyncVerify, msg: fmt.Sprintf(format, args...)}
}

// SyncOptions configures SyncPatchmods.
type SyncOptions struct {
	SourceRoot  string // layout root holding manifest.json + modules/
	DestRoot    string // destination _patchmods dir (required)
	LiveInstall string // resolved live Studio install dir for the guard
	AllowLive   bool
	Apply       bool
	Out         io.Writer
}

func resolvePath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}

// IsInside reports whether path (resolved) is inside parent (resolved),
// including equality, mirroring Python's Path.relative_to check.
func IsInside(path, parent string) bool {
	rp := resolvePath(parent)
	rel, err := filepath.Rel(rp, resolvePath(path))
	if err != nil {
		return strings.HasPrefix(strings.ToLower(resolvePath(path)), strings.ToLower(rp))
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func pyReprValue(v any) string {
	switch t := v.(type) {
	case nil:
		return "None"
	case string:
		return pyReprString(t)
	case json.Number:
		return t.String()
	case bool:
		if t {
			return "True"
		}
		return "False"
	default:
		return fmt.Sprintf("%v", t)
	}
}

func pyReprString(s string) string {
	var b strings.Builder
	b.WriteByte('\'')
	for _, r := range s {
		switch r {
		case '\'':
			b.WriteString(`\'`)
		case '\\':
			b.WriteString(`\\`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('\'')
	return b.String()
}

type syncPlanEntry struct {
	rel, src, dst string
	data          []byte
	sha           string
	action        string // create | overwrite | unchanged
}

// SyncPatchmods copies manifest.json + modules/*.js from SourceRoot
// to DestRoot, SHA256-verifying every copied file. Dry-run (Apply
// false) prints the plan and writes nothing (not even the dest dir).
// Nothing is ever deleted: unknown destination files are preserved
// and listed.
func SyncPatchmods(opts SyncOptions) error {
	out := opts.Out
	if out == nil {
		out = io.Discard
	}
	if opts.DestRoot == "" {
		return usageErr("--dest is required")
	}
	sourceRoot := resolvePath(opts.SourceRoot)
	destRoot := resolvePath(opts.DestRoot)
	liveInstall := resolvePath(opts.LiveInstall)

	if IsInside(destRoot, liveInstall) && !opts.AllowLive {
		return usageErr("refusing destination inside the live Craftland Studio install: %s "+
			"(pass --allow-live only for an explicit parent-approved live sync; "+
			"the prototype default is a staging/throwaway dest such as staging/_patchmods (under asar-loader/))", destRoot)
	}

	manifestSrc := filepath.Join(sourceRoot, "manifest.json")
	manifestData, err := os.ReadFile(manifestSrc)
	if err != nil {
		return usageErr("source manifest not found: %s", manifestSrc)
	}
	dec := json.NewDecoder(bytes.NewReader(manifestData))
	dec.UseNumber()
	var manifest map[string]any
	if err := dec.Decode(&manifest); err != nil {
		return usageErr("source manifest unparseable (%s): %v", manifestSrc, err)
	}
	if manifest == nil {
		manifest = map[string]any{}
	}
	modulesDir := filepath.Join(sourceRoot, "modules")
	if info, err := os.Stat(modulesDir); err != nil || !info.IsDir() {
		return usageErr("source modules dir not found: %s", modulesDir)
	}
	jsFiles, err := filepath.Glob(filepath.Join(modulesDir, "*.js"))
	if err != nil {
		return usageErr("%v", err)
	}
	var jsNames []string
	for _, p := range jsFiles {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			jsNames = append(jsNames, filepath.Base(p))
		}
	}
	sort.Strings(jsNames)

	var listed []string
	if mods, ok := manifest["modules"].([]any); ok {
		for _, m := range mods {
			f := ""
			if obj, ok := m.(map[string]any); ok {
				if s, ok := obj["file"].(string); ok {
					f = s
				}
			}
			listed = append(listed, f)
		}
	}
	jsSet := map[string]bool{}
	for _, n := range jsNames {
		jsSet[n] = true
	}
	for _, f := range listed {
		normalized := strings.ReplaceAll(f, "\\", "/")
		name := normalized
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[i+1:]
		}
		if "modules/"+name != normalized || !jsSet[name] {
			return usageErr("manifest module file %s has no matching modules/%s in source", pyReprString(f), name)
		}
	}
	listedNameSet := map[string]bool{}
	for _, f := range listed {
		normalized := strings.ReplaceAll(f, "\\", "/")
		name := normalized
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[i+1:]
		}
		listedNameSet[name] = true
	}
	var listedNames []string
	for n := range listedNameSet {
		listedNames = append(listedNames, n)
	}
	sort.Strings(listedNames)
	var orphans []string
	for _, n := range jsNames {
		if !listedNameSet[n] {
			orphans = append(orphans, n)
		}
	}
	if len(orphans) > 0 {
		fmt.Fprintf(out, "NOTE: modules/*.js not listed in manifest (will still sync, loader will ignore them): %s\n", strings.Join(orphans, ", "))
	}

	managedRel := []string{"manifest.json"}
	for _, n := range jsNames {
		managedRel = append(managedRel, "modules/"+n)
	}
	if destRoot == sourceRoot {
		return usageErr("refusing --dest equal to the source layout root: %s", destRoot)
	}

	var plan []syncPlanEntry
	for _, rel := range managedRel {
		src := filepath.Join(sourceRoot, filepath.FromSlash(rel))
		data, err := os.ReadFile(src)
		if err != nil {
			return usageErr("managed source file missing: %s", src)
		}
		sum := sha256.Sum256(data)
		sha := hex.EncodeToString(sum[:])
		dst := filepath.Join(destRoot, filepath.FromSlash(rel))
		action := "create"
		if _, err := os.Stat(dst); err == nil {
			dstData, rerr := os.ReadFile(dst)
			if rerr == nil {
				dsum := sha256.Sum256(dstData)
				if hex.EncodeToString(dsum[:]) == sha {
					action = "unchanged"
				} else {
					action = "overwrite"
				}
			}
		}
		plan = append(plan, syncPlanEntry{rel: rel, src: src, dst: dst, data: data, sha: sha, action: action})
	}

	fmt.Fprintln(out, "sync_patchmods plan")
	modulesList := strings.Join(listedNames, ", ")
	if modulesList == "" {
		modulesList = "(none)"
	}
	fmt.Fprintf(out, "  source:      %s (manifest version=%s stockPackage=%s modules=%s)\n",
		sourceRoot, pyReprValue(manifest["version"]), pyReprValue(manifest["stockPackage"]), modulesList)
	fmt.Fprintf(out, "  destination: %s\n", destRoot)
	liveSuffix := ""
	if IsInside(destRoot, liveInstall) {
		liveSuffix = "  <-- destination IS inside live install (--allow-live given)"
	}
	fmt.Fprintf(out, "  live install dir: %s%s\n", liveInstall, liveSuffix)
	mode := "DRY-RUN (no writes; pass --apply to write)"
	if opts.Apply {
		mode = "APPLY (will write)"
	}
	fmt.Fprintf(out, "  mode: %s\n", mode)
	for _, e := range plan {
		fmt.Fprintf(out, "  %-28s -> %-28s %8d bytes sha256=%s %s\n", e.rel, e.rel, len(e.data), e.sha[:16]+"...", strings.ToUpper(e.action))
	}

	managedSet := map[string]bool{}
	for _, r := range managedRel {
		managedSet[r] = true
	}
	var preserved, staleManaged []string
	if info, err := os.Stat(destRoot); err == nil && info.IsDir() {
		_ = filepath.WalkDir(destRoot, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			rel, rerr := filepath.Rel(destRoot, path)
			if rerr != nil {
				return nil
			}
			relPosix := filepath.ToSlash(rel)
			if managedSet[relPosix] {
				return nil
			}
			if strings.HasPrefix(relPosix, "modules/") && strings.HasSuffix(relPosix, ".js") {
				staleManaged = append(staleManaged, relPosix)
			} else {
				preserved = append(preserved, relPosix)
			}
			return nil
		})
	}
	sort.Strings(preserved)
	sort.Strings(staleManaged)
	for _, rel := range preserved {
		fmt.Fprintf(out, "  PRESERVE (unknown file, untouched): %s\n", rel)
	}
	for _, rel := range staleManaged {
		fmt.Fprintf(out, "  PRESERVE (modules/*.js not in source/manifest, untouched): %s\n", rel)
	}

	if !opts.Apply {
		fmt.Fprintln(out, "DRY-RUN: no files written. Re-run with --apply to copy + SHA256-verify.")
		return nil
	}
	for _, e := range plan {
		if e.action == "unchanged" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(e.dst), 0o755); err != nil {
			return fmt.Errorf("write %s: %w", e.dst, err)
		}
		if err := os.WriteFile(e.dst, e.data, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", e.dst, err)
		}
	}
	var failures []string
	for _, e := range plan {
		data, err := os.ReadFile(e.dst)
		if err != nil {
			failures = append(failures, e.rel+": missing after copy")
			continue
		}
		sum := sha256.Sum256(data)
		got := hex.EncodeToString(sum[:])
		ok := got == e.sha
		mark := "OK  "
		if !ok {
			mark = "FAIL"
		}
		fmt.Fprintf(out, "  VERIFY %s %s sha256=%s\n", mark, e.rel, got)
		if !ok {
			failures = append(failures, fmt.Sprintf("%s: sha256 mismatch source=%s dest=%s", e.rel, e.sha, got))
		}
	}
	if len(failures) > 0 {
		fmt.Fprintln(out, "SYNC FAILED (hash verification):")
		for _, f := range failures {
			fmt.Fprintf(out, "  - %s\n", f)
		}
		return &syncError{kind: ErrSyncVerify, msg: "sync hash verification failed"}
	}
	fmt.Fprintf(out, "SYNC OK: %d file(s) in %s hash-verified against %s (nothing deleted)\n", len(plan), destRoot, sourceRoot)
	return nil
}

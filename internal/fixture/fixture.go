// Package fixture bootstraps a clean Craftland project fixture from
// a template project, ported from fixtures/bootstrap_fixture.py.
// Only Assets/, Libraries/ and fcconfig.json are copied, skipping
// Cache/, Temp/, .git/, graphify-out/, tools/ and .codex/ at any
// depth; the empty Temp/UGCLanguage structure is then created.
// Default mode is dry-run (plan only, nothing written).
package fixture

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var excludedNames = map[string]bool{
	"cache": true, "temp": true, ".git": true,
	"graphify-out": true, "tools": true, ".codex": true,
}

// CopyDirs are the project subdirectories copied wholesale (minus exclusions).
var CopyDirs = []string{"Assets", "Libraries"}

// CopyFiles are the project-root files copied when present.
var CopyFiles = []string{"fcconfig.json"}

var emptyDirs = []string{
	filepath.Join("Temp", "UGCLanguage", "editorGen"),
	filepath.Join("Temp", "UGCLanguage", "compiled"),
}

// Summary aggregates one plan.
type Summary struct {
	Files        int
	Bytes        int64
	DirsCreated  int
	SkippedDirs  []string
	Warnings     []string
	PerSource    map[string]SourceStats
	PerSourceOrd []string
}

// SourceStats is per-source file/byte totals.
type SourceStats struct {
	Files int
	Bytes int64
}

func isExcluded(relParts []string) bool {
	for _, p := range relParts {
		if excludedNames[strings.ToLower(p)] {
			return true
		}
	}
	return false
}

func lowerSortNames(entries []os.DirEntry) []os.DirEntry {
	sort.Slice(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].Name()) < strings.ToLower(entries[j].Name())
	})
	return entries
}

// BuildPlan returns (planLines, summary) without writing anything.
func BuildPlan(template, target string) ([]string, Summary) {
	var lines []string
	summary := Summary{
		SkippedDirs: []string{},
		Warnings:    []string{},
		PerSource:   map[string]SourceStats{},
	}
	for _, name := range CopyDirs {
		stats := SourceStats{}
		summary.PerSource[name] = stats
		summary.PerSourceOrd = append(summary.PerSourceOrd, name)
		srcDir := filepath.Join(template, name)
		if info, err := os.Stat(srcDir); err != nil || !info.IsDir() {
			summary.Warnings = append(summary.Warnings, fmt.Sprintf("%s/ not found in template (skipped)", name))
			lines = append(lines, fmt.Sprintf("SKIP  %s/ (missing in template)", name))
			continue
		}
		lines = append(lines, fmt.Sprintf("SOURCE %s/", name))
		lines = append(lines, fmt.Sprintf("MKDIR %s", filepath.Join(target, name)))
		summary.DirsCreated++

		var walk func(dirPath, rel string)
		walk = func(dirPath, rel string) {
			entries, err := os.ReadDir(dirPath)
			if err != nil {
				return
			}
			entries = lowerSortNames(entries)
			type subdir struct{ path, rel string }
			var subs []subdir
			for _, entry := range entries {
				entryRel := filepath.Join(rel, entry.Name())
				isSymlink := entry.Type()&os.ModeSymlink != 0
				if entry.IsDir() && !isSymlink {
					if excludedNames[strings.ToLower(entry.Name())] {
						summary.SkippedDirs = append(summary.SkippedDirs, filepath.ToSlash(entryRel)+"/")
						lines = append(lines, fmt.Sprintf("PRUNE %s/ (excluded name)", filepath.ToSlash(entryRel)))
						continue
					}
					subs = append(subs, subdir{filepath.Join(dirPath, entry.Name()), entryRel})
				} else if isSymlink && entry.IsDir() {
					// DirEntry.IsDir follows the link target type bits;
					// check symlink-to-dir via Stat.
					if info, err := os.Stat(filepath.Join(dirPath, entry.Name())); err == nil && info.IsDir() {
						summary.SkippedDirs = append(summary.SkippedDirs, filepath.ToSlash(entryRel)+"/ (symlink dir)")
						lines = append(lines, fmt.Sprintf("SKIP  %s/ (symlink directory)", filepath.ToSlash(entryRel)))
						continue
					}
					// Symlink to a file falls through to copy handling.
					stats.Files++
					st := fileSize(filepath.Join(dirPath, entry.Name()))
					stats.Bytes += st
					summary.Files++
					summary.Bytes += st
					summary.PerSource[name] = stats
					if !isExcluded(strings.Split(entryRel, string(filepath.Separator))) {
						lines = append(lines, fmt.Sprintf("COPY  %s -> %s (%d bytes)", entryRel, filepath.Join(target, entryRel), st))
					}
				} else {
					parts := strings.Split(entryRel, string(filepath.Separator))
					if isExcluded(parts) {
						continue
					}
					info, err := entry.Info()
					if err != nil {
						summary.Warnings = append(summary.Warnings, fmt.Sprintf("cannot stat %s: %v", entryRel, err))
						continue
					}
					stats.Files++
					stats.Bytes += info.Size()
					summary.Files++
					summary.Bytes += info.Size()
					summary.PerSource[name] = stats
					lines = append(lines, fmt.Sprintf("COPY  %s -> %s (%d bytes)", entryRel, filepath.Join(target, entryRel), info.Size()))
				}
			}
			for _, s := range subs {
				lines = append(lines, fmt.Sprintf("MKDIR %s", filepath.Join(target, s.rel)))
				summary.DirsCreated++
				walk(s.path, s.rel)
			}
		}
		walk(srcDir, name)
	}

	for _, name := range CopyFiles {
		stats := SourceStats{}
		summary.PerSource[name] = stats
		summary.PerSourceOrd = append(summary.PerSourceOrd, name)
		srcFile := filepath.Join(template, name)
		info, err := os.Stat(srcFile)
		if err != nil || info.IsDir() {
			summary.Warnings = append(summary.Warnings, fmt.Sprintf("%s not found in template (skipped)", name))
			lines = append(lines, fmt.Sprintf("SKIP  %s (missing in template)", name))
			continue
		}
		stats.Files = 1
		stats.Bytes = info.Size()
		summary.PerSource[name] = stats
		summary.Files++
		summary.Bytes += info.Size()
		lines = append(lines, fmt.Sprintf("COPY  %s -> %s (%d bytes)", name, filepath.Join(target, name), info.Size()))
	}

	for _, rel := range emptyDirs {
		lines = append(lines, fmt.Sprintf("MKDIR %s (empty)", filepath.Join(target, rel)))
		summary.DirsCreated++
	}
	return lines, summary
}

func fileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

func copyPreserve(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err := os.WriteFile(dst, data, info.Mode().Perm()); err != nil {
		return err
	}
	return os.Chtimes(dst, info.ModTime(), info.ModTime())
}

// ExecutePlan executes a collection plan produced by BuildPlan.
func ExecutePlan(template, target string) (int, error) {
	copied := 0
	for _, name := range CopyDirs {
		srcDir := filepath.Join(template, name)
		if info, err := os.Stat(srcDir); err != nil || !info.IsDir() {
			continue
		}
		var walk func(dirPath, rel string) error
		walk = func(dirPath, rel string) error {
			if err := os.MkdirAll(filepath.Join(target, rel), 0o755); err != nil {
				return err
			}
			entries, err := os.ReadDir(dirPath)
			if err != nil {
				return err
			}
			for _, entry := range lowerSortNames(entries) {
				entryRel := filepath.Join(rel, entry.Name())
				srcPath := filepath.Join(dirPath, entry.Name())
				isSymlink := entry.Type()&os.ModeSymlink != 0
				if entry.IsDir() && !isSymlink {
					if excludedNames[strings.ToLower(entry.Name())] {
						continue
					}
					if err := walk(srcPath, entryRel); err != nil {
						return err
					}
					continue
				}
				if isSymlink {
					if info, err := os.Stat(srcPath); err == nil && info.IsDir() {
						continue
					}
				}
				if isExcluded(strings.Split(entryRel, string(filepath.Separator))) {
					continue
				}
				dest := filepath.Join(target, entryRel)
				if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
					return err
				}
				if err := copyPreserve(srcPath, dest); err != nil {
					return err
				}
				copied++
			}
			return nil
		}
		if err := walk(srcDir, name); err != nil {
			return copied, err
		}
	}
	for _, name := range CopyFiles {
		srcFile := filepath.Join(template, name)
		if _, err := os.Stat(srcFile); err == nil {
			dest := filepath.Join(target, name)
			if err := copyPreserve(srcFile, dest); err != nil {
				return copied, err
			}
			copied++
		}
	}
	for _, rel := range emptyDirs {
		if err := os.MkdirAll(filepath.Join(target, rel), 0o755); err != nil {
			return copied, err
		}
	}
	return copied, nil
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

// Options configures Run.
type Options struct {
	Template string
	Target   string
	Execute  bool
	Out      io.Writer
	ErrOut   io.Writer
}

// Run mirrors bootstrap_fixture.main exit codes (0 ok, 2 usage/IO).
func Run(opts Options) int {
	out := opts.Out
	if out == nil {
		out = io.Discard
	}
	errOut := opts.ErrOut
	if errOut == nil {
		errOut = io.Discard
	}
	if info, err := os.Stat(opts.Template); err != nil || !info.IsDir() {
		fmt.Fprintf(errOut, "ERROR: template is not a directory: %s\n", opts.Template)
		return 2
	}
	templateResolved := resolvePath(opts.Template)
	targetResolved := resolvePath(opts.Target)
	if targetResolved == templateResolved ||
		isStrictInside(targetResolved, templateResolved) ||
		isStrictInside(templateResolved, targetResolved) {
		fmt.Fprintln(errOut, "ERROR: --target must not be the template, inside it, or contain it")
		return 2
	}
	lines, summary := BuildPlan(opts.Template, opts.Target)
	mb := func(n int64) string { return fmt.Sprintf("%.2f MiB", float64(n)/1048576) }
	fmt.Fprintln(out, "=== bootstrap_fixture plan ===")
	mode := "DRY-RUN (default, nothing will be written)"
	if opts.Execute {
		mode = "EXECUTE"
	}
	fmt.Fprintf(out, "mode     : %s\n", mode)
	fmt.Fprintf(out, "template : %s\n", opts.Template)
	fmt.Fprintf(out, "target   : %s\n", opts.Target)
	var excluded []string
	for n := range excludedNames {
		excluded = append(excluded, n)
	}
	sort.Strings(excluded)
	fmt.Fprintf(out, "excluded names (any depth): %s\n", strings.Join(excluded, ", "))
	fmt.Fprintln(out, "--- per-source totals ---")
	for _, name := range summary.PerSourceOrd {
		st := summary.PerSource[name]
		fmt.Fprintf(out, "%s: %d files, %d bytes (%s)\n", name, st.Files, st.Bytes, mb(st.Bytes))
	}
	fmt.Fprintf(out, "TOTAL: %d files, %d bytes (%s), %d directories to create\n",
		summary.Files, summary.Bytes, mb(summary.Bytes), summary.DirsCreated)
	if len(summary.SkippedDirs) > 0 {
		fmt.Fprintf(out, "skipped/pruned dirs (%d):\n", len(summary.SkippedDirs))
		for _, s := range summary.SkippedDirs {
			fmt.Fprintf(out, "  PRUNE %s\n", s)
		}
	}
	for _, w := range summary.Warnings {
		fmt.Fprintf(out, "WARNING: %s\n", w)
	}
	fmt.Fprintln(out, "--- plan ---")
	for _, line := range lines {
		fmt.Fprintln(out, line)
	}
	if !opts.Execute {
		fmt.Fprintln(out, "DRY-RUN: no files written. Re-run with --execute to perform the copy.")
		return 0
	}
	copied, err := ExecutePlan(opts.Template, opts.Target)
	if err != nil {
		fmt.Fprintf(errOut, "ERROR: %v\n", err)
		return 2
	}
	for _, rel := range emptyDirs {
		fmt.Fprintf(out, "MKDIR %s (empty)\n", filepath.Join(opts.Target, rel))
	}
	fmt.Fprintf(out, "EXECUTE done: copied %d files, %d bytes into %s\n", copied, summary.Bytes, opts.Target)
	return 0
}

func isStrictInside(child, parent string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

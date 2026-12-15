package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"craftland/internal/diag"
	"craftland/internal/release"
)

func formatBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func shortSHA(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

func runStatus(args []string) int {
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	studioFlag := fs.String("studio-dir", "", "Craftland Studio dir (default: env/default install)")
	cacheFlag := fs.String("cache-root", "", "wrapper cache root (default: $FCC_CACHE_DIR or user cache)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	studioDir := *studioFlag
	if studioDir == "" {
		studioDir = release.StudioDir()
	}
	cacheRoot := *cacheFlag
	if cacheRoot == "" {
		cacheRoot = release.DefaultCacheRoot()
	}
	rep, err := diag.CollectStatus(root, studioDir, cacheRoot)
	if err != nil {
		return fail("%v", err)
	}
	fmt.Printf("version:        %s\n", rep.Version)
	fmt.Printf("manifest:       %s\n", rep.ManifestPath)
	fmt.Printf("studio:         %s\n", rep.StudioDir)
	for _, a := range rep.Artifacts {
		actual := shortSHA(a.ActualSHA)
		if actual == "" {
			actual = "-"
		}
		fmt.Printf("%-26s %-9s live=%s pinned=%s %s\n", a.Name, a.State, actual, shortSHA(a.ExpectedSHA), a.Path)
	}
	fmt.Printf("%-26s %s\n", "fccompile real sibling", rep.RealExeState+" "+rep.RealExePath)
	fmt.Printf("%-26s %s\n", "app.asar classification", rep.AppAsarLive)
	fmt.Printf("%-26s %s\n", "_patchmods", rep.Patchmods)
	if rep.CacheExists {
		fmt.Printf("cache:          %s (%s)\n", rep.CacheRoot, formatBytes(rep.CacheBytes))
		for _, e := range rep.CacheTop {
			fmt.Printf("  %-30s %s\n", e.Name, formatBytes(e.Bytes))
		}
	} else {
		fmt.Printf("cache:          %s (absent)\n", rep.CacheRoot)
	}
	return 0
}

func runExplain(args []string) int {
	fs := flag.NewFlagSet("explain", flag.ContinueOnError)
	n := fs.Int("n", 10, "number of most recent records to show")
	key12 := fs.String("key12", "", "only records whose key12 has this prefix")
	cacheFlag := fs.String("cache-root", "", "wrapper cache root (default: $FCC_CACHE_DIR or user cache)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cacheRoot := *cacheFlag
	if cacheRoot == "" {
		cacheRoot = release.DefaultCacheRoot()
	}
	path := filepath.Join(cacheRoot, "shadow-v2.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		return fail("read shadow log: %v", err)
	}
	records := diag.ParseShadowTail(data, *key12, *n)
	if len(records) == 0 {
		fmt.Printf("no shadow-v2 records matching (file: %s)\n", path)
		return 0
	}
	for _, rec := range records {
		fmt.Printf("%s mode=%s verdict=%s", rec.TS, rec.Mode, rec.Verdict)
		if rec.WouldVerdict != "" && rec.WouldVerdict != rec.Verdict {
			fmt.Printf(" would=%s", rec.WouldVerdict)
		}
		fmt.Printf(" key12=%s path=%s exit=%d compilerCalls=%d hash=%dms lock=%dms gate=%dms serve=%dms\n",
			rec.Key12, rec.Path, rec.Exit, rec.CompilerCalls, rec.HashMs, rec.LockMs, rec.GateMs, rec.ServeMs)
		if len(rec.Reasons) > 0 {
			fmt.Printf("  reasons: %s\n", joinNonEmpty(rec.Reasons))
		}
		for _, g := range rec.Gates {
			if !g.Pass {
				fmt.Printf("  gate FAIL %s: %s\n", g.Name, g.Reason)
			}
		}
	}
	return 0
}

func joinNonEmpty(items []string) string {
	var out []string
	for _, s := range items {
		if s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, ", ")
}

func runDoctor(args []string) int {
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	failed := false
	for _, c := range diag.CollectDoctor(root) {
		fmt.Printf("[%s] %-18s %s\n", c.Status, c.Name, c.Detail)
		if c.Status == "fail" {
			failed = true
		}
	}
	if failed {
		return 1
	}
	return 0
}

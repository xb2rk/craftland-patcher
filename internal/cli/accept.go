package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"craftland/internal/accept"
)

// resolveExtractedChunk finds the unique <prefix>.<hash>.js leaf under
// an extracted js/ directory, so callers do not pin a Studio-version
// chunk hash in code. The hash segment must not contain a dot, so
// prefix "common~" does not also match common~E/common~ED leaves.
func resolveExtractedChunk(jsDir, prefix string) (string, error) {
	matches, err := filepath.Glob(filepath.Join(jsDir, prefix+".*.js"))
	if err != nil {
		return "", err
	}
	var exact []string
	for _, m := range matches {
		base := filepath.Base(m)
		rest := base[len(prefix)+1 : len(base)-len(".js")]
		if rest != "" && !strings.Contains(rest, ".") {
			exact = append(exact, m)
		}
	}
	sort.Strings(exact)
	if len(exact) != 1 {
		return "", fmt.Errorf("expected exactly 1 extracted chunk %q under %s, got %d %v", prefix+".*.js", jsDir, len(exact), exact)
	}
	return exact[0], nil
}

func acceptCowTest(args []string) int {
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	fs := flag.NewFlagSet("accept cow-test", flag.ContinueOnError)
	chunk := fs.String("chunk", "", "patched common~ chunk (from an extracted candidate build; default: unique common~.*.js under out/asar/extracted/js)")
	outPath := fs.String("out", filepath.Join(root, "out", "asar", "cow-test.mjs"), "generated test output path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	chunkPath := *chunk
	if chunkPath == "" {
		resolved, err := resolveExtractedChunk(filepath.Join(root, "out", "asar", "extracted", "js"), "common~")
		if err != nil {
			return fail("%v", err)
		}
		chunkPath = resolved
	}
	if err := accept.GenerateCowTest(chunkPath, *outPath, os.Stdout); err != nil {
		return fail("%v", err)
	}
	return 0
}

func acceptLogs(args []string) int {
	fs := flag.NewFlagSet("accept logs", flag.ContinueOnError)
	logPath := fs.String("log", "", "FE log file to analyse (default: latest *.log in %APPDATA%\\FE\\logs)")
	project := fs.String("project", "", "project root for the suffix check")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	return accept.RunLogs(accept.LogsOptions{
		LogPath: *logPath,
		Project: *project,
		Out:     os.Stdout,
		ErrOut:  os.Stderr,
	})
}

func acceptPackages(args []string) int {
	fs := flag.NewFlagSet("accept packages", flag.ContinueOnError)
	project := fs.String("project", "", "project root folder (the folder containing Cache\\)")
	snapshot := fs.String("snapshot", "", "write a JSON snapshot of the current tree to FILE")
	compare := fs.String("compare", "", "compare the current tree against a snapshot JSON")
	noHash := fs.Bool("no-hash", false, "skip SHA256 (mtime+size only)")
	allAtlas := fs.Bool("all-atlas-files", false, "inventory every file under Cache\\Atlas (default: only *.pck + *.pck.fp.json)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *project == "" {
		fmt.Fprintln(os.Stderr, "ERROR: --project is required")
		return 2
	}
	if (*snapshot == "") == (*compare == "") {
		fmt.Fprintln(os.Stderr, "ERROR: exactly one of --snapshot or --compare is required")
		return 2
	}
	return accept.RunPackages(accept.PackagesOptions{
		Project:       *project,
		SnapshotPath:  *snapshot,
		ComparePath:   *compare,
		NoHash:        *noHash,
		AllAtlasFiles: *allAtlas,
		Out:           os.Stdout,
		ErrOut:        os.Stderr,
	})
}

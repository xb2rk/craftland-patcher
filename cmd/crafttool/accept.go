package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"craftland/internal/accept"
)

func runAccept(args []string) int {
	if len(args) == 0 {
		return fail("usage: crafttool accept <logs|packages> [flags]")
	}
	switch args[0] {
	case "logs":
		return acceptLogs(args[1:])
	case "packages":
		return acceptPackages(args[1:])
	case "cow-test":
		return acceptCowTest(args[1:])
	default:
		return fail("unknown accept subcommand %q", args[0])
	}
}

func acceptCowTest(args []string) int {
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	fs := flag.NewFlagSet("accept cow-test", flag.ContinueOnError)
	chunk := fs.String("chunk", filepath.Join(root, "asar-patches", "out-spec2", "extracted", "js", "common~E.09b29c2c.js"), "patched common~E chunk (from an extracted candidate build)")
	outPath := fs.String("out", filepath.Join(root, "asar-patches", "out-spec2", "cow-test.mjs"), "generated test output path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if err := accept.GenerateCowTest(*chunk, *outPath, os.Stdout); err != nil {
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

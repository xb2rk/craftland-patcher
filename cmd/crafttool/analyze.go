package main

import (
	"flag"
	"os"

	"craftland/internal/analyze"
	"craftland/internal/ops"
)

func runAnalyze(args []string) int {
	if len(args) == 0 {
		return fail("usage: crafttool analyze <parity|build-log|gif-hud> [flags]")
	}
	switch args[0] {
	case "parity":
		fs := flag.NewFlagSet("analyze parity", flag.ContinueOnError)
		since := fs.String("since", "00:00:00", "HH:MM:SS lower bound (same day)")
		cacheRoot := fs.String("cache-root", "", "wrapper cache root (default: user cache)")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		root := *cacheRoot
		if root == "" {
			root = ops.DefaultCacheRoot()
		}
		return analyze.ParityReport(root, *since, os.Stdout)
	case "build-log":
		fs := flag.NewFlagSet("analyze build-log", flag.ContinueOnError)
		jsonOut := fs.String("json", "", "also write machine-readable JSON to this path")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		return analyze.AnalyzeBuildLogs(fs.Args(), *jsonOut, os.Stdout, os.Stderr)
	case "gif-hud":
		fs := flag.NewFlagSet("analyze gif-hud", flag.ContinueOnError)
		since := fs.String("since", "18:40:00", "HH:MM:SS on 2026-12-11")
		project := fs.String("project", "PVZ", "PVZ|DigAPet")
		projectDir := fs.String("project-dir", "", "explicit project dir override")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		return analyze.VerifyGIFHUD(analyze.GifHUDOptions{
			Since:      *since,
			Project:    *project,
			ProjectDir: *projectDir,
			Out:        os.Stdout,
		})
	default:
		return fail("unknown analyze subcommand %q", args[0])
	}
}

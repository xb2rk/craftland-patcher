package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"craftland/internal/loader"
)

func runLoader(args []string) int {
	if len(args) == 0 {
		return fail("usage: crafttool loader <gen-spec> [--check]")
	}
	switch args[0] {
	case "gen-spec":
		return loaderGenSpec(args[1:])
	default:
		return fail("unknown loader subcommand %q", args[0])
	}
}

func loaderGenSpec(args []string) int {
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	fs := flag.NewFlagSet("loader gen-spec", flag.ContinueOnError)
	loaderDir := fs.String("loader-dir", filepath.Join(root, "asar-loader"), "loader source dir")
	outPath := fs.String("out", "", "output spec path (default: <loader-dir>/specs/loader.spec.json)")
	check := fs.Bool("check", false, "exit 1 if the committed spec is stale")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *outPath == "" {
		*outPath = filepath.Join(*loaderDir, "specs", "loader.spec.json")
	}
	rendered, err := loader.GenerateSpec(*loaderDir, loader.DefaultAnchors, func(s string) { fmt.Println(s) })
	if err != nil {
		return fail("%v", err)
	}
	if *check {
		current, _ := os.ReadFile(*outPath)
		if string(current) != string(rendered) {
			return fail("stale: %s does not match snippets (regenerate with crafttool loader gen-spec)", *outPath)
		}
		fmt.Printf("ok: %s is up to date\n", filepath.Base(*outPath))
		return 0
	}
	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		return fail("%v", err)
	}
	if err := os.WriteFile(*outPath, rendered, 0o644); err != nil {
		return fail("%v", err)
	}
	info, _ := os.Stat(*outPath)
	fmt.Printf("wrote %s (%d bytes)\n", *outPath, info.Size())
	return 0
}

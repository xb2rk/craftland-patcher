package cli

import (
	"flag"
	"fmt"
	"os"

	"craftland/internal/fixture"
	"craftland/internal/spawn"
)

func runFixture(args []string) int {
	fs := flag.NewFlagSet("fixture", flag.ContinueOnError)
	template := fs.String("template", "", "source project directory (read-only)")
	target := fs.String("target", "", "target fixture directory to create/populate")
	execute := fs.Bool("execute", false, "actually copy files (default: dry-run plan only)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *template == "" || *target == "" {
		fmt.Fprintln(os.Stderr, "usage: crafttool fixture --template DIR --target DIR [--execute]")
		return 2
	}
	return fixture.Run(fixture.Options{
		Template: *template,
		Target:   *target,
		Execute:  *execute,
		Out:      os.Stdout,
		ErrOut:   os.Stderr,
	})
}

func runSpawn(args []string) int {
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	fs := flag.NewFlagSet("spawn", flag.ContinueOnError)
	project := fs.String("project", "", "source project dir (read-only)")
	mode := fs.String("mode", "serve", "wrapper mode baked into the staged binary: serve|shadow|off")
	compiler := fs.String("compiler", "real", "sibling compiler: real|fake")
	options := parallelFlags(fs)
	reuse := fs.Bool("reuse-stage", false, "keep existing staged project/cache (A/B second leg)")
	stageDir := fs.String("stage-dir", "", "staging root (default: %TEMP%/opencode/headless-spawn)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *project == "" {
		fmt.Fprintln(os.Stderr, "usage: crafttool spawn --project DIR [--mode serve|shadow|off] [--compiler real|fake] [--parallel] [--workers 1..4] [--reuse-stage]")
		return 2
	}
	settings, err := options()
	if err != nil {
		return fail("%v", err)
	}
	return spawn.Run(spawn.Options{
		Root:       root,
		Project:    *project,
		Mode:       *mode,
		Compiler:   *compiler,
		Settings:   settings,
		ReuseStage: *reuse,
		StageDir:   *stageDir,
		Out:        os.Stdout,
		ErrOut:     os.Stderr,
	})
}

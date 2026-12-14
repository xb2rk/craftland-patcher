package main

import (
	"flag"
	"os"

	"craftland/internal/publish"
	"craftland/internal/release"
)

func runPublish(args []string) int {
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	fs := flag.NewFlagSet("publish", flag.ContinueOnError)
	what := fs.String("what", "all", "wrapper|asar|loader|all")
	execute := fs.Bool("execute", false, "actually copy (default: dry-run)")
	localManifest := fs.Bool("local-manifest", false, "read manifest from asar-patches/out-spec2 (crafttool build --local-manifest)")
	studioFlag := fs.String("studio-dir", "", "Craftland Studio dir (default: env/default install)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	studioDir := *studioFlag
	if studioDir == "" {
		studioDir = release.StudioDir()
	}
	err = publish.Publish(publish.Options{
		Root:          root,
		StudioDir:     studioDir,
		What:          *what,
		Execute:       *execute,
		LocalManifest: *localManifest,
		Out:           os.Stdout,
	})
	if err != nil {
		return fail("%v", err)
	}
	return 0
}

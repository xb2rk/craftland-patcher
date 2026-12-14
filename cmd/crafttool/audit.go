package main

import (
	"flag"
	"os"

	"craftland/internal/audit"
)

func runAudit(args []string) int {
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	zipPath := fs.String("zip", "", "export ZIP to verify against the project catalog")
	baseline := fs.String("baseline", "", "previous known-good release PRL CSV")
	fs.Usage = func() {
		os.Stderr.WriteString("usage: crafttool audit <project> [--zip ZIP] [--baseline CSV]\n")
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return 2
	}
	if err := audit.Audit(fs.Arg(0), *zipPath, *baseline, os.Stdout); err != nil {
		return fail("%v", err)
	}
	return 0
}

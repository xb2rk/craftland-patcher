package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"craftland/internal/specs"
)

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func defaultSpecsDir(root string) string {
	return filepath.Join(root, "asar-patches", "specs")
}

func asarValidate(args []string) int {
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	fs := flag.NewFlagSet("asar validate", flag.ContinueOnError)
	specsDir := fs.String("specs-dir", defaultSpecsDir(root), "directory holding *.spec.json files")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	errs := specs.ValidateDir(*specsDir)
	if len(errs) > 0 {
		fmt.Fprintln(os.Stderr, "SPEC VALIDATION FAILED:")
		for _, e := range errs {
			fmt.Fprintln(os.Stderr, "ERROR:", e)
		}
		return 1
	}
	entries, _ := os.ReadDir(*specsDir)
	n := 0
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") && !specs.IsAuxSpecFile(e.Name()) {
			n++
		}
	}
	fmt.Printf("OK: %d spec(s) valid in %s\n", n, *specsDir)
	return 0
}

func asarList(args []string) int {
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	fs := flag.NewFlagSet("asar list", flag.ContinueOnError)
	specsDir := fs.String("specs-dir", defaultSpecsDir(root), "directory holding *.spec.json files")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	all, err := specs.LoadSpecs(*specsDir)
	if err != nil {
		return fail("%v", err)
	}
	for _, s := range all {
		var paths []string
		nRepl := 0
		for _, f := range s.Files {
			paths = append(paths, f.Path)
			nRepl += len(f.Replacements)
		}
		mark := ""
		if specs.DenyList[s.ID] {
			mark = " DENY-LISTED"
		}
		fmt.Printf("%s\trisk=%s\treplacements=%d\t%s\t%s\t%s\n", s.ID, s.Risk, nRepl, strings.Join(paths, ", "), mark, s.Title)
	}
	return 0
}

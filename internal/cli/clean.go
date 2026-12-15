package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func runClean(args []string) int {
	fs := flag.NewFlagSet("clean", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "list generated directories without removing them")
	all := fs.Bool("all", false, "also remove local binaries, candidates and local manifests")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return 2
	}
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	if err = cleanOutputs(root, *all, *dry); err != nil {
		return fail("%v", err)
	}
	return 0
}

// Clean only named build directories. Neither runtime caches, release pins,
// settings nor the old locked ASARs are owned by this command.
func cleanOutputs(root string, all, dry bool) error {
	out := filepath.Join(root, "out")
	if info, err := os.Lstat(out); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	} else if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing redirected output %s", out)
	}
	names := []string{"verify", "staging"}
	if all {
		names = append(names, "bin", "asar", "loader", "manifests")
	}
	var paths []string
	for _, name := range names {
		path := filepath.Join(out, name)
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return err
		}
		err := filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.Type()&os.ModeSymlink != 0 || strings.EqualFold(d.Name(), ".git") || (p == path && !d.IsDir()) {
				return fmt.Errorf("unexpected path in build output: %s", p)
			}
			return nil
		})
		if err != nil {
			return err
		}
		paths = append(paths, path)
	}
	var failures []error
	for _, p := range paths {
		fmt.Println("clean", p, "dry-run", dry)
		if !dry {
			if err := os.RemoveAll(p); err != nil {
				failures = append(failures, fmt.Errorf("clean %s (close programs holding generated files and retry): %w", p, err))
			}
		}
	}
	return errors.Join(failures...)
}

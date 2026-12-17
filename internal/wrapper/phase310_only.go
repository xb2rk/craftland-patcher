package wrapper

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"craftland/internal/phase310trial"
)

func phase310OnlyRequested(inv Invocation) bool {
	return phase310trial.Requested(inv.Cwd) && !slices.Contains(inv.Args, "-c")
}

func runPhase310Only(inv Invocation) int {
	lock, _, ok := acquireCacheLock(filepath.Join(inv.CacheRoot, lockDirName, lockNameForCwd(inv.Cwd)))
	if !ok {
		fmt.Fprintln(os.Stderr, "Phase 3.10-only: could not acquire compiler lock")
		return 1
	}
	defer lock.Release()
	exe := filepath.Join(inv.ExeDir, "fcphase310-preview.exe")
	args := append([]string{"studio-preview-only", inv.RealExe}, inv.Args...)
	cmd := exec.Command(exe, args...)
	cmd.Dir = inv.Cwd
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode()
		}
		fmt.Fprintln(os.Stderr, "Phase 3.10-only:", err)
		return 1
	}
	return 0
}

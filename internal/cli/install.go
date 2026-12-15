package cli

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"craftland/internal/install"
	"craftland/internal/publish"
	"craftland/internal/release"
)

func runInstall(args []string) int {
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	options := parallelFlags(fs)
	cpu := fs.String("cpu-policy", "", "preview full compiles only: system, auto or performance")
	execute := fs.Bool("execute", false, "actually install (default: build + checks only)")
	studioFlag := fs.String("studio-dir", "", "Craftland Studio dir (default: env/default install)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	settings, err := options()
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "cpu-policy" {
			settings.CPUPolicy = cpu
		}
	})
	if err != nil {
		return fail("%v", err)
	}
	if err = updateConfig(settings, false); err != nil {
		return fail("%v", err)
	}
	studioDir := *studioFlag
	if studioDir == "" {
		studioDir = release.StudioDir()
	}
	selfExec := func(subArgs ...string) error {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		cmd := exec.Command(exe, subArgs...)
		cmd.Dir = root
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Stdin = os.Stdin
		return cmd.Run()
	}
	hooks := install.Hooks{
		Build: func() error {
			return selfExec("build", "--mode", "serve", "--local-manifest")
		},
		Publish: func(execute bool) error {
			return publish.Publish(publish.Options{
				Root:          root,
				StudioDir:     studioDir,
				What:          "all",
				Execute:       execute,
				LocalManifest: true,
				Out:           os.Stdout,
			})
		},
		Profile: func(appLower string) error {
			script := filepath.Join(root, "asar", "tools", fmt.Sprintf("profile_%s_wasm.js", appLower))
			cmd := exec.Command("node", script)
			cmd.Dir = root
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			return cmd.Run()
		},
	}
	if err := install.Install(install.Options{
		Root:      root,
		StudioDir: studioDir,
		Execute:   *execute,
		Hooks:     hooks,
		Out:       os.Stdout,
	}); err != nil {
		return fail("%v", err)
	}
	if *execute {
		if err := updateConfig(settings, true); err != nil {
			return fail("installed but config failed: %v", err)
		}
	}
	return 0
}

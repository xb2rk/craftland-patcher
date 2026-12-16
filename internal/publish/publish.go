// Package publish implements the live-install publisher, ported
// from scripts/publish_live.py. Dry-run is the default: without
// Execute it prints the plan and writes nothing. With Execute it
// SHA-checks every artifact against the pinned release manifest
// before copying, parks previous live files, and refuses to run
// while the editor or compiler is active.
package publish

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"craftland/internal/loader"
	"craftland/internal/pathutil"
	"craftland/internal/release"
)

// realCompilerSHA256 is the legacy fallback pin for the genuine
// compiler SHA-256, used only when the release manifest predates
// stock.fccompile_real. Publish prefers the manifest pin so a Studio
// update bumps exactly one place (releases/<version>.json). It is a
// var so tests can substitute a fixture hash. OB56 ships the genuine
// compiler as fccompile.exe; the older fccompile_external* names are
// still recognised when present (see wrapperTarget/resolveRealName).
var realCompilerSHA256 = "3349e38d80fb38ed15418eaa0f4301e2ccd7f912197b767beca06762e1d1108c"

// Options configures one Publish run.
type Options struct {
	Root          string
	StudioDir     string
	What          string // wrapper | asar | loader | all
	Execute       bool
	LocalManifest bool
	// Running reports whether a Windows image name is currently
	// running; injectable for tests. Nil uses the tasklist default.
	Running func(image string) bool
	Out     io.Writer
}

// compilerExeNames lists the live compiler filenames across Studio
// generations, newest first. OB56 ships only fccompile.exe; older
// installs used fccompile_external.exe with a parked
// fccompile_external.real.exe sibling.
var compilerExeNames = []string{"fccompile.exe", "fccompile_external.exe"}

// resolveWrapperTarget picks the live wrapper target and its genuine
// sibling in releaseDir. OB56 layout (fccompile.exe present) parks
// the genuine copy as fccompile_external.real.exe beside it, which
// the wrapper resolver already prefers; legacy layout keeps the
// historical pair. When neither live name exists it defaults to the
// legacy target so the not-found error stays stable for tests.
func resolveWrapperTarget(releaseDir string) (target, realSibling string) {
	for _, name := range compilerExeNames {
		p := filepath.Join(releaseDir, name)
		if _, err := os.Stat(p); err == nil {
			return p, filepath.Join(releaseDir, "fccompile_external.real.exe")
		}
	}
	return filepath.Join(releaseDir, "fccompile_external.exe"), filepath.Join(releaseDir, "fccompile_external.real.exe")
}

// graduatedParkName names the parked copy of the previous live exe.
func graduatedParkName(target string, old8 string) string {
	base := filepath.Base(target)
	if base == "fccompile.exe" {
		return "fccompile_" + old8 + ".exe"
	}
	return "fccompile_external_" + old8 + ".exe"
}

// DefaultRunning reports whether a Windows image is currently running.
func DefaultRunning(image string) bool { return defaultRunning(image) }

func defaultRunning(image string) bool { return release.ImageRunning(image) }

// Publish runs the publish flow and returns the first fatal error.
func Publish(opts Options) error {
	out := opts.Out
	if out == nil {
		out = io.Discard
	}
	running := opts.Running
	if running == nil {
		running = defaultRunning
	}
	switch opts.What {
	case "wrapper", "asar", "loader", "all":
	default:
		return fmt.Errorf("--what must be wrapper|asar|loader|all, got %q", opts.What)
	}
	root := opts.Root
	versionBytes, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		return err
	}
	version := strings.TrimSpace(string(versionBytes))
	manPath := filepath.Join(root, "releases", "v"+version+".json")
	if opts.LocalManifest {
		manPath = filepath.Join(root, "out", "manifests", "v"+version+".json")
	}
	if _, err := os.Stat(manPath); err != nil {
		return fmt.Errorf("release manifest not found: %s (run crafttool build first)", manPath)
	}
	man, err := release.LoadManifest(manPath)
	if err != nil {
		return err
	}
	// Genuine-compiler pin: manifest first (bumps with the release),
	// legacy literal only for manifests without stock.fccompile_real.
	realSHA := man.Stock.FCCompileReal.SHA256
	if realSHA == "" {
		realSHA = realCompilerSHA256
	}
	studio := opts.StudioDir
	releaseDir := filepath.Join(studio, "resources", "LocalData", "Utilities", "UGCLanguage", "release")
	fmt.Fprintf(out, "publish v%s what=%s execute=%v studio=%s\n", version, opts.What, opts.Execute, studio)

	checked := func(key, src string) (string, error) {
		art, ok := man.Artifacts[key]
		if !ok || art.SHA256 == "" {
			return "", fmt.Errorf("manifest has no artifact %q; rebuild first", key)
		}
		if _, err := os.Stat(src); err != nil {
			return "", fmt.Errorf("artifact missing: %s (rebuild first)", src)
		}
		got, err := release.SHA256File(src)
		if err != nil {
			return "", err
		}
		if !strings.EqualFold(got, art.SHA256) {
			return "", fmt.Errorf("%s: built %s != manifest %s (rebuild first)", key, got, art.SHA256)
		}
		return art.SHA256, nil
	}

	candidateSrc := filepath.Join(root, "out", "asar", "app.candidate.asar")
	if opts.What == "all" || opts.What == "asar" || opts.What == "loader" {
		if _, err := checked("app_asar_candidate", candidateSrc); err != nil {
			return err
		}
		if opts.Execute && running("Craftland Studio.exe") {
			return fmt.Errorf("Close Craftland Studio before installing.")
		}
	}

	if opts.What == "all" || opts.What == "wrapper" {
		target, realSibling := resolveWrapperTarget(releaseDir)
		src := filepath.Join(root, "out", "bin", "fccompile_wrapper.exe")
		want, err := checked("fccompile_wrapper", src)
		if err != nil {
			return err
		}
		mode := "off(unknown)"
		if art, ok := man.Artifacts["fccompile_wrapper"]; ok && art.Mode != "" {
			mode = art.Mode
		}
		if opts.Execute && (running("fccompile_external.exe") || running("fccompile.exe")) {
			return fmt.Errorf("fccompile is running now; aborting wrapper publish")
		}
		if _, err := os.Stat(target); err != nil {
			return fmt.Errorf("live compiler not found at %s; refusing to guess the layout", target)
		}
		oldSHA, err := release.SHA256File(target)
		if err != nil {
			return err
		}
		old := oldSHA[:8]
		if _, err := os.Stat(realSibling); err == nil {
			sibSHA, err := release.SHA256File(realSibling)
			if err != nil {
				return err
			}
			if !strings.EqualFold(sibSHA, realSHA) {
				return fmt.Errorf("Unexpected genuine compiler hash")
			}
		} else {
			// Fresh stock install: the live exe IS the real compiler.
			// Park a copy as the .real.exe sibling first (never move —
			// the live path keeps a working compiler until the swap).
			if !strings.EqualFold(oldSHA, realSHA) {
				return fmt.Errorf("no genuine-compiler sibling and the live exe (%s) is not "+
					"the pinned genuine compiler; refusing to guess which file is real", filepath.Base(target))
			}
			fmt.Fprintln(out, " wrapper: fresh stock install -- parking genuine compiler as "+filepath.Base(realSibling))
			if opts.Execute {
				if err := pathutil.CopyPreserve(target, realSibling); err != nil {
					return err
				}
				sibSHA, err := release.SHA256File(realSibling)
				if err != nil {
					return err
				}
				if !strings.EqualFold(sibSHA, realSHA) {
					return fmt.Errorf("parked genuine compiler hash mismatch: %s", sibSHA)
				}
				fmt.Fprintln(out, " genuine compiler parked:", sibSHA)
			}
		}
		parkName := graduatedParkName(target, old)
		fmt.Fprintf(out, " wrapper (mode=%s): %s -> %s (live parked as %s)\n", mode, old, want[:12], parkName)
		if opts.Execute {
			if err := pathutil.CopyPreserve(target, filepath.Join(releaseDir, parkName)); err != nil {
				return err
			}
			if err := swapWrapperExe(src, target, want); err != nil {
				return err
			}
			nowSHA, err := release.SHA256File(target)
			if err != nil {
				return err
			}
			fmt.Fprintln(out, " wrapper installed:", nowSHA)
		}
	}

	if opts.What == "all" || opts.What == "asar" || opts.What == "loader" {
		label := "asar (loader+specs)"
		if opts.What == "asar" {
			label = "asar (combined)"
		}
		want, err := checked("app_asar_candidate", candidateSrc)
		if err != nil {
			return err
		}
		target := filepath.Join(studio, "resources", "app.asar")
		if opts.Execute && running("Craftland Studio.exe") {
			return fmt.Errorf("Studio is running; close it completely before publishing app.asar")
		}
		old := "none"
		if _, err := os.Stat(target); err == nil {
			oldSHA, err := release.SHA256File(target)
			if err != nil {
				return err
			}
			old = oldSHA[:8]
		}
		fmt.Fprintf(out, " %s: %s -> %s (live backed up as app.asar.pre-%s)\n", label, old, want[:12], old)
		if opts.Execute {
			if _, err := os.Stat(target); err == nil {
				if err := pathutil.CopyPreserve(target, filepath.Join(studio, "resources", "app.asar.pre-"+old)); err != nil {
					return err
				}
			}
			if err := pathutil.CopyPreserve(candidateSrc, target); err != nil {
				return err
			}
			nowSHA, err := release.SHA256File(target)
			if err != nil {
				return err
			}
			if !strings.EqualFold(nowSHA, want) {
				return fmt.Errorf("installed %s hash mismatch: %s != %s", label, nowSHA, want)
			}
			fmt.Fprintf(out, " %s installed: %s\n", label, nowSHA)
		}
		if opts.What == "loader" || opts.What == "all" {
			dest := filepath.Join(studio, "resources", "LocalData", "Utilities", "_patchmods")
			applyMark := "(dry-run)"
			if opts.Execute {
				applyMark = "--apply"
			}
			fmt.Fprintf(out, " _patchmods -> %s (crafttool loader sync --allow-live %s)\n", dest, applyMark)
			err := loader.SyncPatchmods(loader.SyncOptions{
				SourceRoot:  filepath.Join(root, "asar", "runtime"),
				DestRoot:    dest,
				LiveInstall: studio,
				AllowLive:   true,
				Apply:       opts.Execute,
				Out:         out,
			})
			if err != nil {
				return fmt.Errorf("sync_patchmods failed: %w", err)
			}
		}
	}

	if !opts.Execute {
		fmt.Fprintln(out, "dry-run only; add --execute to install")
	}
	return nil
}

// swapWrapperExe replaces target's contents with src, temporarily
// adding the write bit (the live compiler may be read-only) and
// restoring the original permissions afterwards.
func swapWrapperExe(src, target, wantSHA string) error {
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	origMode := info.Mode().Perm()
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.Chmod(target, origMode|0o200); err != nil {
		return err
	}
	writeErr := os.WriteFile(target, data, origMode)
	_ = os.Chmod(target, origMode)
	if writeErr != nil {
		return writeErr
	}
	got, err := release.SHA256File(target)
	if err != nil {
		return err
	}
	if !strings.EqualFold(got, wantSHA) {
		return fmt.Errorf("wrapper install hash mismatch: %s != %s", got, wantSHA)
	}
	return nil
}

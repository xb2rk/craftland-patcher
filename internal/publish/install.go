// Install pipeline (formerly internal/install, merged in refactor
// P4): build locally in serve mode, verify the built artifacts
// match the pinned release manifest, generate WASM profiler
// profiles when the Studio WASM modules are present, then publish
// via this package's Publish. The build/profile/publish steps are
// hooks so the orchestration can be tested with fake Studio
// fixtures.
package publish

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"craftland/internal/release"
)

// InstallHooks are the external steps of the install pipeline.
// Build and Publish are required; Profile generates one WASM
// profiler copy and is required whenever a WASM module is present
// (Install checks this before the profile loop).
type InstallHooks struct {
	Build   func() error
	Publish func(execute bool) error
	Profile func(appLower string) error
	Running func(image string) bool
}

// InstallOptions configures one Install run.
type InstallOptions struct {
	Root      string
	StudioDir string
	Execute   bool
	Hooks     InstallHooks
	Out       io.Writer
}

type profilePair struct {
	app, suffix     string
	profile, target string
}

// Install runs build -> pin check -> profiles -> publish -> copy profiles.
func Install(opts InstallOptions) error {
	out := opts.Out
	if out == nil {
		out = io.Discard
	}
	if opts.Hooks.Build == nil || opts.Hooks.Publish == nil {
		return fmt.Errorf("install hooks Build and Publish are required")
	}
	running := opts.Hooks.Running
	if running == nil {
		running = DefaultRunning
	}
	root := opts.Root
	versionBytes, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		return err
	}
	version := strings.TrimSpace(string(versionBytes))
	pinPath := filepath.Join(root, "releases", "v"+version+".json")
	pin, err := release.LoadManifest(pinPath)
	if err != nil {
		return fmt.Errorf("load pinned manifest: %w", err)
	}
	if opts.Execute && running("Craftland Studio.exe") {
		return fmt.Errorf("Close Craftland Studio before installing.")
	}
	if err := opts.Hooks.Build(); err != nil {
		return fmt.Errorf("build: %w", err)
	}
	outSpecDir := filepath.Join(root, "out", "asar")
	local, err := release.LoadManifest(filepath.Join(root, "out", "manifests", "v"+version+".json"))
	if err != nil {
		return fmt.Errorf("load local manifest: %w", err)
	}
	if !slices.Equal(pin.Features, local.Features) {
		return fmt.Errorf("release feature set differs from local build")
	}
	for _, key := range []string{"app_asar_candidate", "fccompile_wrapper"} {
		pinSHA := pin.Artifacts[key].SHA256
		localSHA := local.Artifacts[key].SHA256
		if pinSHA == "" || localSHA != pinSHA {
			return fmt.Errorf("%s differs from release. Check Go version, Studio stock and checkout.", key)
		}
	}

	if opts.Hooks.Profile == nil {
		return fmt.Errorf("install hook Profile is required")
	}
	var profiles []profilePair
	for _, pair := range [][2]string{{"Editor", "u5"}, {"Game", "u11"}} {
		app, suffix := pair[0], pair[1]
		wasm := filepath.Join(opts.StudioDir, "resources", "LocalData", app+"App", "Build", app+"App.wasm")
		if _, err := os.Stat(wasm); err != nil {
			continue
		}
		profile := filepath.Join(outSpecDir, fmt.Sprintf("%sApp.fc-%s.wasm", app, suffix))
		target := filepath.Join(filepath.Dir(wasm), filepath.Base(profile))
		if err := opts.Hooks.Profile(strings.ToLower(app)); err != nil {
			return fmt.Errorf("profile %s: %w", app, err)
		}
		profileSHA, err := release.SHA256File(profile)
		if err != nil {
			return fmt.Errorf("profile output: %w", err)
		}
		if _, err := os.Stat(target); err == nil {
			targetSHA, err := release.SHA256File(target)
			if err != nil {
				return err
			}
			if targetSHA != profileSHA {
				return fmt.Errorf("Existing profile differs: %s", target)
			}
		}
		profiles = append(profiles, profilePair{app: app, suffix: suffix, profile: profile, target: target})
	}

	if err := opts.Hooks.Publish(opts.Execute); err != nil {
		return fmt.Errorf("publish: %w", err)
	}

	if opts.Execute {
		for _, p := range profiles {
			if _, err := os.Stat(p.target); err != nil {
				data, err := os.ReadFile(p.profile)
				if err != nil {
					return err
				}
				if err := os.WriteFile(p.target, data, 0o644); err != nil {
					return err
				}
			}
			profileSHA, err := release.SHA256File(p.profile)
			if err != nil {
				return err
			}
			targetSHA, err := release.SHA256File(p.target)
			if err != nil {
				return err
			}
			if profileSHA != targetSHA {
				return fmt.Errorf("Profile verification failed: %s", p.target)
			}
			fmt.Fprintf(out, "profile installed: %s\n", p.target)
		}
	}
	return nil
}

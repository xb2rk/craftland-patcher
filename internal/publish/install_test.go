package publish

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func installSHAHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func installWriteBytes(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

type installFixture struct {
	t                          *testing.T
	root, studio               string
	wrapperSHA, candidateSHA   string
	buildCalled, publishCalled bool
	publishExecute             bool
	profileContent             []byte
}

func makeInstallFixture(t *testing.T) *installFixture {
	fx := &installFixture{
		t:              t,
		root:           t.TempDir(),
		studio:         t.TempDir(),
		wrapperSHA:     installSHAHex([]byte("wrapper")),
		candidateSHA:   installSHAHex([]byte("candidate")),
		profileContent: []byte("editor-profile-wasm"),
	}
	installWriteBytes(t, filepath.Join(fx.root, "VERSION"), []byte("9.9.9-test\n"))
	manifest := map[string]any{
		"version": "9.9.9-test",
		"artifacts": map[string]any{
			"fccompile_wrapper":  map[string]any{"sha256": fx.wrapperSHA},
			"app_asar_candidate": map[string]any{"sha256": fx.candidateSHA},
		},
	}
	data, _ := json.Marshal(manifest)
	installWriteBytes(t, filepath.Join(fx.root, "releases", "v9.9.9-test.json"), data)
	// Editor WASM present, Game WASM absent.
	installWriteBytes(t, filepath.Join(fx.studio, "resources", "LocalData", "EditorApp", "Build", "EditorApp.wasm"), []byte("editor-wasm"))
	return fx
}

func (fx *installFixture) hooks() InstallHooks {
	return InstallHooks{
		Build: func() error {
			fx.buildCalled = true
			manifest := map[string]any{
				"version": "9.9.9-test",
				"artifacts": map[string]any{
					"fccompile_wrapper":  map[string]any{"sha256": fx.wrapperSHA},
					"app_asar_candidate": map[string]any{"sha256": fx.candidateSHA},
				},
			}
			data, _ := json.Marshal(manifest)
			installWriteBytes(fx.t, filepath.Join(fx.root, "out", "manifests", "v9.9.9-test.json"), data)
			return nil
		},
		Publish: func(execute bool) error {
			fx.publishCalled = true
			fx.publishExecute = execute
			return nil
		},
		Profile: func(appLower string) error {
			name := map[string]string{"editor": "EditorApp.fc-u5.wasm", "game": "GameApp.fc-u11.wasm"}[appLower]
			installWriteBytes(fx.t, filepath.Join(fx.root, "out", "asar", name), fx.profileContent)
			return nil
		},
		Running: func(string) bool { return false },
	}
}

func (fx *installFixture) targetProfile() string {
	return filepath.Join(fx.studio, "resources", "LocalData", "EditorApp", "Build", "EditorApp.fc-u5.wasm")
}

func TestInstallExecuteCopiesProfile(t *testing.T) {
	fx := makeInstallFixture(t)
	err := Install(InstallOptions{Root: fx.root, StudioDir: fx.studio, Execute: true, Hooks: fx.hooks(), Out: &installDiscard{}})
	if err != nil {
		t.Fatal(err)
	}
	if !fx.buildCalled || !fx.publishCalled || !fx.publishExecute {
		t.Fatalf("hooks build=%v publish=%v exec=%v", fx.buildCalled, fx.publishCalled, fx.publishExecute)
	}
	got, _ := os.ReadFile(fx.targetProfile())
	if string(got) != string(fx.profileContent) {
		t.Fatalf("profile not copied: %q", got)
	}
}

type installDiscard struct{}

func (d *installDiscard) Write(p []byte) (int, error) { return len(p), nil }

func TestInstallDryRunDoesNotCopyProfile(t *testing.T) {
	fx := makeInstallFixture(t)
	err := Install(InstallOptions{Root: fx.root, StudioDir: fx.studio, Execute: false, Hooks: fx.hooks(), Out: &installDiscard{}})
	if err != nil {
		t.Fatal(err)
	}
	if !fx.publishCalled || fx.publishExecute {
		t.Fatalf("publish exec flag = %v called=%v", fx.publishExecute, fx.publishCalled)
	}
	if _, err := os.Stat(fx.targetProfile()); !os.IsNotExist(err) {
		t.Fatal("dry-run must not install the profile")
	}
}

func TestInstallRefusesExistingDifferentProfile(t *testing.T) {
	fx := makeInstallFixture(t)
	installWriteBytes(t, fx.targetProfile(), []byte("different-existing-profile"))
	err := Install(InstallOptions{Root: fx.root, StudioDir: fx.studio, Execute: true, Hooks: fx.hooks(), Out: &installDiscard{}})
	if err == nil || !strings.Contains(err.Error(), "Existing profile differs") {
		t.Fatalf("want existing-profile refusal, got %v", err)
	}
	if fx.publishCalled {
		t.Fatal("publish must not run after profile refusal")
	}
}

func TestInstallPinMismatchAndRunningEditor(t *testing.T) {
	fx := makeInstallFixture(t)
	fx.candidateSHA = installSHAHex([]byte("other-candidate"))
	err := Install(InstallOptions{Root: fx.root, StudioDir: fx.studio, Execute: false, Hooks: fx.hooks(), Out: &installDiscard{}})
	if err == nil || !strings.Contains(err.Error(), "differs from release") {
		t.Fatalf("want pin mismatch, got %v", err)
	}
	if fx.publishCalled {
		t.Fatal("publish must not run on pin mismatch")
	}

	fx2 := makeInstallFixture(t)
	hooks := fx2.hooks()
	hooks.Running = func(string) bool { return true }
	err = Install(InstallOptions{Root: fx2.root, StudioDir: fx2.studio, Execute: true, Hooks: hooks, Out: &installDiscard{}})
	if err == nil || !strings.Contains(err.Error(), "Close Craftland Studio") {
		t.Fatalf("want running-editor refusal, got %v", err)
	}
	if fx2.buildCalled {
		t.Fatal("build must not run when editor is running")
	}
}

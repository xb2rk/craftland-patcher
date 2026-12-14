package install

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func shaHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func writeBytes(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

type fixture struct {
	t                          *testing.T
	root, studio               string
	wrapperSHA, candidateSHA   string
	buildCalled, publishCalled bool
	publishExecute             bool
	profileContent             []byte
}

func makeFixture(t *testing.T) *fixture {
	fx := &fixture{
		t:              t,
		root:           t.TempDir(),
		studio:         t.TempDir(),
		wrapperSHA:     shaHex([]byte("wrapper")),
		candidateSHA:   shaHex([]byte("candidate")),
		profileContent: []byte("editor-profile-wasm"),
	}
	writeBytes(t, filepath.Join(fx.root, "VERSION"), []byte("9.9.9-test\n"))
	manifest := map[string]any{
		"version": "9.9.9-test",
		"artifacts": map[string]any{
			"fccompile_wrapper":  map[string]any{"sha256": fx.wrapperSHA},
			"app_asar_candidate": map[string]any{"sha256": fx.candidateSHA},
		},
	}
	data, _ := json.Marshal(manifest)
	writeBytes(t, filepath.Join(fx.root, "releases", "v9.9.9-test.json"), data)
	// Editor WASM present, Game WASM absent.
	writeBytes(t, filepath.Join(fx.studio, "resources", "LocalData", "EditorApp", "Build", "EditorApp.wasm"), []byte("editor-wasm"))
	return fx
}

func (fx *fixture) hooks() Hooks {
	return Hooks{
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
			writeBytes(fx.t, filepath.Join(fx.root, "asar-patches", "out-spec2", "v9.9.9-test.json"), data)
			return nil
		},
		Publish: func(execute bool) error {
			fx.publishCalled = true
			fx.publishExecute = execute
			return nil
		},
		Profile: func(appLower string) error {
			name := map[string]string{"editor": "EditorApp.fc-u5.wasm", "game": "GameApp.fc-u11.wasm"}[appLower]
			writeBytes(fx.t, filepath.Join(fx.root, "asar-patches", "out-spec2", name), fx.profileContent)
			return nil
		},
		Running: func(string) bool { return false },
	}
}

func (fx *fixture) targetProfile() string {
	return filepath.Join(fx.studio, "resources", "LocalData", "EditorApp", "Build", "EditorApp.fc-u5.wasm")
}

func TestInstallExecuteCopiesProfile(t *testing.T) {
	fx := makeFixture(t)
	err := Install(Options{Root: fx.root, StudioDir: fx.studio, Execute: true, Hooks: fx.hooks(), Out: &discard{}})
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

type discard struct{}

func (d *discard) Write(p []byte) (int, error) { return len(p), nil }

func TestInstallDryRunDoesNotCopyProfile(t *testing.T) {
	fx := makeFixture(t)
	err := Install(Options{Root: fx.root, StudioDir: fx.studio, Execute: false, Hooks: fx.hooks(), Out: &discard{}})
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
	fx := makeFixture(t)
	writeBytes(t, fx.targetProfile(), []byte("different-existing-profile"))
	err := Install(Options{Root: fx.root, StudioDir: fx.studio, Execute: true, Hooks: fx.hooks(), Out: &discard{}})
	if err == nil || !strings.Contains(err.Error(), "Existing profile differs") {
		t.Fatalf("want existing-profile refusal, got %v", err)
	}
	if fx.publishCalled {
		t.Fatal("publish must not run after profile refusal")
	}
}

func TestInstallPinMismatchAndRunningEditor(t *testing.T) {
	fx := makeFixture(t)
	fx.candidateSHA = shaHex([]byte("other-candidate"))
	err := Install(Options{Root: fx.root, StudioDir: fx.studio, Execute: false, Hooks: fx.hooks(), Out: &discard{}})
	if err == nil || !strings.Contains(err.Error(), "differs from release") {
		t.Fatalf("want pin mismatch, got %v", err)
	}
	if fx.publishCalled {
		t.Fatal("publish must not run on pin mismatch")
	}

	fx2 := makeFixture(t)
	hooks := fx2.hooks()
	hooks.Running = func(string) bool { return true }
	err = Install(Options{Root: fx2.root, StudioDir: fx2.studio, Execute: true, Hooks: hooks, Out: &discard{}})
	if err == nil || !strings.Contains(err.Error(), "Close Craftland Studio") {
		t.Fatalf("want running-editor refusal, got %v", err)
	}
	if fx2.buildCalled {
		t.Fatal("build must not run when editor is running")
	}
}

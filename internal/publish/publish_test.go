package publish

import (
	"bytes"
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
	root, studio string
	wrapperNew   []byte
	candidate    []byte
	real         []byte
	oldAsar      []byte
}

func makeFixture(t *testing.T) fixture {
	t.Helper()
	realCompilerSHA256Bak := realCompilerSHA256
	t.Cleanup(func() { realCompilerSHA256 = realCompilerSHA256Bak })

	fx := fixture{
		root:       t.TempDir(),
		studio:     t.TempDir(),
		wrapperNew: []byte("wrapper-new-bytes"),
		candidate:  []byte("combined-candidate-bytes"),
		real:       []byte("genuine-compiler-bytes"),
		oldAsar:    []byte("old-live-asar"),
	}
	realCompilerSHA256 = shaHex(fx.real)

	writeBytes(t, filepath.Join(fx.root, "VERSION"), []byte("9.9.9-test\n"))
	manifest := map[string]any{
		"version": "9.9.9-test",
		"artifacts": map[string]any{
			"fccompile_wrapper":  map[string]any{"file": "wrapper/fccompile_wrapper.exe", "sha256": shaHex(fx.wrapperNew), "mode": "serve"},
			"app_asar_candidate": map[string]any{"file": "asar-patches/out-spec2/app.candidate.asar", "sha256": shaHex(fx.candidate)},
			"app_asar_loader":    map[string]any{"file": "asar-loader/out/app.loader-dedupe.asar", "sha256": shaHex([]byte("loader"))},
		},
	}
	manData, _ := json.Marshal(manifest)
	writeBytes(t, filepath.Join(fx.root, "releases", "v9.9.9-test.json"), manData)
	writeBytes(t, filepath.Join(fx.root, "wrapper", "fccompile_wrapper.exe"), fx.wrapperNew)
	writeBytes(t, filepath.Join(fx.root, "asar-patches", "out-spec2", "app.candidate.asar"), fx.candidate)
	loaderRoot := filepath.Join(fx.root, "asar-loader")
	writeBytes(t, filepath.Join(loaderRoot, "manifest.json"), []byte(`{"version":1,"stockPackage":"x","modules":[{"id":"warn-off","file":"modules/warn-off.js"}]}`))
	writeBytes(t, filepath.Join(loaderRoot, "modules", "warn-off.js"), []byte("warn-off-module"))
	return fx
}

func (fx fixture) releaseDir() string {
	return filepath.Join(fx.studio, "resources", "LocalData", "Utilities", "UGCLanguage", "release")
}

func (fx fixture) notRunning(string) bool { return false }

func TestPublishDryRunWritesNothing(t *testing.T) {
	fx := makeFixture(t)
	liveExe := filepath.Join(fx.releaseDir(), "fccompile_external.exe")
	writeBytes(t, liveExe, fx.real)
	writeBytes(t, filepath.Join(fx.studio, "resources", "app.asar"), fx.oldAsar)

	var out bytes.Buffer
	err := Publish(Options{Root: fx.root, StudioDir: fx.studio, What: "all", Execute: false, Running: fx.notRunning, Out: &out})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(liveExe)
	if string(got) != string(fx.real) {
		t.Fatal("dry-run modified the live wrapper")
	}
	got, _ = os.ReadFile(filepath.Join(fx.studio, "resources", "app.asar"))
	if string(got) != string(fx.oldAsar) {
		t.Fatal("dry-run modified live app.asar")
	}
	if _, err := os.Stat(filepath.Join(fx.releaseDir(), "fccompile_external.real.exe")); !os.IsNotExist(err) {
		t.Fatal("dry-run must not park a real sibling")
	}
	if !strings.Contains(out.String(), "dry-run only") {
		t.Fatalf("missing dry-run line:\n%s", out.String())
	}
}

func TestPublishExecuteWrapperFreshStock(t *testing.T) {
	fx := makeFixture(t)
	liveExe := filepath.Join(fx.releaseDir(), "fccompile_external.exe")
	writeBytes(t, liveExe, fx.real)

	var out bytes.Buffer
	err := Publish(Options{Root: fx.root, StudioDir: fx.studio, What: "wrapper", Execute: true, Running: fx.notRunning, Out: &out})
	if err != nil {
		t.Fatal(err)
	}
	realGot, _ := os.ReadFile(filepath.Join(fx.releaseDir(), "fccompile_external.real.exe"))
	if string(realGot) != string(fx.real) {
		t.Fatal("genuine compiler was not parked as .real.exe sibling")
	}
	old8 := shaHex(fx.real)[:8]
	parked, _ := os.ReadFile(filepath.Join(fx.releaseDir(), "fccompile_external_"+old8+".exe"))
	if string(parked) != string(fx.real) {
		t.Fatal("previous live wrapper was not parked")
	}
	now, _ := os.ReadFile(liveExe)
	if string(now) != string(fx.wrapperNew) {
		t.Fatalf("wrapper not installed: %q", now)
	}
}

func TestPublishExecuteAllWithSibling(t *testing.T) {
	fx := makeFixture(t)
	liveExe := filepath.Join(fx.releaseDir(), "fccompile_external.exe")
	writeBytes(t, liveExe, []byte("previous-wrapper"))
	writeBytes(t, filepath.Join(fx.releaseDir(), "fccompile_external.real.exe"), fx.real)
	writeBytes(t, filepath.Join(fx.studio, "resources", "app.asar"), fx.oldAsar)

	var out bytes.Buffer
	err := Publish(Options{Root: fx.root, StudioDir: fx.studio, What: "all", Execute: true, Running: fx.notRunning, Out: &out})
	if err != nil {
		t.Fatalf("execute all: %v\n%s", err, out.String())
	}
	got, _ := os.ReadFile(filepath.Join(fx.studio, "resources", "app.asar"))
	if string(got) != string(fx.candidate) {
		t.Fatal("combined candidate not installed")
	}
	old8 := shaHex(fx.oldAsar)[:8]
	backup, _ := os.ReadFile(filepath.Join(fx.studio, "resources", "app.asar.pre-"+old8))
	if string(backup) != string(fx.oldAsar) {
		t.Fatal("live app.asar was not backed up")
	}
	mod, _ := os.ReadFile(filepath.Join(fx.studio, "resources", "LocalData", "Utilities", "_patchmods", "modules", "warn-off.js"))
	if string(mod) != "warn-off-module" {
		t.Fatalf("_patchmods not synced: %q", mod)
	}
	now, _ := os.ReadFile(liveExe)
	if string(now) != string(fx.wrapperNew) {
		t.Fatal("wrapper not installed")
	}
}

func TestPublishRefusals(t *testing.T) {
	fx := makeFixture(t)
	liveExe := filepath.Join(fx.releaseDir(), "fccompile_external.exe")
	writeBytes(t, liveExe, fx.real)
	writeBytes(t, filepath.Join(fx.studio, "resources", "app.asar"), fx.oldAsar)

	// Editor running refuses asar-inclusive publishes.
	runningStudio := func(image string) bool { return image == "Craftland Studio.exe" }
	err := Publish(Options{Root: fx.root, StudioDir: fx.studio, What: "all", Execute: true, Running: runningStudio, Out: &bytes.Buffer{}})
	if err == nil || !strings.Contains(err.Error(), "Close Craftland Studio") {
		t.Fatalf("running editor must refuse, got %v", err)
	}
	// Unknown sibling hash refuses wrapper publish.
	writeBytes(t, filepath.Join(fx.releaseDir(), "fccompile_external.real.exe"), []byte("not-the-genuine-compiler"))
	err = Publish(Options{Root: fx.root, StudioDir: fx.studio, What: "wrapper", Execute: true, Running: fx.notRunning, Out: &bytes.Buffer{}})
	if err == nil || !strings.Contains(err.Error(), "Unexpected genuine compiler hash") {
		t.Fatalf("bad sibling must refuse, got %v", err)
	}
	// Artifact content drift vs manifest refuses before any copy.
	writeBytes(t, filepath.Join(fx.root, "asar-patches", "out-spec2", "app.candidate.asar"), []byte("tampered"))
	err = Publish(Options{Root: fx.root, StudioDir: fx.studio, What: "asar", Execute: true, Running: fx.notRunning, Out: &bytes.Buffer{}})
	if err == nil || !strings.Contains(err.Error(), "rebuild first") {
		t.Fatalf("hash drift must refuse, got %v", err)
	}
}

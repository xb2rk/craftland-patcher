package spawn

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeBytes(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(wd, "..", "..")
	if data, err := os.ReadFile(filepath.Join(root, "go.mod")); err != nil || !strings.HasPrefix(string(data), "module craftland") {
		t.Fatalf("repo root not found from %s", wd)
	}
	return root
}

// TestSpawnFakeCompilerSmoke builds the real wrapper + fake compiler
// and runs one canonical spawn against a staged mini project.
func TestSpawnFakeCompilerSmoke(t *testing.T) {
	// Ambient experiment flags from a developer shell must not leak
	// into the staged spawn (empty value != "1" means off).
	t.Setenv("FCC_V2_PARALLEL_ISO", "")
	t.Setenv("FCC_V2_M2_APPEND", "")
	t.Setenv("FCC_V2_FULL_INCREMENTAL", "")
	t.Setenv("FCC_WRAPPER_V2", "")

	project := t.TempDir()
	writeBytes(t, filepath.Join(project, "Assets", "Scripts", "A.fcg"), "graph GraphA {\n  text = \"hello\"\n}\n")
	writeBytes(t, filepath.Join(project, "Libraries", "lib.txt"), "lib")
	writeBytes(t, filepath.Join(project, "fcconfig.json"), "{}")

	stage := t.TempDir()
	var out, errOut bytes.Buffer
	code := Run(Options{
		Root:     repoRoot(t),
		Project:  project,
		Mode:     "serve",
		Compiler: "fake",
		StageDir: stage,
		Out:      &out,
		ErrOut:   &errOut,
	})
	if code != 0 {
		t.Fatalf("spawn code=%d out=\n%s\nerr=\n%s", code, out.String(), errOut.String())
	}
	compiled := filepath.Join(stage, "proj", "Temp", "UGCLanguage", "compiled", "ScriptManifest.json")
	if _, err := os.Stat(compiled); err != nil {
		t.Fatalf("staged compile output missing: %v\n%s", err, out.String())
	}
	if _, err := os.Stat(filepath.Join(project, "Temp")); !os.IsNotExist(err) {
		t.Fatal("source project must never be written (no Temp created)")
	}
	if !strings.Contains(out.String(), "exit=0") {
		t.Fatalf("missing exit line:\n%s", out.String())
	}
}

func TestSpawnMissingProjectSubdir(t *testing.T) {
	project := t.TempDir() // no Assets/Libraries
	var errOut bytes.Buffer
	code := Run(Options{
		Root: repoRoot(t), Project: project, Mode: "serve", Compiler: "fake",
		StageDir: t.TempDir(), Out: &bytes.Buffer{}, ErrOut: &errOut,
	})
	if code != 1 || !strings.Contains(errOut.String(), "required project subdir missing") {
		t.Fatalf("code=%d err=%s", code, errOut.String())
	}
}

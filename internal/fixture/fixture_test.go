package fixture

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

func makeTemplate(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeBytes(t, filepath.Join(root, "Assets", "a.txt"), "aaa")
	writeBytes(t, filepath.Join(root, "Assets", "sub", "b.txt"), "bbb")
	writeBytes(t, filepath.Join(root, "Assets", "Cache", "skip.txt"), "skipme")
	writeBytes(t, filepath.Join(root, "Assets", "Temp", "skip2.txt"), "skipme2")
	writeBytes(t, filepath.Join(root, "Libraries", "lib.txt"), "lib")
	writeBytes(t, filepath.Join(root, "fcconfig.json"), "{}")
	writeBytes(t, filepath.Join(root, "Temp", "junk.txt"), "junk")
	return root
}

func TestFixtureDryRunAndExecute(t *testing.T) {
	template := makeTemplate(t)
	target := filepath.Join(t.TempDir(), "fixture")

	var out, errOut bytes.Buffer
	code := Run(Options{Template: template, Target: target, Out: &out, ErrOut: &errOut})
	if code != 0 {
		t.Fatalf("dry-run code=%d err=%s", code, errOut.String())
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("dry-run must not create the target")
	}
	if !strings.Contains(out.String(), "PRUNE Assets/Cache/") {
		t.Fatalf("plan must prune Assets/Cache:\n%s", out.String())
	}

	out.Reset()
	code = Run(Options{Template: template, Target: target, Execute: true, Out: &out, ErrOut: &errOut})
	if code != 0 {
		t.Fatalf("execute code=%d err=%s", code, errOut.String())
	}
	for _, want := range []string{
		filepath.Join(target, "Assets", "a.txt"),
		filepath.Join(target, "Assets", "sub", "b.txt"),
		filepath.Join(target, "Libraries", "lib.txt"),
		filepath.Join(target, "fcconfig.json"),
		filepath.Join(target, "Temp", "UGCLanguage", "editorGen"),
		filepath.Join(target, "Temp", "UGCLanguage", "compiled"),
	} {
		if _, err := os.Stat(want); err != nil {
			t.Fatalf("expected %s: %v", want, err)
		}
	}
	for _, unwanted := range []string{
		filepath.Join(target, "Assets", "Cache"),
		filepath.Join(target, "Assets", "Temp"),
		filepath.Join(target, "Temp", "junk.txt"),
	} {
		if _, err := os.Stat(unwanted); !os.IsNotExist(err) {
			t.Fatalf("excluded path was copied: %s", unwanted)
		}
	}
}

func TestFixtureOverlapRefused(t *testing.T) {
	template := makeTemplate(t)
	var errOut bytes.Buffer
	code := Run(Options{Template: template, Target: filepath.Join(template, "inside"), Out: &bytes.Buffer{}, ErrOut: &errOut})
	if code != 2 || !strings.Contains(errOut.String(), "must not be the template") {
		t.Fatalf("overlap code=%d err=%s", code, errOut.String())
	}
	code = Run(Options{Template: filepath.Join(template, "missing"), Target: filepath.Join(t.TempDir(), "x"), Out: &bytes.Buffer{}, ErrOut: &errOut})
	if code != 2 {
		t.Fatalf("missing template code=%d want 2", code)
	}
}

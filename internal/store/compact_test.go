package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPackUnpackRoundTrip(t *testing.T) {
	stage := t.TempDir()
	compiled := filepath.Join(stage, CompiledDirName)
	writeFile(t, filepath.Join(compiled, ScriptManifestName), "{}")
	writeFile(t, filepath.Join(compiled, "a.fccb"), "payload-a")
	writeFile(t, filepath.Join(compiled, "b.fccb"), "OLDID payload")
	key := strings.Repeat("ab", 32)
	digest, err := PackCompiled(stage, key)
	if err != nil {
		t.Fatal(err)
	}
	if digest == "" {
		t.Fatal("empty digest")
	}
	if _, err := os.Stat(filepath.Join(compiled, "a.fccb")); !os.IsNotExist(err) {
		t.Fatal("pack must stub out payload files")
	}
	dst := filepath.Join(t.TempDir(), "out")
	if err := UnpackCompiled(stage, dst, digest, key, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "a.fccb")); string(b) != "payload-a" {
		t.Fatalf("round trip a = %q", b)
	}
	// Wrong digest is rejected before anything is written.
	dst2 := filepath.Join(t.TempDir(), "out2")
	if err := UnpackCompiled(stage, dst2, strings.Repeat("0", 64), key, nil); err == nil {
		t.Fatal("bad digest accepted")
	}
	// Remap applies to destination bytes only and counts replacements.
	remap := &CopyRemap{OldID: "OLDID", NewID: "NEWID"}
	dst3 := filepath.Join(t.TempDir(), "out3")
	if err := UnpackCompiled(stage, dst3, digest, key, remap); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst3, "b.fccb")); string(b) != "NEWID payload" || remap.Count != 1 {
		t.Fatalf("remap b=%q count=%d", b, remap.Count)
	}
}

func TestCompactPathSlots(t *testing.T) {
	root := t.TempDir()
	key := strings.Repeat("ab", 12) + strings.Repeat("cd", 12) + strings.Repeat("ef", 8)
	keys := map[string]string{}
	keyOf := func(dir string) (string, bool) { k, ok := keys[dir]; return k, ok }
	slots := CompactSlots(key)
	first := filepath.Join(root, "s-"+slots[0])
	if err := os.MkdirAll(first, 0o755); err != nil {
		t.Fatal(err)
	}
	keys[first] = strings.Repeat("cd", 32)
	if got, want := CompactPath(root, key, keyOf), filepath.Join(root, "s-"+slots[1]); got != want {
		t.Fatalf("collision slot = %q, want %q", got, want)
	}
	keys[first] = key
	if got := CompactPath(root, key, keyOf); got != first {
		t.Fatalf("own slot = %q, want %q", got, first)
	}
	if got, want := CompactPath(root, "not-hex", keyOf), filepath.Join(root, "not-hex"); got != want {
		t.Fatalf("non-hex key = %q, want %q", got, want)
	}
	// SnapshotPath is compact-only: a legacy full-key dir holding
	// the key is never resolved (it misses and full-compiles).
	legacy := filepath.Join(root, key)
	keys[legacy] = key
	if got := SnapshotPath(root, key, keyOf); got != first {
		t.Fatalf("SnapshotPath with own slot = %q, want %q (not legacy %q)", got, first, legacy)
	}
	keys[first] = strings.Repeat("cd", 32)
	if got, want := SnapshotPath(root, key, keyOf), filepath.Join(root, "s-"+slots[1]); got != want {
		t.Fatalf("SnapshotPath without own slot = %q, want %q (not legacy %q)", got, want, legacy)
	}
}

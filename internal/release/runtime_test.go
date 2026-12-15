package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRuntimeFile(t *testing.T, root, slashRel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(slashRel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// setupRuntimeTree builds a nested staged tree (created out of sorted
// order) and returns its dir and inventory.
func setupRuntimeTree(t *testing.T) (string, []ManifestRuntimeFile) {
	t.Helper()
	dir := t.TempDir()
	writeRuntimeFile(t, dir, "modules/sub/bar.txt", "bar-content")
	writeRuntimeFile(t, dir, "main.js", "main-content")
	writeRuntimeFile(t, dir, "modules/foo.js", "foo-content")
	inv, err := InventoryRuntime(dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, inv
}

func TestInventoryRuntimeAndVerify(t *testing.T) {
	dir, inv := setupRuntimeTree(t)

	wantPaths := []string{"main.js", "modules/foo.js", "modules/sub/bar.txt"}
	wantSizes := map[string]int64{
		"main.js":             int64(len("main-content")),
		"modules/foo.js":      int64(len("foo-content")),
		"modules/sub/bar.txt": int64(len("bar-content")),
	}
	if len(inv) != len(wantPaths) {
		t.Fatalf("inventory len=%d (%v), want %d", len(inv), inv, len(wantPaths))
	}
	for i, f := range inv {
		if f.Path != wantPaths[i] {
			t.Fatalf("inventory[%d].Path=%q, want %q (sorted)", i, f.Path, wantPaths[i])
		}
		if strings.Contains(f.Path, "\\") {
			t.Fatalf("path %q must use forward slashes", f.Path)
		}
		if f.Size != wantSizes[f.Path] {
			t.Fatalf("%s size=%d, want %d", f.Path, f.Size, wantSizes[f.Path])
		}
		digest, err := SHA256File(filepath.Join(dir, filepath.FromSlash(f.Path)))
		if err != nil {
			t.Fatal(err)
		}
		if f.SHA256 != digest {
			t.Fatalf("%s sha256=%q, want %q", f.Path, f.SHA256, digest)
		}
	}
	if err := VerifyRuntimeInventory(dir, inv); err != nil {
		t.Fatalf("verify clean tree: %v", err)
	}
}

func TestVerifyRuntimeInventoryTamper(t *testing.T) {
	dir, inv := setupRuntimeTree(t)
	// Flip one byte, keeping size identical so only the hash catches it.
	writeRuntimeFile(t, dir, "modules/foo.js", "foo-contenX")
	err := VerifyRuntimeInventory(dir, inv)
	if err == nil || !strings.Contains(err.Error(), "mismatch") || !strings.Contains(err.Error(), "modules/foo.js") {
		t.Fatalf("tamper must name mismatch path, err=%v", err)
	}
}

func TestVerifyRuntimeInventoryMissing(t *testing.T) {
	dir, inv := setupRuntimeTree(t)
	if err := os.Remove(filepath.Join(dir, "main.js")); err != nil {
		t.Fatal(err)
	}
	err := VerifyRuntimeInventory(dir, inv)
	if err == nil || !strings.Contains(err.Error(), "missing") || !strings.Contains(err.Error(), "main.js") {
		t.Fatalf("missing must name path, err=%v", err)
	}
}

func TestVerifyRuntimeInventoryExtra(t *testing.T) {
	dir, inv := setupRuntimeTree(t)
	writeRuntimeFile(t, dir, "modules/extra.js", "extra")
	err := VerifyRuntimeInventory(dir, inv)
	if err == nil || !strings.Contains(err.Error(), "extra") || !strings.Contains(err.Error(), "modules/extra.js") {
		t.Fatalf("extra must name path, err=%v", err)
	}
}

func TestVerifyRuntimeInventoryRootDisableIgnored(t *testing.T) {
	dir, inv := setupRuntimeTree(t)
	writeRuntimeFile(t, dir, "DISABLE", "user-data")
	if err := VerifyRuntimeInventory(dir, inv); err != nil {
		t.Fatalf("root DISABLE must be ignored, err=%v", err)
	}
	// And inventory itself excludes the root DISABLE.
	got, err := InventoryRuntime(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got {
		if f.Path == "DISABLE" {
			t.Fatalf("inventory must exclude root DISABLE, got %v", got)
		}
	}
	if len(got) != len(inv) {
		t.Fatalf("inventory with root DISABLE len=%d, want %d", len(got), len(inv))
	}
}

func TestVerifyRuntimeInventoryNestedDisableIsManaged(t *testing.T) {
	dir, inv := setupRuntimeTree(t)
	writeRuntimeFile(t, dir, "modules/DISABLE", "not-user-data")
	// Nested DISABLE is inventoried as a managed file.
	got, err := InventoryRuntime(dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range got {
		if f.Path == "modules/DISABLE" {
			found = true
		}
	}
	if !found {
		t.Fatalf("nested DISABLE must be inventoried, got %v", got)
	}
	// So verifying against the inventory without it reports it as extra.
	err = VerifyRuntimeInventory(dir, inv)
	if err == nil || !strings.Contains(err.Error(), "extra") || !strings.Contains(err.Error(), "modules/DISABLE") {
		t.Fatalf("nested DISABLE must be extra, err=%v", err)
	}
}

func TestLoadManifestLegacyWithoutRuntime(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "v1.0.0.json")
	legacy := `{"features":["x"],"version":"1.0.0","artifacts":{},"stock":{"app_asar":{"file":"app.asar","sha256":"abc","size":3},"fccompile_real":{"file":"fccompile","sha256":"def","size":4}}}`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(path)
	if err != nil {
		t.Fatal(err)
	}
	if m.Runtime != nil {
		t.Fatalf("legacy manifest Runtime=%v, want nil", m.Runtime)
	}
	if m.Version != "1.0.0" {
		t.Fatalf("version=%q, want 1.0.0", m.Version)
	}

	// A pin with the runtime field loads it verbatim.
	path2 := filepath.Join(dir, "v2.0.0.json")
	withRuntime := `{"features":[],"version":"2.0.0","artifacts":{},"stock":{"app_asar":{"file":"app.asar","sha256":"abc"},"fccompile_real":{"file":"fccompile","sha256":"def"}},"runtime":[{"path":"main.js","sha256":"deadbeef","size":42}]}`
	if err := os.WriteFile(path2, []byte(withRuntime), 0o644); err != nil {
		t.Fatal(err)
	}
	m2, err := LoadManifest(path2)
	if err != nil {
		t.Fatal(err)
	}
	if len(m2.Runtime) != 1 || m2.Runtime[0].Path != "main.js" || m2.Runtime[0].SHA256 != "deadbeef" || m2.Runtime[0].Size != 42 {
		t.Fatalf("runtime pin=%+v, want one main.js/deadbeef/42 entry", m2.Runtime)
	}
}

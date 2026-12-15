package wrapper

import (
	"craftland/internal/generation"
	"os"
	"path/filepath"
	"testing"
)

// Unit tests for manifest helpers that had 0% in-process coverage:
// generation.ImportedGIDs (import-path resolution) and generation.SetsEqualAny (JSON set compare).

func TestImportedGIDsResolvesRelativeImports(t *testing.T) {
	dir := t.TempDir()
	srcDir := filepath.Join(dir, "Assets", "Sub")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := "import \"Other.fcg\"\nimport \"../Top.fcg\"\nimport \"Missing.fcg\"\n// import \"Commented.fcg\"\n"
	if err := os.WriteFile(filepath.Join(srcDir, "Main.fcg"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	path2gid := map[string]string{
		"./Assets/Sub/Other.fcg": "gid-other",
		"./Assets/Top.fcg":       "gid-top",
		"./Sub/Other.fcg":        "gid-wrong",
	}
	got := generation.ImportedGIDs(dir, "Assets/Sub/Main.fcg", path2gid)
	if len(got) != 2 || got[0] != "gid-other" || got[1] != "gid-top" {
		t.Errorf("generation.ImportedGIDs = %v, want [gid-other gid-top]", got)
	}
}

func TestImportedGIDsMissingFileAndPlainKeys(t *testing.T) {
	dir := t.TempDir()
	if got := generation.ImportedGIDs(dir, "Nope.fcg", map[string]string{}); got != nil {
		t.Errorf("missing file = %v, want nil", got)
	}
	// Import at project root resolves against the plain (no ./) key too.
	if err := os.WriteFile(filepath.Join(dir, "Root.fcg"),
		[]byte("import \"Lib.fcg\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := generation.ImportedGIDs(dir, "Root.fcg", map[string]string{"Lib.fcg": "gid-lib"})
	if len(got) != 1 || got[0] != "gid-lib" {
		t.Errorf("root import = %v, want [gid-lib]", got)
	}
}

func TestSetsEqualAny(t *testing.T) {
	arr := func(s ...string) []any {
		out := []any{}
		for _, x := range s {
			out = append(out, x)
		}
		return out
	}
	cases := []struct {
		name string
		a, b any
		want bool
	}{
		{"same order", arr("a", "b"), arr("a", "b"), true},
		{"reordered", arr("a", "b"), arr("b", "a"), true},
		{"different member", arr("a", "b"), arr("a", "c"), false},
		{"duplicate masks removal", arr("a", "b"), arr("a", "a"), false},
		{"different length", arr("a"), arr("a", "b"), false},
		{"both empty", arr(), arr(), true},
		{"non-array a", "nope", arr(), true}, // len(non-array)=0 matches empty
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := generation.SetsEqualAny(tc.a, tc.b); got != tc.want {
				t.Errorf("generation.SetsEqualAny(%v,%v) = %v, want %v", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

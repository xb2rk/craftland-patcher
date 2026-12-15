package gen

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDeclarationsParser(t *testing.T) {
	src := "/* header\n   comment */\n" +
		"func F(a Map<int,List<object>>, b string) bool\n" +
		"// func Hidden(x int)\n" +
		"func G(x int, y string)\n" +
		"func Multi(\n" +
		"  a int)\n"
	got := Declarations("StdLibrary.fcc", []byte(src))
	if len(got["F"]) != 1 {
		t.Fatalf("F declarations = %v", got["F"])
	}
	d := got["F"][0]
	if d.Owner != "StdLibrary.fcc" || d.Return != "bool" || len(d.Params) != 2 || d.Params[0] != "Map<int,List<object>>" || d.Params[1] != "string" {
		t.Fatalf("F = %+v", d)
	}
	if len(got["G"]) != 1 || got["G"][0].Return != "" {
		t.Fatalf("G = %v", got["G"])
	}
	if _, bad := got["Hidden"]; bad {
		t.Fatal("commented declaration parsed")
	}
	if _, bad := got["Multi"]; bad {
		t.Fatal("multiline declaration parsed by one-line parser")
	}
}

// Coverage gate against the installed toolchain: every API in the
// shipped BuiltinSymbol.json mirror should have a parseable .fcc
// declaration except a known residue (synthetic/replication APIs and
// multi-line signatures). The 787/900 baseline was measured with this
// exact parser during RC4 G2; the threshold leaves headroom for small
// toolchain drift while still failing loud on parser regressions.
func TestDeclarationsCoverBuiltinSymbol(t *testing.T) {
	mirrorPath := FindBuiltinSource()
	if mirrorPath == "" {
		t.Skip("no BuiltinSymbol.json found")
	}
	dir := filepath.Dir(mirrorPath)
	data, err := os.ReadFile(mirrorPath)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		FileSpaces []struct {
			Path   string
			Symbol struct {
				APIs []struct {
					ID   int64
					Name string
				}
			}
		}
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, fs := range doc.FileSpaces {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(fs.Path)))
		if err != nil {
			t.Fatalf("read %s: %v", fs.Path, err)
		}
		files[fs.Path] = b
	}
	total, matched := 0, 0
	for _, fs := range doc.FileSpaces {
		decls := Declarations(fs.Path, files[fs.Path])
		for _, api := range fs.Symbol.APIs {
			total++
			if len(decls[api.Name]) > 0 {
				matched++
			}
		}
	}
	t.Logf("declarations cover %d/%d APIs", matched, total)
	if total == 0 {
		t.Fatal("no APIs in mirror")
	}
	if matched < 780 {
		t.Fatalf("declaration coverage regressed: %d/%d", matched, total)
	}
}

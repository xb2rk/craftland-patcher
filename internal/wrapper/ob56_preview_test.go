package wrapper

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExactHUDInput(t *testing.T) {
	egen, out := t.TempDir(), t.TempDir()
	sym := filepath.Join(egen, editorGenSymbolName)
	hud := []byte("{\"Name\":\"EResUI\",\"Items\":[{\"Name\":\"HUD\",\"Value\":\"\"}]}")
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(sym, hud)
	t.Setenv("FCC_BUILD_KIND", "preview")
	t.Setenv("FCC_EDITORGEN_READY", "0")
	if exactHUDInput(egen, out) != "" {
		t.Fatal("admitted incomplete EditorGen")
	}
	t.Setenv("FCC_EDITORGEN_READY", "1")
	before := exactHUDInput(egen, out)
	if before == "" {
		t.Fatal("rejected the only empty HUD group")
	}
	write(filepath.Join(out, "StringCollection.json"), []byte("{}"))
	withCollection := exactHUDInput(egen, out)
	if withCollection == "" || withCollection == before {
		t.Fatal("missing StringCollection binding")
	}
	write(filepath.Join(egen, "editor.fcc"), []byte("enum EResUI { HUD }"))
	if exactHUDInput(egen, out) == withCollection {
		t.Fatal("missing EditorGen file binding")
	}
	both := append([]byte("{\"a\":"), hud...)
	both = append(both, []byte(",\"b\":{\"Name\":\"EResTexture\",\"Items\":[{\"Value\":\"\"}]}}")...)
	write(sym, both)
	if exactHUDInput(egen, out) != "" {
		t.Fatal("admitted an empty texture group")
	}
	write(sym, hud)
	t.Setenv("FCC_BUILD_KIND", "publish")
	if exactHUDInput(egen, out) != "" {
		t.Fatal("admitted Publish to preview-only cache")
	}
}

func TestPhase310OnlyPreviewSelection(t *testing.T) {
	t.Setenv("FCC_PHASE310_ONLY", "1")
	t.Setenv("FCC_BUILD_KIND", "preview")
	for _, name := range []string{"PlantsVsZombiesFCC", "DigAPet"} {
		inv := Invocation{Cwd: filepath.Join(t.TempDir(), name), Args: []string{"-g", "-d"}}
		if !phase310OnlyRequested(inv) {
			t.Fatalf("%s strict preview rejected", name)
		}
		inv.Args = []string{"-g", "-c"}
		if phase310OnlyRequested(inv) {
			t.Fatalf("%s release selected strict preview", name)
		}
	}
	if phase310OnlyRequested(Invocation{Cwd: "PlantsVsZombiesFCC-ui-sync"}) {
		t.Fatal("admitted a different checkout")
	}
	t.Setenv("FCC_BUILD_KIND", "publish")
	if phase310OnlyRequested(Invocation{Cwd: "DigAPet"}) {
		t.Fatal("admitted Publish")
	}
}

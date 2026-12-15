package wrapper

import (
	"bytes"
	"craftland/internal/isocompile"
	"path/filepath"
	"strings"
	"testing"
)

func TestStableEmptyHUDNoStore(t *testing.T) {
	t.Setenv("FCC_EDITORGEN_READY", "1")
	f := baseRunFixture(t, false)
	p := filepath.Join(f.inv.EgenAbs, editorGenSymbolName)
	writeTestFile(t, p, strings.Replace(badSymbolJSON(), "EResThings", "EResUI", 1))
	var out, errb bytes.Buffer
	if runCanonical(f.inv, modeServe, &fakeRunner{}, &out, &errb) != 0 {
		t.Fatal("compile failed")
	}
	assertFullNoStoreBadSymbol(t, f)
	for _, r := range readJSONLines(t, filepath.Join(f.inv.CacheRoot, shadowLogName)) {
		if r["unchangedEmptyHUD"] == float64(1) {
			return
		}
	}
	t.Fatal("missing unchanged HUD diagnostic")
}

func TestSlimStubImports(t *testing.T) {
	src := `import "A.fcg" as Removed
import "B.fcg" as Keep
import "C.fcc" as Contract
import "Other.fcg"
import "D.fcg" as _
graph Test {
  x Keep.Value
}`
	got := isocompile.TrimStubImports(src)
	if got != src[strings.Index(src, "\n"):] {
		t.Fatal(got)
	}
}

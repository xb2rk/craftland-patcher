package merge

import (
	"path/filepath"
	"strings"
	"testing"

	"craftland/internal/generation"
)

func TestPartialFieldIdentity(t *testing.T) {
	pinLegacyProfile(t)
	const symbols = `{"FileSpaces":[{"Path":"EditorGenLib.fcc","Symbol":{"Components":[{"Name":"UIWidgetButton","ID":41,"Props":[{"ID":100006,"Name":"Arg0"}]},{"Name":"Collider","ID":165,"Props":[{"ID":100009,"Name":"Arg0"}]}]}}]}`
	for _, tc := range []struct {
		name, from, to string
		ok             bool
	}{
		{"same", "", "", true}, {"project parameter", "", "", true}, {"renamed", "Arg0", "Other", false}, {"id drift", "100006", "100099", false}, {"duplicate id", "100009", "100006", false}, {"wrong owner", "UIWidgetButton", "OtherButton", false}, {"missing", "EditorGenLib", "Unknown", false}, {"duplicate name", "Collider", "UIWidgetButton", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := symbols
			if tc.name == "project parameter" {
				fixture = strings.ReplaceAll(symbols, "Arg0", "CustomEffectParam")
			}
			root := t.TempDir()
			iso := filepath.Join(root, "iso")
			prev := filepath.Join(root, "prev")
			writeTestFile(t, filepath.Join(iso, "Temp", "UGCLanguage", generation.EditorGenDirName, generation.EditorGenSymbolName), fixture)
			writeTestFile(t, filepath.Join(prev, generation.EditorGenDirName, generation.EditorGenSymbolName), strings.Replace(fixture, tc.from, tc.to, 1))
			ctx := &manifestPhaseCtx{isoCompiled: filepath.Join(iso, "compiled"), prevCompiled: filepath.Join(prev, "compiled")}
			r := manifestRemapper{c: ctx, genCtx: generation.ProcessGeneration.Load()}
			entry := func(id float64) map[string]any {
				return map[string]any{"PartialPropItems": map[string]any{"41": []any{id}}}
			}
			if got := r.remapPartialPropItems(entry(100006), entry(100006)); got != tc.ok {
				t.Fatal(got)
			}
			if r.remapPartialPropItems(entry(100009), entry(100009)) || r.remapPartialPropItems(entry(100006), entry(100009)) {
				t.Fatal("cross-component binding accepted")
			}
			if tc.ok && !r.stablePartial(165, []uint64{100009}) {
				t.Fatal("Collider.Arg0 failed")
			}
			ctx.flat = FlatMaps{"prop": {100006: 100009}}
			if r.remapPartialPropItems(entry(100006), entry(100006)) {
				t.Fatal("conflicting remap accepted")
			}
		})
	}
}

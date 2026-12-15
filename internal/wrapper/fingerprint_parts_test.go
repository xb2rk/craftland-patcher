package wrapper

import (
	"craftland/internal/generation"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// richSymbolOpts parameterizes richSymbolJSON for the REA two-part
// fingerprint tests: one stable component+prop, one stable enum, one
// ERes* and one EResKey* entry, one normal graph and the Res graph.
type richSymbolOpts struct {
	nsID         int
	uidSeed      int
	compID       int
	propID       int
	propName     string
	stableEnumID int
	eresID       int
	eresKeyID    int
	itemName     string
	itemValue    string
	suffix       string
}

func baseRichOpts() richSymbolOpts {
	return richSymbolOpts{
		nsID: 42, uidSeed: 100010, compID: 14, propID: 1401, propName: "PropX",
		stableEnumID: 100001, eresID: -12345, eresKeyID: 777001,
		itemName: "Hud", itemValue: "hud-res", suffix: "AAA111",
	}
}

func richSymbolJSON(o richSymbolOpts) string {
	return fmt.Sprintf(`{"NameSpace":{"Name":"NS","ID":%d,"UIDSeed":%d},"FileSpaces":[{"Path":"EditorGenLib.fcc","Symbol":{`+
		`"Components":[{"ID":%d,"Name":"CompA","Props":[{"ID":%d,"Name":"%s"},{"ID":1402,"Name":"PropY"}]}],`+
		`"Events":[{"ID":100007,"Name":"OnA"}],`+
		`"Enums":[{"ID":%d,"Name":"EPhase","Items":[]},{"ID":%d,"Name":"EResUI","Items":[{"Name":"%s","Value":"%s"},{"Name":"Menu","Value":"menu-res"}]},{"ID":%d,"Name":"EResKeyUI","Items":[]}],`+
		`"Graphs":[{"ID":9001,"Name":"MyGraph","Props":[{"ID":"p1","Name":"VarA"}],"Funcs":[{"ID":"f1","Name":"FuncA"}]},{"ID":"%s%s","Name":"Res","Props":[{"ID":"EDITOR_GEN_Resourceui","Name":"UI"}]}]`+
		`}}]}`,
		o.nsID, o.uidSeed, o.compID, o.propID, o.propName,
		o.stableEnumID, o.eresID, o.itemName, o.itemValue, o.eresKeyID,
		registrationIDPrefix, o.suffix)
}

// TestSymbolFingerprintPartsREA pins the REA section-5 split: ERes-only
// ID permutation leaves the stable hash equal but changes the
// generation token; stable-section ID/member changes move only the
// stable hash; a registration-suffix-only change moves neither.
func TestSymbolFingerprintPartsREA(t *testing.T) {
	base := richSymbolJSON(baseRichOpts())
	baseStable, baseToken := generation.SymbolFingerprintParts([]byte(base))
	if !generation.SymbolPartsParseable(baseStable, baseToken) {
		t.Fatalf("base parts must be parseable: %q %q", baseStable, baseToken)
	}
	if !strings.HasPrefix(baseStable, "stable:") || !strings.HasPrefix(baseToken, "generation:") {
		t.Fatalf("part formats: %q %q", baseStable, baseToken)
	}
	if s2, t2 := generation.SymbolFingerprintParts([]byte(base)); s2 != baseStable || t2 != baseToken {
		t.Fatal("parts must be deterministic")
	}
	mut := func(fn func(o *richSymbolOpts)) richSymbolOpts {
		o := baseRichOpts()
		fn(&o)
		return o
	}
	cases := []struct {
		name       string
		opts       richSymbolOpts
		wantStable bool // equal to base
		wantToken  bool // equal to base
	}{
		{"eres ids permuted (editor regeneration)", mut(func(o *richSymbolOpts) { o.eresID = -987654; o.eresKeyID = 4321 }), true, false},
		{"stable enum id change", mut(func(o *richSymbolOpts) { o.stableEnumID = 100002 }), false, true},
		{"component id change", mut(func(o *richSymbolOpts) { o.compID = 15 }), false, true},
		{"member prop id change", mut(func(o *richSymbolOpts) { o.propID = 1409 }), false, true},
		{"member rename", mut(func(o *richSymbolOpts) { o.propName = "PropZ" }), false, true},
		{"eres item rename", mut(func(o *richSymbolOpts) { o.itemName = "HUD" }), false, true},
		{"eres item value change", mut(func(o *richSymbolOpts) { o.itemValue = "hud-res-2" }), false, true},
		{"namespace id change", mut(func(o *richSymbolOpts) { o.nsID = 43 }), false, true},
		{"suffix only (new editor session)", mut(func(o *richSymbolOpts) { o.suffix = "BBB222" }), true, true},
		{"uidseed only (excluded by design)", mut(func(o *richSymbolOpts) { o.uidSeed = 100999 }), true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stable, token := generation.SymbolFingerprintParts([]byte(richSymbolJSON(tc.opts)))
			if (stable == baseStable) != tc.wantStable {
				t.Fatalf("stable equal=%v want %v (stable=%q base=%q)", stable == baseStable, tc.wantStable, stable, baseStable)
			}
			if (token == baseToken) != tc.wantToken {
				t.Fatalf("token equal=%v want %v (token=%q base=%q)", token == baseToken, tc.wantToken, token, baseToken)
			}
		})
	}
	// Serialization reorder (keys, entries, members, items) of the same
	// generation converges in both parts.
	reordered := `{"FileSpaces":[{"Symbol":{"Graphs":[{"Props":[{"Name":"UI","ID":"EDITOR_GEN_Resourceui"}],"Name":"Res","ID":"` +
		registrationIDPrefix + `AAA111"},{"Funcs":[{"Name":"FuncA","ID":"f1"}],"Props":[{"Name":"VarA","ID":"p1"}],"Name":"MyGraph","ID":9001}],"Events":[{"Name":"OnA","ID":100007}],"Enums":[{"Items":[],"Name":"EResKeyUI","ID":777001},{"Items":[{"Value":"menu-res","Name":"Menu"},{"Value":"hud-res","Name":"Hud"}],"Name":"EResUI","ID":-12345},{"Items":[],"Name":"EPhase","ID":100001}],"Components":[{"Props":[{"Name":"PropY","ID":1402},{"Name":"PropX","ID":1401}],"Name":"CompA","ID":14}]},"Path":"EditorGenLib.fcc"}],"NameSpace":{"UIDSeed":100010,"ID":42,"Name":"NS"}}`
	if s, tok := generation.SymbolFingerprintParts([]byte(reordered)); s != baseStable || tok != baseToken {
		t.Fatalf("reordered serialization must converge: stable=%q token=%q", s, tok)
	}
	// Fields outside the projection (unknown top-level/entry keys) are
	// deliberately ignored -- pinned divergence from v1.0.21 canonical.
	extra := strings.Replace(base, `{"NameSpace"`, `{"ExtraTop":1,"NameSpace"`, 1)
	extra = strings.Replace(extra, `"Props"`, `"Comment":"x","Props"`, 1)
	if s, tok := generation.SymbolFingerprintParts([]byte(extra)); s != baseStable || tok != baseToken {
		t.Fatalf("extra-field-only change must not move either part: stable=%q token=%q", s, tok)
	}
	// Unparseable input: fallback markers, distinct from any valid part,
	// and never parseable-as-equal.
	for _, bad := range []string{"{not json", "", "[]"} {
		s, tok := generation.SymbolFingerprintParts([]byte(bad))
		if s != generation.SymbolStableUnparseable || tok != generation.SymbolGenerationUnparseable {
			t.Fatalf("unparseable %q: got %q/%q, want fallbacks", bad, s, tok)
		}
		if s == baseStable || tok == baseToken || generation.SymbolPartsParseable(s, tok) {
			t.Fatalf("unparseable %q must mismatch valid parts: %q/%q", bad, s, tok)
		}
	}
	// Missing file via the egen helper yields the same fallbacks.
	if s, tok := generation.SymbolPartsOfEgen(filepath.Join(t.TempDir(), "missing")); s != generation.SymbolStableUnparseable || tok != generation.SymbolGenerationUnparseable {
		t.Fatalf("missing symbol parts = %q/%q, want fallbacks", s, tok)
	}
}

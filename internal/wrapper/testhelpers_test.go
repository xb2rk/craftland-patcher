package wrapper

import (
	"fmt"
	"testing"

	"craftland/internal/generation"
	"craftland/internal/testsupport"
)

// Thin re-exports of the shared helpers now living in
// internal/testsupport (refactor P2). Wrapper tests that stay here
// (run/staging/serve fixtures) keep calling the short names; the
// implementations live in testsupport so generation/merge/store
// tests can share them without the wrapper dependency.

func writeTestFile(t *testing.T, path, content string) {
	testsupport.WriteTestFile(t, path, content)
}

func makeGoodEgen(t *testing.T, dir, suffix string) {
	testsupport.MakeGoodEgen(t, dir, suffix)
}

func goodSymbolJSON(suffix string) string {
	return testsupport.GoodSymbolJSON(suffix)
}

func pinLegacyProfile(t *testing.T) {
	testsupport.PinLegacyProfile(t)
}

func pinIntegrationGeneration(t *testing.T, editorGen string) *generation.Context {
	return testsupport.PinIntegrationGeneration(t, editorGen)
}

// richSymbolOpts parameterizes richSymbolJSON for the token/restore
// tests: one stable component+prop, one stable enum, one ERes* and
// one EResKey* entry, one normal graph and the Res graph. (Moved
// here from fingerprint_parts_test.go in refactor P2; the generation
// package copy serves its own tests.)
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

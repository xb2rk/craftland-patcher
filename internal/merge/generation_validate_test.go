package merge

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"craftland/internal/compwire"
	"craftland/internal/generation"
	"craftland/internal/store"
)

func TestRemapEvidence(t *testing.T) {
	for _, bad := range []idObservation{{space: "prop", from: 123, to: 456, field: "operand"}, {space: "prop", from: 789, to: 123, field: "operand"}} {
		if _, err := (&mergeIndexes{}).buildRemapPlan([]changedInfo{
			{rel: "A.fcg", observations: []idObservation{{space: "prop", from: 123, to: 123, field: "operand"}}},
			{rel: "B.fcg", observations: []idObservation{bad}},
		}); err == nil || !strings.Contains(err.Error(), "A.fcg") || !strings.Contains(err.Error(), "B.fcg") {
			t.Fatalf("conflicting observation accepted: %v", err)
		}
	}
	p, err := (&mergeIndexes{}).buildRemapPlan([]changedInfo{
		{rel: "A.fcg", observations: []idObservation{{space: "prop", from: 123, to: 456, field: "operand"}, {space: "event", from: 123, to: 123, field: "operand"}}},
	})
	if err != nil || p.ids["prop"][123] != 456 || p.ids["event"][123] != 123 {
		t.Fatalf("independent spaces rejected: %v", err)
	}
	if _, ok := p.ids["prop"][456]; ok {
		t.Fatal("destination ID alone seeded identity")
	}
}

func TestGenerationValidatorInstalled(t *testing.T) {
	dir := os.Getenv("FC_TEST_FULL")
	compiler := os.Getenv("FC_TEST_COMPILER")
	if dir == "" || compiler == "" {
		t.Skip("set FC_TEST_FULL and FC_TEST_COMPILER")
	}
	editorGen := filepath.Join(filepath.Dir(dir), generation.EditorGenDirName)
	c, err := generation.NewGeneration(compiler, editorGen)
	if err != nil {
		t.Fatal(err)
	}
	if !generation.ProcessGeneration.CompareAndSwap(nil, c) {
		t.Fatal("generation already active")
	}
	defer generation.ProcessGeneration.CompareAndSwap(c, nil)
	if err := generation.ValidateGenerationBindings(dir, editorGen, c); err != nil {
		t.Fatal(err)
	}
}

func TestGenerationValidatorRejectsCandidate(t *testing.T) {
	base := t.TempDir()
	const rel = "./Assets/A.fcg"
	gid := base64.StdEncoding.EncodeToString([]byte(rel))
	graph := compwire.WrapBlob(compwire.EncodeMsg(&compwire.Msg{V: map[int][]any{compwire.GraphFieldName: {"A"}}}, "Graph"))
	writeTestFile(t, filepath.Join(base, gid), string(graph))
	m := map[string]any{
		"GraphID2Path": map[string]string{gid: rel},
		"ScriptDepend": map[string]any{},
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(base, generation.ScriptManifestName), string(b))
	dir := t.TempDir()
	if err := store.CopyTreeDir(base, dir); err != nil {
		t.Fatal(err)
	}
	if err := generation.ValidateCandidate(dir, base, "", nil, "", "", generation.ProcessGeneration.Load()); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, gid), string(append(append([]byte(nil), graph...), 0)))
	if err := generation.ValidateCandidate(dir, base, "", nil, "", "", generation.ProcessGeneration.Load()); err == nil {
		t.Fatal("changed retained graph accepted")
	}
	if err := os.Remove(filepath.Join(dir, gid)); err != nil {
		t.Fatal(err)
	}
	if err := generation.ValidateCandidate(dir, base, "", nil, "", "", generation.ProcessGeneration.Load()); err == nil {
		t.Fatal("missing graph accepted")
	}
	types := generation.GenMaps{TypeByID: map[uint64]string{100000: "ZombieStateComp", 100001: "Other"}}
	props := map[uint64]string{100002: "ZombieStateComp._Owner"}
	entry := map[string]any{"PartialPropItems": map[string]any{"100000": []any{float64(100002)}}}
	if err := generation.ValidateDependencyRow(entry, nil, dir, types, nil, nil, props, nil, nil); err != nil {
		t.Fatal(err)
	}
	entry["PartialPropItems"] = map[string]any{"100001": []any{float64(100002)}}
	if err := generation.ValidateDependencyRow(entry, nil, dir, types, nil, nil, props, nil, nil); err == nil {
		t.Fatal("existing property under the wrong owner accepted")
	}
}

func TestResourceKeyDoesNotDeclareEvent(t *testing.T) {
	const id = 694094
	keys := map[uint64]string{id: "EResKeyPrefab"}
	for _, tc := range []struct {
		field string
		valid bool
	}{{"ComponentItems", true}, {"EnumItems", true}, {"EventItems", false}} {
		err := generation.ValidateDependencyRow(map[string]any{tc.field: []any{float64(id)}}, nil, "", generation.GenMaps{}, nil, keys, nil, nil, nil)
		if (err == nil) != tc.valid {
			t.Errorf("%s: %v", tc.field, err)
		}
	}
}

// A resource-key enum whose volatile ID lands below the builtin
// floor (live case: EResKeySprite=26484) must resolve as a return
// type once its ID is marked from the paired symbol's key table.
func TestResourceEnumResolvesSignatureReturnType(t *testing.T) {
	ctx := &generation.Context{Profile: generation.Compatibility{Floor: 100000}, Registry: generation.Registry{
		Types:  map[uint64]string{5: "string"},
		APIIDs: map[uint64]bool{12: true},
	}}
	if !generation.ProcessGeneration.CompareAndSwap(nil, ctx) {
		t.Fatal("generation already active")
	}
	defer generation.ProcessGeneration.CompareAndSwap(ctx, nil)
	call := msgOf(map[int][]any{
		compwire.FuncCallerFieldName:       {"Invoke GetElementSprite"},
		compwire.FuncCallerFieldType:       {uint64(12)},
		compwire.FuncCallerFieldReturnType: {uint64(26484)},
	})
	decl := msgOf(map[int][]any{compwire.FuncCallerFieldSubCallerData: {call}})
	g := msgOf(map[int][]any{compwire.GraphFieldFunctions: {decl}})
	data := compwire.WrapBlob(compwire.EncodeMsg(g, "Graph"))
	types := generation.GenMaps{TypeByID: map[uint64]string{}}
	if err := generation.ValidateGraphSignatures(data, types, ctx); err == nil {
		t.Fatal("reserved-range return type without enum marking must be rejected")
	}
	types = generation.WithResourceEnums(types, map[uint64]string{26484: "EResKeySprite"})
	if err := generation.ValidateGraphSignatures(data, types, ctx); err != nil {
		t.Fatalf("resource enum return type must resolve after marking: %v", err)
	}
}

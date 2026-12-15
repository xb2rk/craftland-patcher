package wrapper

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemapEvidence(t *testing.T) {
	for _, bad := range []idObservation{{"prop", 123, 456, "operand"}, {"prop", 789, 123, "operand"}} {
		if _, err := (&mergeIndexes{}).buildRemapPlan([]changedInfo{
			{rel: "A.fcg", observations: []idObservation{{"prop", 123, 123, "operand"}}},
			{rel: "B.fcg", observations: []idObservation{bad}},
		}); err == nil || !strings.Contains(err.Error(), "A.fcg") || !strings.Contains(err.Error(), "B.fcg") {
			t.Fatalf("conflicting observation accepted: %v", err)
		}
	}
	p, err := (&mergeIndexes{}).buildRemapPlan([]changedInfo{
		{rel: "A.fcg", observations: []idObservation{{"prop", 123, 456, "operand"}, {"event", 123, 123, "operand"}}},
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
	editorGen := filepath.Join(filepath.Dir(dir), editorGenDirName)
	c, err := newGeneration(compiler, editorGen)
	if err != nil {
		t.Fatal(err)
	}
	if !processGeneration.CompareAndSwap(nil, c) {
		t.Fatal("generation already active")
	}
	defer processGeneration.CompareAndSwap(c, nil)
	if err := validateGenerationBindings(dir, editorGen, c); err != nil {
		t.Fatal(err)
	}
}

func TestGenerationValidatorRejectsCandidate(t *testing.T) {
	base := t.TempDir()
	const rel = "./Assets/A.fcg"
	gid := base64.StdEncoding.EncodeToString([]byte(rel))
	graph := wrapBlob(encodeMsg(&Msg{V: map[int][]any{graphFieldName: {"A"}}}, "Graph"))
	writeTestFile(t, filepath.Join(base, gid), string(graph))
	m := map[string]any{
		"GraphID2Path": map[string]string{gid: rel},
		"ScriptDepend": map[string]any{},
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(base, scriptManifestName), string(b))
	dir := t.TempDir()
	if err := copyTreeDir(base, dir); err != nil {
		t.Fatal(err)
	}
	if err := validateCandidate(dir, base, "", nil, "", "", processGeneration.Load()); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, gid), string(append(append([]byte(nil), graph...), 0)))
	if err := validateCandidate(dir, base, "", nil, "", "", processGeneration.Load()); err == nil {
		t.Fatal("changed retained graph accepted")
	}
	if err := os.Remove(filepath.Join(dir, gid)); err != nil {
		t.Fatal(err)
	}
	if err := validateCandidate(dir, base, "", nil, "", "", processGeneration.Load()); err == nil {
		t.Fatal("missing graph accepted")
	}
	types := GenMaps{TypeByID: map[uint64]string{100000: "ZombieStateComp", 100001: "Other"}}
	props := map[uint64]string{100002: "ZombieStateComp._Owner"}
	entry := map[string]any{"PartialPropItems": map[string]any{"100000": []any{float64(100002)}}}
	if err := validateDependencyRow(entry, nil, dir, types, nil, nil, props, nil, nil); err != nil {
		t.Fatal(err)
	}
	entry["PartialPropItems"] = map[string]any{"100001": []any{float64(100002)}}
	if err := validateDependencyRow(entry, nil, dir, types, nil, nil, props, nil, nil); err == nil {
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
		err := validateDependencyRow(map[string]any{tc.field: []any{float64(id)}}, nil, "", GenMaps{}, nil, keys, nil, nil, nil)
		if (err == nil) != tc.valid {
			t.Errorf("%s: %v", tc.field, err)
		}
	}
}

// A resource-key enum whose volatile ID lands below the builtin
// floor (live case: EResKeySprite=26484) must resolve as a return
// type once its ID is marked from the paired symbol's key table.
func TestResourceEnumResolvesSignatureReturnType(t *testing.T) {
	ctx := &generationContext{Profile: compatibility{Floor: 100000}, Registry: semanticRegistry{
		Types:  map[uint64]string{5: "string"},
		APIIDs: map[uint64]bool{12: true},
	}}
	if !processGeneration.CompareAndSwap(nil, ctx) {
		t.Fatal("generation already active")
	}
	defer processGeneration.CompareAndSwap(ctx, nil)
	call := msgOf(map[int][]any{
		funcCallerFieldName:       {"Invoke GetElementSprite"},
		funcCallerFieldType:       {uint64(12)},
		funcCallerFieldReturnType: {uint64(26484)},
	})
	decl := msgOf(map[int][]any{funcCallerFieldSubCallerData: {call}})
	g := msgOf(map[int][]any{graphFieldFunctions: {decl}})
	data := wrapBlob(encodeMsg(g, "Graph"))
	types := GenMaps{TypeByID: map[uint64]string{}}
	if err := validateGraphSignatures(data, types, ctx); err == nil {
		t.Fatal("reserved-range return type without enum marking must be rejected")
	}
	types = withResourceEnums(types, map[uint64]string{26484: "EResKeySprite"})
	if err := validateGraphSignatures(data, types, ctx); err != nil {
		t.Fatalf("resource enum return type must resolve after marking: %v", err)
	}
}

func TestHitRejectsLegacyMergeBindingBeforeRestore(t *testing.T) {
	m := Meta{Version: pairedMergeMetaVersion - 1, Generation: &generationRecord{Parent: "previous"}}
	res := serveHit(&GateInput{Meta: m}, nil, nil)
	if res.Served || len(res.Reasons) != 1 || res.Reasons[0] != "hit:legacy-merge-binding" {
		t.Fatal(res)
	}
	m.Generation.Parent = ""
	if staleMergeBinding(m) {
		t.Fatal("full generation lost compatibility")
	}
	m.Generation.Parent = "previous"
	m.Version = pairedMergeMetaVersion
	if staleMergeBinding(m) {
		t.Fatal("new merge generation lost compatibility")
	}
}

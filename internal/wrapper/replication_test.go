package wrapper

import (
	"craftland/internal/compwire"
	"craftland/internal/generation"
	"craftland/internal/merge"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplicationSnapshots(t *testing.T) {
	for _, env := range []string{"FC_TEST_FULL", "FC_TEST_BAD"} {
		dir := os.Getenv(env)
		if dir == "" {
			continue
		}
		err := validateReplication(dir)
		t.Log(env, err)
		if env == "FC_TEST_FULL" && err != nil || env == "FC_TEST_BAD" && err == nil {
			t.Fail()
		}
	}
}
func TestReplicationLegacySnapshot(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "meta.json"), `{"Key":"a3dd15f32d3f"}`)
	if _, ok := loadMeta(dir); ok {
		t.Fatal("legacy snapshot eligible")
	}
}
func TestReplicationPayload(t *testing.T) {
	pinLegacyProfile(t)
	value := func(id uint64) *compwire.Msg {
		return &compwire.Msg{V: map[int][]any{compwire.VarValueFieldInt64Value: {id}}}
	}
	f := &compwire.Msg{V: map[int][]any{compwire.FuncCallerFieldName: {"Invoke SetReplicationData"}, compwire.FuncCallerFieldParams: {&compwire.Msg{}, value(100873), value(100873)}}}
	g := &compwire.Msg{V: map[int][]any{compwire.GraphFieldFunctions: {f}}}
	iso := map[uint64]string{100873: "ZombieStateComp._Owner"}
	out, missing := merge.TransformGraph(generation.ProcessGeneration.Load(), g, merge.FlatMaps{"prop": {100873: 100604}}, generation.GenMaps{}, iso, nil)
	if len(missing) != 0 || !sameReplication(generation.ProcessGeneration.Load(), g, out, iso, map[uint64]string{100604: iso[100873]}) || sameReplication(generation.ProcessGeneration.Load(), g, out, iso, map[uint64]string{100604: "ZombieStateComp.ZombieEID"}) {
		t.Fatal("property remap")
	}
	args := compwire.MsgList(compwire.MsgList(out, compwire.GraphFieldFunctions)[0], compwire.FuncCallerFieldParams)
	if id, _ := compwire.MsgVar(args[2], compwire.VarValueFieldInt64Value); id != 100873 {
		t.Fatal("payload remapped")
	}
}
func TestReplicationProperty(t *testing.T) {
	pinLegacyProfile(t)
	for _, id := range []uint64{100604, 100873} {
		arg := &compwire.Msg{V: map[int][]any{compwire.VarValueFieldInt64Value: {id}}}
		f := &compwire.Msg{V: map[int][]any{compwire.FuncCallerFieldName: {"Invoke GetReplicationData"}, compwire.FuncCallerFieldParams: {&compwire.Msg{}, arg}}}
		g := &compwire.Msg{V: map[int][]any{compwire.GraphFieldFunctions: {f}}}
		err := generation.CheckReplicationGraph(generation.ProcessGeneration.Load(), g, map[uint64]string{100604: "ZombieStateComp._Owner"}, map[uint64]bool{100604: true})
		if id == 100604 && err != nil || id == 100873 && (err == nil || !strings.Contains(err.Error(), "100873")) {
			t.Fatalf("%d: %v", id, err)
		}
	}
}

func validateReplication(dir string) error {
	_, _, err := verifyReplication(generation.ProcessGeneration.Load(), dir, filepath.Join(filepath.Dir(dir), editorGenDirName), nil)
	return err
}

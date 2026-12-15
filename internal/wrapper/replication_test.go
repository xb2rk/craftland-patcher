package wrapper

import (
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
	value := func(id uint64) *Msg { return &Msg{V: map[int][]any{varValueFieldInt64Value: {id}}} }
	f := &Msg{V: map[int][]any{funcCallerFieldName: {"Invoke SetReplicationData"}, funcCallerFieldParams: {&Msg{}, value(100873), value(100873)}}}
	g := &Msg{V: map[int][]any{graphFieldFunctions: {f}}}
	iso := map[uint64]string{100873: "ZombieStateComp._Owner"}
	out, missing := transformGraph(processGeneration.Load(), g, flatMaps{"prop": {100873: 100604}}, GenMaps{}, iso, nil)
	if len(missing) != 0 || !sameReplication(processGeneration.Load(), g, out, iso, map[uint64]string{100604: iso[100873]}) || sameReplication(processGeneration.Load(), g, out, iso, map[uint64]string{100604: "ZombieStateComp.ZombieEID"}) {
		t.Fatal("property remap")
	}
	args := msgList(msgList(out, graphFieldFunctions)[0], funcCallerFieldParams)
	if id, _ := msgVar(args[2], varValueFieldInt64Value); id != 100873 {
		t.Fatal("payload remapped")
	}
}
func TestReplicationProperty(t *testing.T) {
	pinLegacyProfile(t)
	for _, id := range []uint64{100604, 100873} {
		arg := &Msg{V: map[int][]any{varValueFieldInt64Value: {id}}}
		f := &Msg{V: map[int][]any{funcCallerFieldName: {"Invoke GetReplicationData"}, funcCallerFieldParams: {&Msg{}, arg}}}
		g := &Msg{V: map[int][]any{graphFieldFunctions: {f}}}
		err := checkReplicationGraph(processGeneration.Load(), g, map[uint64]string{100604: "ZombieStateComp._Owner"}, map[uint64]bool{100604: true})
		if id == 100604 && err != nil || id == 100873 && (err == nil || !strings.Contains(err.Error(), "100873")) {
			t.Fatalf("%d: %v", id, err)
		}
	}
}

func validateReplication(dir string) error {
	_, _, err := verifyReplication(processGeneration.Load(), dir, nil)
	return err
}

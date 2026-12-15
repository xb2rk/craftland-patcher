package wrapper

import (
	"craftland/internal/compwire"
	"craftland/internal/generation"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestColdSlot(t *testing.T) {
	root := t.TempDir()
	t.Setenv("FCC_FULL_COORDINATION", "1")
	if l, _, _ := fullSlot(root, "release"); l != nil {
		l.Release()
		t.Fatal("release must bypass")
	}
	l, _, failed := fullSlot(root, "preview")
	if failed || l == nil {
		t.Fatal("first cold slot")
	}
	defer l.Release()
	go func() { time.Sleep(140 * time.Millisecond); l.Release() }()
	other, wait, failed := fullSlot(root, "editor")
	if failed || other == nil {
		t.Fatal("failed handoff")
	}
	defer other.Release()
	if wait < 100*time.Millisecond {
		t.Fatal(wait)
	}
}
func TestPreflightGraphs(t *testing.T) {
	dir := t.TempDir()
	if preflightGraphs(dir, make([]string, 32), 32) != "all-graphs-modified" {
		t.Fatal("full graph batch")
	}
	if preflightGraphs(dir, []string{"gid"}, 3) != "missing-baseline-graph" {
		t.Fatal("missing")
	}
	if err := os.WriteFile(filepath.Join(dir, "gid"), []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	if preflightGraphs(dir, []string{"gid"}, 3) != "" {
		t.Fatal("ordinary edit")
	}
}
func TestBuiltinCallSignature(t *testing.T) {
	pinLegacyProfile(t)
	// The pinned legacy registry has no API harvest; declare the one
	// builtin this test exercises (Length returns builtin type 7).
	generation.ProcessGeneration.Load().Registry.APIs = map[string]generation.APIEntry{
		generation.APIKey(1050, "Length"): {ID: 1050, Name: "Length", Signatures: []generation.Declaration{{Name: "Length", Return: "Number"}}},
	}
	makeCall := func(id, ret uint64, name string) *compwire.Msg {
		return msgOf(map[int][]any{compwire.FuncCallerFieldType: {id}, compwire.FuncCallerFieldName: {name}, compwire.FuncCallerFieldReturnType: {ret}})
	}
	id, s := generation.BuiltinCall(generation.ProcessGeneration.Load(), makeCall(1050, 7, "Invoke Length"))
	if id != 1050 || s == "" {
		t.Fatal("missing built-in")
	}
	for _, c := range []*compwire.Msg{makeCall(100001, 7, "Invoke Length"), makeCall(1050, 100001, "Invoke Length"), makeCall(1050, 7, "User Length"), makeCall(1050, 7, "Invoke GetReplicationData")} {
		if k, _ := generation.BuiltinCall(generation.ProcessGeneration.Load(), c); k != 0 {
			t.Fatal("unsafe signature admitted")
		}
	}
	if _, s2 := generation.BuiltinCall(generation.ProcessGeneration.Load(), makeCall(1050, 8, "Invoke Length")); s2 == s {
		t.Fatal("return type ignored")
	}
}

package wrapper

import (
	"craftland/internal/compwire"
	"craftland/internal/generation"
	"craftland/internal/merge"
	"craftland/internal/pathutil"
	"craftland/internal/store"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestAccountReplay(t *testing.T) {
	prev := os.Getenv("FC_ACCOUNT_BEFORE")
	full := os.Getenv("FC_ACCOUNT_AFTER")
	if prev == "" || full == "" {
		t.Skip("requires adjacent PVZ snapshots")
	}
	rel := "Assets/Scripts/Systems/Account/Server_AccountManager.fcg"
	read := func(root string) *compwire.Msg {
		dir := filepath.Join(root, compiledDirName)
		g := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(generation.FindBlobKind(dir, rel, false))), "Graph")
		if g == nil {
			t.Fatal("missing graph")
		}
		s := map[string]int{}
		generation.ScanGraphIDs(generation.ProcessGeneration.Load(), g, nil, nil, nil, func(f *compwire.Msg) {
			if id, _ := compwire.MsgVar(f, compwire.FuncCallerFieldType); id == 1050 {
				s[compwire.MsgStr(f, compwire.FuncCallerFieldName)]++
			}
		})
		t.Log("1050", s)
		return g
	}
	read(prev)
	want := read(full)
	cwd := os.Getenv("FC_TEST_PROJECT")
	hashes, ok := fileHashes(cwd, []string{"Assets"})
	if !ok {
		t.Fatal("hashes")
	}
	load := func(root string) map[string]string {
		var m map[string]string
		if err := json.Unmarshal(pathutil.ReadFileBytes(filepath.Join(root, "hashes.json")), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	if !reflect.DeepEqual(hashes, load(full)) {
		a, b, c := merge.DiffHashes(hashes, load(full))
		t.Fatalf("inputs changed %v %v %v", a, b, c)
	}
	base := filepath.Join(t.TempDir(), "prev")
	if err := store.CopyTreeDir(prev, base); err != nil {
		t.Fatal(err)
	}
	merged, _, _, v, d := tryMergeServe(generation.ProcessGeneration.Load(), cwd, nil, map[string]bool{"-d": true, "-g": true}, filepath.Join(full, compiledDirName), filepath.Join(full, editorGenDirName), base, os.Getenv("FC_TEST_COMPILER"), load(prev), hashes)
	t.Log("merge verdict", v, "staged", d.Extra["stagedGraphs"], "stubSec", d.Extra["stubSec"])
	if v != merge.VerdictPass || d.Transformed != 1 {
		t.Fatal(v, d)
	}
	if err := validateReplication(merged); err != nil {
		t.Fatal(err)
	}
	got := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(generation.FindBlobKind(merged, rel, false))), "Graph")
	canon := func(g *compwire.Msg, dir string) string {
		return merge.CanonGraphStr(generation.ProcessGeneration.Load(), g, generation.BuildGenMaps(dir), generation.PropNameIndex(dir), generation.EventIndexByID(dir))
	}
	a, b := canon(got, merged), canon(want, filepath.Join(full, compiledDirName))
	if a != b {
		for i := 0; i < min(len(a), len(b)); i++ {
			if a[i] != b[i] {
				t.Fatalf("at %d got %s want %s", i, a[max(0, i-52):min(len(a), i+60)], b[max(0, i-52):min(len(b), i+60)])
			}
		}
		t.Fatal("account graph drift")
	}
}

package wrapper

import (
	"craftland/internal/compwire"
	"craftland/internal/generation"
	"craftland/internal/merge"
	"craftland/internal/pathutil"
	"craftland/internal/store"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestTeleportReplay(t *testing.T) {
	a, b := os.Getenv("FC_TP_BEFORE"), os.Getenv("FC_TP_AFTER")
	if a == "" || b == "" {
		t.Skip("requires two adjacent PVZ preview snapshots")
	}
	rel := "Assets/Scripts/Player/Server_PlayerTeleport.fcg"
	changed, add, del := merge.DiffHashes(loadHashes(b), loadHashes(a))
	if len(changed) != 1 || changed[0] != rel || len(add)+len(del) != 0 {
		t.Fatal(changed, add, del)
	}
	cwd := os.Getenv("FC_TP_PROJECT")
	ctx, err := generation.NewGeneration(os.Getenv("FC_TEST_COMPILER"), filepath.Join(a, editorGenDirName))
	if err != nil {
		t.Fatal(err)
	}
	if !generation.ProcessGeneration.CompareAndSwap(nil, ctx) {
		t.Fatal("active generation")
	}
	defer generation.ProcessGeneration.CompareAndSwap(ctx, nil)
	q := filepath.Join(b, compiledDirName)
	read := func(dir string) *compwire.Msg {
		return compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(generation.FindBlobKind(dir, rel, false))), "Graph")
	}
	want := read(q)
	if meta, ok := loadMeta(a); !ok || !compilerHashGateOK(meta, os.Getenv("FC_TEST_COMPILER")) {
		t.Fatal("compiler mismatch")
	}
	base := filepath.Join(t.TempDir(), "base")
	meta, _ := loadMeta(a)
	meta.Generation = nil
	meta.fullCompile = true
	if err := storeSnapshotOnce(base, meta, loadHashes(a), filepath.Join(a, compiledDirName), filepath.Join(a, editorGenDirName), nil, nil, merge.LoadContractNorm(a)); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(t.TempDir(), "project")
	if err := store.CopyTreeDir(cwd, project); err != nil {
		t.Fatal(err)
	}
	before, ok := fileHashes(project, []string{"Assets"})
	if !ok || !reflect.DeepEqual(before, loadHashes(a)) {
		t.Fatal("source mismatch")
	}
	path := filepath.Join(project, rel)
	src := string(pathutil.ReadFileBytes(path))
	anchor := "    var center Vector2 = GridMath.GetGardenCenterPosition(gardenIndex)"
	if strings.Count(src, anchor) < 1 {
		t.Fatal("anchor")
	}
	src = strings.Replace(src, anchor, "    LogInfo(\"Something is going on with the garden index: \" + gardenIndex)\n\n"+anchor, 1)
	src = strings.Replace(src, "_TELEPORT_COOLDOWN_MS int = 3000", "_TELEPORT_COOLDOWN_MS int = 5000", 1)
	if err := os.WriteFile(path, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	after, ok := fileHashes(project, []string{"Assets"})
	if !ok {
		t.Fatal("hash")
	}
	t.Log("exact source", reflect.DeepEqual(after, loadHashes(b)))
	merged, _, _, v, d := tryMergeServe(generation.ProcessGeneration.Load(), project, nil, map[string]bool{"-g": true, "-d": true}, q, filepath.Join(project, "Temp/UGCLanguage/editorGen"), base, os.Getenv("FC_TEST_COMPILER"), before, after)
	t.Log(v, d.BodyGroupVerified, d.Extra["stagedGraphs"], d.Extra["stubSec"])
	if v != merge.VerdictPass || merged == "" {
		t.Fatal(v, d.Fields())
	}
	if err := validateReplication(merged); err != nil {
		t.Fatal(err)
	}
	canon := func(g *compwire.Msg, dir string) string {
		return merge.CanonGraphStr(generation.ProcessGeneration.Load(), g, generation.BuildGenMaps(dir), generation.PropNameIndex(dir), generation.EventIndexByID(dir))
	}
	if canon(read(merged), merged) != canon(want, q) {
		x, y := canon(read(merged), merged), canon(want, q)
		for i := 0; i < min(len(x), len(y)); i++ {
			if x[i] != y[i] {
				t.Fatalf("%q vs %q", x[max(0, i-46):min(len(x), i+86)], y[max(0, i-46):min(len(y), i+86)])
			}
		}
		t.Fatal("drift")
	}
}

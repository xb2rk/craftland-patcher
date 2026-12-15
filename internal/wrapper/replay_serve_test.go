package wrapper

import (
	"craftland/internal/generation"
	"craftland/internal/merge"
	"craftland/internal/pathutil"
	"craftland/internal/store"
	"encoding/json"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Exercise the wrapper entry path after the editor regenerates resource
// IDs, including publication, the snapshot seal and a subsequent HIT.
func replayRegeneratedServe(t *testing.T, cwd, editorGen, compiler, baseline, full string, hashes map[string]string) {
	t.Helper()
	t.Setenv("FCC_BUILD_KIND", "preview")
	t.Setenv("FCC_ADAPTIVE", "0")
	t.Setenv(envStubServe, "1")
	cache := t.TempDir()
	base := filepath.Join(cache, filepath.Base(baseline))
	if err := store.CopyTreeDir(baseline, base); err != nil {
		t.Fatal(err)
	}
	baseMeta, ok := loadMeta(base)
	if !ok || baseMeta.Generation == nil {
		t.Fatal("missing baseline")
	}
	inv := Invocation{
		Args: []string{"-i", "Assets", "-g"}, InDirs: []string{"Assets"},
		Cwd: cwd, OutAbs: filepath.Join(t.TempDir(), compiledDirName), EgenAbs: editorGen,
		CacheRoot: cache, RealExe: compiler, CompilerExe: compiler,
	}
	resourceID := func(dir string) uint64 {
		for id, name := range generation.ResourceKeyIDs(dir) {
			if name == "EResKeyPrefab" {
				return id
			}
		}
		t.Fatalf("missing EResKeyPrefab in %s", dir)
		return 0
	}
	prevID := resourceID(filepath.Join(base, editorGenDirName))
	regenID := resourceID(editorGen)
	if regenID == prevID {
		t.Fatal("fixture did not regenerate EResKeyPrefab")
	}
	t.Logf("EResKeyPrefab changed %d -> %d before incremental build", prevID, regenID)
	runner := &fakeRunner{captureCode: 91, directCode: 92}
	run := func(wantPath, wantVerdict string) ShadowV2Record {
		t.Helper()
		before := launches.Load()
		exit := runCanonical(inv, modeServe, runner, io.Discard, io.Discard)
		log, _ := os.ReadFile(filepath.Join(cache, shadowV2LogName))
		lines := strings.Split(strings.TrimSpace(string(log)), "\n")
		var rec ShadowV2Record
		err := json.Unmarshal([]byte(lines[len(lines)-1]), &rec)
		if exit != 0 || err != nil || rec.Path != wantPath || rec.Verdict != wantVerdict || runner.captureCalls != 0 || runner.directCalls != 0 {
			t.Fatalf("expected %s/%s, got exit=%d record=%+v log=%s", wantPath, wantVerdict, exit, rec, pathutil.ReadFileBytes(filepath.Join(cache, shadowLogName)))
		}
		if wantPath == "hit" && launches.Load() != before {
			t.Fatal("HIT launched the compiler")
		}
		return rec
	}
	rec := run("merge", merge.VerdictPass)
	snap := snapshotPath(cache, rec.Key)
	m, ok := loadMeta(snap)
	if !ok || m.Generation == nil || m.Generation.Parent != baseMeta.Generation.ID || !compatibleSnapshot(snap, m) {
		t.Fatal("incremental snapshot was not sealed against its parent")
	}
	assertPair := func() {
		t.Helper()
		if liveID, cachedID := resourceID(editorGen), resourceID(filepath.Join(snap, editorGenDirName)); liveID != prevID || cachedID != prevID {
			t.Fatalf("EditorGen bindings differ: live=%d cache=%d expected=%d", liveID, cachedID, prevID)
		}
		if err := generation.ValidateGenerationBindings(inv.OutAbs, editorGen, generation.ProcessGeneration.Load()); err != nil {
			t.Fatal(err)
		}
		manifest, err := generation.LoadManifest(filepath.Join(inv.OutAbs, scriptManifestName))
		if err != nil {
			t.Fatal(err)
		}
		for gid, rel := range generation.GraphID2Path(manifest) {
			if strings.HasSuffix(rel, "/Server_PlayerTeleport.fcg") {
				row, _ := generation.ManifestSD(manifest)[gid].(map[string]any)
				for _, field := range []string{"ComponentItems", "EnumItems"} {
					ids, _ := row[field].([]any)
					if !slices.Contains(ids, any(float64(prevID))) || slices.Contains(ids, any(float64(regenID))) {
						t.Fatalf("PlayerTeleport %s does not bind the served resource key: %v", field, ids)
					}
				}
				return
			}
		}
		t.Fatal("missing PlayerTeleport graph")
	}
	assertPair()
	fullSymbol := filepath.Join(filepath.Dir(full), "Temp", "UGCLanguage", editorGenDirName)
	replayCompareWithSymbols(t, inv.OutAbs, editorGen, full, fullSymbol)
	current, ok := fileHashes(cwd, []string{"Assets"})
	if !ok || !maps.Equal(current, hashes) {
		t.Fatal("compile changed source inputs")
	}
	oldReg := generation.RegistrationIDOf(editorGen)
	before, err := graphSeal(rec.Key, inv.OutAbs, editorGen)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a new editor regeneration before the unchanged source runs.
	mutateRegeneratedSymbol(t, filepath.Join(editorGen, editorGenSymbolName))
	hit := run("hit", verdictHit)
	assertPair()
	if !hit.RegTokenRestored {
		t.Fatal("HIT did not restore the snapshot generation")
	}
	// Rebinding may update the registration suffix. Undo only that
	// change in scratch copies and compare the entire served pair.
	rebound := t.TempDir()
	newReg := generation.RegistrationIDOf(editorGen)
	var undo *store.CopyRemap
	if oldReg != "" && newReg != "" && oldReg != newReg {
		undo = &store.CopyRemap{OldID: newReg, NewID: oldReg}
	}
	outCopy, symbolCopy := filepath.Join(rebound, compiledDirName), filepath.Join(rebound, editorGenDirName)
	if err := store.CopyTreeWithRemap(inv.OutAbs, outCopy, undo); err != nil {
		t.Fatal(err)
	}
	if err := store.CopyTreeWithRemap(editorGen, symbolCopy, undo); err != nil {
		t.Fatal(err)
	}
	if after, err := graphSeal(rec.Key, outCopy, symbolCopy); err != nil || after != before {
		t.Fatal("HIT changed output beyond the registration suffix", err)
	}
	t.Log("production merge and rebind HIT kept manifest and EditorGen paired")
}

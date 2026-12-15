package wrapper

import (
	"craftland/internal/generation"
	"craftland/internal/merge"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Merge pre-gate tests (design 2.2 P-MERGE-PRE): fabricated prev
// snapshots + hash maps exercise tryMergeServe's terminal verdicts
// before any isolated compile runs. The PASS path needs a real
// isolated compile and is covered end-to-end in
// merge_staging_test.go (fake compiler binary).

type mergeFixture struct {
	cwd         string
	cacheRoot   string
	prevDir     string
	egenAbs     string
	realExe     string
	prevHashes  map[string]string
	contractRel string
}

func baseMergeFixture(t *testing.T) *mergeFixture {
	t.Helper()
	cwd := t.TempDir()
	writeTestFile(t, filepath.Join(cwd, "Assets", "Scripts", "A.fcg"), "graph A {\n  x = 1\n}\n")
	writeTestFile(t, filepath.Join(cwd, "Assets", "Scripts", "B.fcg"), "graph B {\n  y = 2\n}\n")
	writeTestFile(t, filepath.Join(cwd, "Assets", "Contracts", "K.fcc"), "contract K {\n  int x = 1\n}\n")
	writeTestFile(t, filepath.Join(cwd, "Assets", "Prefabs", "P.prefab"), "prefab\n")
	egenAbs := filepath.Join(cwd, "Temp", "UGCLanguage", "editorGen")
	makeGoodEgen(t, egenAbs, "AAA111")
	realExe := filepath.Join(t.TempDir(), realExePrimaryName)
	writeTestFile(t, realExe, "fake-compiler-binary")

	hashes, complete := fileHashes(cwd, []string{"Assets"})
	if !complete {
		t.Fatal("fixture hashing incomplete")
	}
	cacheRoot := t.TempDir()
	prevDir := filepath.Join(cacheRoot, "prevkey123456")
	manifest := map[string]any{
		"GraphID2Path": map[string]any{
			"gidA0001": "./Assets/Scripts/A.fcg",
			"gidB0001": "./Assets/Scripts/B.fcg",
		},
		"ScriptDepend": map[string]any{
			"gidA0001": map[string]any{"Scripts": []any{"gidB0001"}},
			"gidB0001": map[string]any{"Scripts": []any{}},
		},
	}
	mb, _ := json.Marshal(manifest)
	writeTestFile(t, filepath.Join(prevDir, compiledDirName, scriptManifestName), string(mb))
	meta := Meta{
		Key: "prevkey1234567890", Cwd: cwd, Time: "2026-01-01T00:00:00Z", Exit: 0,
		RegHash:         generation.RegFingerprint(cwd, egenAbs),
		CompilerHash:    generation.CompilerHashOf(realExe),
		GenerationToken: generation.GenerationTokenOfEgen(egenAbs),
	}
	b, _ := json.MarshalIndent(meta, "", "  ")
	writeTestFile(t, filepath.Join(prevDir, snapshotMetaName), string(b))
	hb, _ := json.Marshal(hashes)
	writeTestFile(t, filepath.Join(prevDir, snapshotHashesName), string(hb))
	cb, _ := json.Marshal(merge.NormalizedContractHashes(cwd))
	writeTestFile(t, filepath.Join(prevDir, contractsNormalizedName), string(cb))
	return &mergeFixture{
		cwd: cwd, cacheRoot: cacheRoot, prevDir: prevDir, egenAbs: egenAbs,
		realExe: realExe, prevHashes: hashes, contractRel: "Assets/Contracts/K.fcc",
	}
}

func (f *mergeFixture) rewriteMeta(t *testing.T, mutate func(*Meta)) {
	t.Helper()
	m, ok := loadMeta(f.prevDir)
	if !ok {
		t.Fatal("prev meta missing")
	}
	mutate(&m)
	b, _ := json.MarshalIndent(m, "", "  ")
	writeTestFile(t, filepath.Join(f.prevDir, snapshotMetaName), string(b))
}

func (f *mergeFixture) tryMerge(t *testing.T, prevHashes, curHashes map[string]string, hasFlags map[string]bool) (string, *generation.Detail) {
	t.Helper()
	mergedDir, _, _, verdict, detail := tryMergeServe(generation.ProcessGeneration.Load(), f.cwd, map[string]string{}, hasFlags,
		filepath.Join(f.cwd, "compiled"), f.egenAbs, f.prevDir, f.realExe, prevHashes, curHashes)
	if mergedDir != "" {
		t.Fatalf("pre-gate fallback must not produce a merged dir (leaked %s)", mergedDir)
	}
	return verdict, detail
}

func copyHashes(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func TestTryMergeServePreGates(t *testing.T) {
	cases := []struct {
		name    string
		setup   func(t *testing.T, f *mergeFixture) (prevHashes, curHashes map[string]string, hasFlags map[string]bool)
		want    string
		wantKey string // detail field that must be present with this value (optional)
	}{
		{
			name: "compiler changed",
			setup: func(t *testing.T, f *mergeFixture) (map[string]string, map[string]string, map[string]bool) {
				f.rewriteMeta(t, func(m *Meta) { m.CompilerHash = "deadbeef" })
				return f.prevHashes, f.prevHashes, nil
			},
			want: verdictFallbackCompilerChanged,
		},
		{
			name: "registration changed",
			setup: func(t *testing.T, f *mergeFixture) (map[string]string, map[string]string, map[string]bool) {
				f.rewriteMeta(t, func(m *Meta) { m.RegHash = "badbad" })
				return f.prevHashes, f.prevHashes, nil
			},
			want: merge.VerdictFallbackRegistrationChanged,
		},
		{
			name: "deleted file",
			setup: func(t *testing.T, f *mergeFixture) (map[string]string, map[string]string, map[string]bool) {
				prev := copyHashes(f.prevHashes)
				prev["Assets/Scripts/Gone.fcg"] = "old"
				return prev, f.prevHashes, nil
			},
			want: verdictFallbackAddedDeleted,
		},
		{
			name: "no change",
			setup: func(t *testing.T, f *mergeFixture) (map[string]string, map[string]string, map[string]bool) {
				return f.prevHashes, f.prevHashes, nil
			},
			want: verdictFallbackNoChange,
		},
		{
			name: "added contract file",
			setup: func(t *testing.T, f *mergeFixture) (map[string]string, map[string]string, map[string]bool) {
				cur := copyHashes(f.prevHashes)
				cur["Assets/New.fcc"] = "h1"
				return f.prevHashes, cur, nil
			},
			want: verdictFallbackAddedContract,
		},
		{
			name: "contract-or-delete modified kind",
			setup: func(t *testing.T, f *mergeFixture) (map[string]string, map[string]string, map[string]bool) {
				prev := copyHashes(f.prevHashes)
				prev["Assets/Notes.txt"] = "old"
				cur := copyHashes(f.prevHashes)
				cur["Assets/Notes.txt"] = "new"
				return prev, cur, nil
			},
			want: verdictFallbackContractOrDelete,
		},
		{
			name: "assembly changed (real contract edit)",
			setup: func(t *testing.T, f *mergeFixture) (map[string]string, map[string]string, map[string]bool) {
				writeTestFile(t, filepath.Join(f.cwd, filepath.FromSlash(f.contractRel)), "contract K {\n  int x = 2\n}\n")
				cur, complete := fileHashes(f.cwd, []string{"Assets"})
				if !complete {
					t.Fatal("rehash incomplete")
				}
				return f.prevHashes, cur, nil
			},
			want:    merge.VerdictFallbackAssemblyChanged,
			wantKey: "Assets/Contracts/K.fcc",
		},
		{
			name: "comment-only contract edit requires cached compiler streams",
			setup: func(t *testing.T, f *mergeFixture) (map[string]string, map[string]string, map[string]bool) {
				writeTestFile(t, filepath.Join(f.cwd, filepath.FromSlash(f.contractRel)), "contract K {\n  int x = 1\n}\n// hello\n")
				cur, complete := fileHashes(f.cwd, []string{"Assets"})
				if !complete {
					t.Fatal("rehash incomplete")
				}
				return f.prevHashes, cur, nil
			},
			// No compiler streams were installed in this fixture.
			want: merge.VerdictFallbackMergeCopy,
		},
		{
			name: "special mode -m",
			setup: func(t *testing.T, f *mergeFixture) (map[string]string, map[string]string, map[string]bool) {
				writeTestFile(t, filepath.Join(f.cwd, "Assets", "Scripts", "A.fcg"), "graph A {\n  x = 99\n}\n")
				cur, complete := fileHashes(f.cwd, []string{"Assets"})
				if !complete {
					t.Fatal("rehash incomplete")
				}
				return f.prevHashes, cur, map[string]bool{"-m": true}
			},
			want: verdictFallbackSpecialMode,
		},
		{
			name: "prev manifest unloadable",
			setup: func(t *testing.T, f *mergeFixture) (map[string]string, map[string]string, map[string]bool) {
				if err := os.Remove(filepath.Join(f.prevDir, compiledDirName, scriptManifestName)); err != nil {
					t.Fatal(err)
				}
				writeTestFile(t, filepath.Join(f.cwd, "Assets", "Scripts", "A.fcg"), "graph A {\n  x = 99\n}\n")
				cur, complete := fileHashes(f.cwd, []string{"Assets"})
				if !complete {
					t.Fatal("rehash incomplete")
				}
				return f.prevHashes, cur, nil
			},
			want: verdictFallbackManifestLoad,
		},
		{
			name: "changed not in prev manifest",
			setup: func(t *testing.T, f *mergeFixture) (map[string]string, map[string]string, map[string]bool) {
				prev := copyHashes(f.prevHashes)
				prev["Assets/Scripts/C.fcg"] = "old"
				cur := copyHashes(f.prevHashes)
				cur["Assets/Scripts/C.fcg"] = "new"
				return prev, cur, nil
			},
			want: verdictFallbackChangedNotInPrevManifest,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := baseMergeFixture(t)
			prevHashes, curHashes, hasFlags := tc.setup(t, f)
			verdict, detail := f.tryMerge(t, prevHashes, curHashes, hasFlags)
			if verdict != tc.want {
				t.Fatalf("verdict = %q, want %q (detail=%v)", verdict, tc.want, detail)
			}
			if _, ok := detail.Extra["changed"]; !ok {
				t.Fatalf("detail must carry changed list: %v", detail.Fields())
			}
			if _, ok := detail.Extra["added"]; !ok {
				t.Fatalf("detail must carry added list: %v", detail.Fields())
			}
			if tc.wantKey != "" && detail.ExtraString("contractFile") != tc.wantKey {
				t.Fatalf("detail contractFile = %v, want %q", detail.ExtraString("contractFile"), tc.wantKey)
			}
		})
	}
}

func TestDiffHashes(t *testing.T) {
	modified, added, deleted := merge.DiffHashes(
		map[string]string{"a": "1", "b": "2", "c": "3"},
		map[string]string{"a": "1", "b": "9", "d": "4"})
	if len(modified) != 1 || modified[0] != "b" {
		t.Fatalf("modified = %v, want [b]", modified)
	}
	if len(added) != 1 || added[0] != "c" {
		t.Fatalf("added = %v, want [c]", added)
	}
	if len(deleted) != 1 || deleted[0] != "d" {
		t.Fatalf("deleted = %v, want [d]", deleted)
	}
}

func TestNormalizedContractHashGates(t *testing.T) {
	cwd := t.TempDir()
	rel := "Assets/Contracts/K.fcc"
	path := filepath.Join(cwd, filepath.FromSlash(rel))
	writeTestFile(t, path, "contract K {\n  int x = 1\n}\n")
	h1 := merge.NormalizedContractHash(cwd, rel)
	if h1 == "" {
		t.Fatal("hash of readable contract must be non-empty")
	}
	// Comment-only + whitespace-only edits hash identically (P7 pass).
	writeTestFile(t, path, "contract   K { int x = 1 } // trailing\n/* block */\n")
	if h2 := merge.NormalizedContractHash(cwd, rel); h2 != h1 {
		t.Fatalf("comment/whitespace edit must keep normalized hash: %q vs %q", h2, h1)
	}
	// A real token edit changes the hash (P7 fail).
	writeTestFile(t, path, "contract K {\n  int x = 2\n}\n")
	if h3 := merge.NormalizedContractHash(cwd, rel); h3 == h1 || h3 == "" {
		t.Fatalf("real edit must change normalized hash: %q vs %q", h3, h1)
	}
	if got := merge.NormalizedContractHash(cwd, "Assets/Contracts/Missing.fcc"); got != "" {
		t.Fatalf("missing contract hash = %q, want empty (treated as changed)", got)
	}
}

func TestLoadContractNorm(t *testing.T) {
	f := baseMergeFixture(t)
	m := merge.LoadContractNorm(f.prevDir)
	want := merge.NormalizedContractHash(f.cwd, f.contractRel)
	if m[f.contractRel] != want {
		t.Fatalf("merge.LoadContractNorm[%s] = %q, want %q (map=%v)", f.contractRel, m[f.contractRel], want, m)
	}
	if got := merge.LoadContractNorm(filepath.Join(t.TempDir(), "absent")); len(got) != 0 {
		t.Fatalf("absent contracts-normalized must load empty, got %v", got)
	}
}

func TestMergeEligibilityTable(t *testing.T) {
	setup := func(t *testing.T) (Invocation, *GateInput, string, string) {
		t.Helper()
		cwd := t.TempDir()
		exeDir := t.TempDir()
		writeTestFile(t, filepath.Join(exeDir, realExePrimaryName), "fake-compiler-binary")
		writeTestFile(t, filepath.Join(cwd, "Assets", "A.prefab"), "prefab")
		egenAbs := filepath.Join(cwd, "Temp", "UGCLanguage", "editorGen")
		makeGoodEgen(t, egenAbs, "AAA111")
		inv := discover(canonicalArgs(), cwd, exeDir)
		inv.CacheRoot = t.TempDir()
		prevDir := filepath.Join(inv.CacheRoot, "prevkey123456")
		makeGoodEgen(t, filepath.Join(prevDir, editorGenDirName), "AAA111")
		meta := Meta{Key: "prevkey1234567890", Cwd: cwd, Time: "2026-01-01T00:00:00Z",
			RegHash: generation.RegFingerprint(cwd, egenAbs), GenerationToken: generation.GenerationTokenOfEgen(egenAbs)}
		b, _ := json.MarshalIndent(meta, "", "  ")
		writeTestFile(t, filepath.Join(prevDir, snapshotMetaName), string(b))
		in := &GateInput{Cwd: cwd, EgenAbs: egenAbs}
		return inv, in, prevDir, egenAbs
	}
	cases := []struct {
		name    string
		mutate  func(t *testing.T, inv *Invocation, in *GateInput, prevDir, egenAbs string) (hasPrev, bad bool)
		wantOK  bool
		wantWhy string
	}{
		{
			name: "eligible",
			mutate: func(t *testing.T, inv *Invocation, in *GateInput, prevDir, egenAbs string) (bool, bool) {
				return true, false
			},
			wantOK: true,
		},
		{
			name: "no prev",
			mutate: func(t *testing.T, inv *Invocation, in *GateInput, prevDir, egenAbs string) (bool, bool) {
				return false, false
			},
			wantWhy: "merge:no-prev",
		},
		{
			// Flag-only bad (files identical good): the snapshot
			// generation path is eligible — compile runs against the
			// preserved copy, so live badness alone no longer blocks.
			name: "current bad cured via snapshot generation",
			mutate: func(t *testing.T, inv *Invocation, in *GateInput, prevDir, egenAbs string) (bool, bool) {
				return true, true
			},
			wantOK: true,
		},
		{
			// Live symbol genuinely bad AND core-diverged from the
			// snapshot: no snapshot path, live badness blocks.
			name: "current bad core diverged",
			mutate: func(t *testing.T, inv *Invocation, in *GateInput, prevDir, egenAbs string) (bool, bool) {
				writeTestFile(t, filepath.Join(egenAbs, editorGenSymbolName),
					`{"NameSpace":{"Name":"NS","ID":0},"FileSpaces":[{"Path":"EditorGenLib.fcc","Symbol":{"Enums":[{"ID":7,"Name":"EResThings","Items":[{"Name":"a","Value":""}]}]}}]}`+"\n")
				return true, true
			},
			wantWhy: "merge:symbol-bad-current",
		},
		{
			name: "prev bad",
			mutate: func(t *testing.T, inv *Invocation, in *GateInput, prevDir, egenAbs string) (bool, bool) {
				writeTestFile(t, filepath.Join(prevDir, editorGenDirName, editorGenSymbolName), badSymbolJSON())
				return true, false
			},
			wantWhy: "merge:symbol-bad-prev",
		},
		{
			// Snapshot egen stream set diverges from live: the
			// snapshot-generation compile path makes the live
			// fingerprint comparison moot (iso runs against the
			// preserved copy), so this is eligible now.
			name: "egen fingerprint mismatch cured via snapshot",
			mutate: func(t *testing.T, inv *Invocation, in *GateInput, prevDir, egenAbs string) (bool, bool) {
				writeTestFile(t, filepath.Join(prevDir, editorGenDirName, "extra.fcc"), "other generation")
				return true, false
			},
			wantOK: true,
		},
		{
			// Snapshot path unavailable (snapshot symbol stable
			// diverged from meta) AND fingerprint mismatch: the
			// live path still blocks at egen-fingerprint.
			name: "egen fingerprint mismatch live path",
			mutate: func(t *testing.T, inv *Invocation, in *GateInput, prevDir, egenAbs string) (bool, bool) {
				writeTestFile(t, filepath.Join(prevDir, editorGenDirName, "extra.fcc"), "other generation")
				writeTestFile(t, filepath.Join(prevDir, editorGenDirName, editorGenSymbolName),
					`{"NameSpace":{"Name":"NS","ID":0},"FileSpaces":[{"Path":"EditorGenLib.fcc","Symbol":{"Components":[{"ID":14,"Name":"OtherComp","Props":[]}]}}]}`+"\n")
				return true, false
			},
			wantWhy: "merge:egen-fingerprint",
		},
		{
			name: "reggate mismatch",
			mutate: func(t *testing.T, inv *Invocation, in *GateInput, prevDir, egenAbs string) (bool, bool) {
				m, _ := loadMeta(prevDir)
				m.RegHash = "badbad"
				b, _ := json.MarshalIndent(m, "", "  ")
				writeTestFile(t, filepath.Join(prevDir, snapshotMetaName), string(b))
				return true, false
			},
			wantWhy: "merge:reggate",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv, in, prevDir, egenAbs := setup(t)
			hasPrev, bad := tc.mutate(t, &inv, in, prevDir, egenAbs)
			reason, ok := mergeEligibility(inv, in, prevDir, hasPrev, bad)
			if ok != tc.wantOK || reason != tc.wantWhy {
				t.Fatalf("mergeEligibility = (%q, %v), want (%q, %v)", reason, ok, tc.wantWhy, tc.wantOK)
			}
		})
	}
}

func TestRunServeMergeEligibilityBadPrev(t *testing.T) {
	f := baseRunFixture(t, false)
	// Previous snapshot of this project whose stored symbol is bad:
	// merge must be ineligible (merge:symbol-bad-prev) with NO
	// merge fallback record (eligibility failures only accumulate a
	// gate reason, v1), then a full compile stores the new key.
	prevKey := "prevkeyprevkey12"
	prevDir := filepath.Join(f.inv.CacheRoot, prevKey)
	writeTestFile(t, filepath.Join(prevDir, compiledDirName, scriptManifestName), "{}")
	writeTestFile(t, filepath.Join(prevDir, editorGenDirName, editorGenSymbolName), badSymbolJSON())
	meta := Meta{Key: prevKey, Cwd: f.inv.Cwd, Time: "2026-01-02T00:00:00Z", Exit: 0}
	b, _ := json.MarshalIndent(meta, "", "  ")
	writeTestFile(t, filepath.Join(prevDir, snapshotMetaName), string(b))

	fr := &fakeRunner{captureCode: 0}
	var out, errb strings.Builder
	code := runCanonical(f.inv, modeServe, fr, &out, &errb)
	if code != 0 || fr.captureCalls != 1 {
		t.Fatalf("code=%d calls=%+v, want one full compile", code, fr)
	}
	v1 := readJSONLines(t, filepath.Join(f.inv.CacheRoot, shadowLogName))
	foundBlocked := false
	for _, r := range v1 {
		if v, _ := r["verdict"].(string); strings.HasPrefix(v, "fallback-") {
			t.Fatalf("eligibility failure must not log a merge fallback record: %v", r)
		}
		if r["verdict"] == verdictGateBlocked {
			foundBlocked = true
			want := "hit:no-snapshot-for-key,merge:symbol-bad-prev"
			if r["reasons"] != want {
				t.Fatalf("gate-blocked reasons = %v, want %q", r["reasons"], want)
			}
		}
	}
	if !foundBlocked {
		t.Fatalf("v1 trail must carry gate-blocked: %v", v1)
	}
	recs := readJSONLines(t, filepath.Join(f.inv.CacheRoot, shadowV2LogName))
	if len(recs) != 1 || recs[0]["verdict"] != verdictGateBlocked {
		t.Fatalf("shadow-v2 = %v, want one gate-blocked", recs)
	}
	reasons, _ := recs[0]["reasons"].([]any)
	if len(reasons) != 2 || reasons[0] != "hit:no-snapshot-for-key" || reasons[1] != "merge:symbol-bad-prev" {
		t.Fatalf("shadow-v2 reasons = %v", reasons)
	}
	// Full-path store now writes contracts-normalized.json (merge input).
	if _, err := os.Stat(filepath.Join(f.inv.CacheRoot, contractsNormalizedName)); err == nil {
		t.Fatal("contracts file must live inside the snapshot dir, not the cache root")
	}
	if _, err := os.Stat(filepath.Join(snapshotPath(f.inv.CacheRoot, f.key), contractsNormalizedName)); err != nil {
		t.Fatalf("full store must write contracts-normalized.json: %v", err)
	}
}

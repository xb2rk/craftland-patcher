package wrapper

import (
	"craftland/internal/generation"
	"craftland/internal/merge"
	"craftland/internal/store"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type replayCase struct {
	Project, Name, Route, File, Before, After string
	Extra                                     []struct{ Before, After string }
	// RegenSymbol simulates an editor symbol regeneration between the
	// baseline snapshot and the edit: volatile EResKey IDs and the Res
	// graph ID change, names and UIDSeed do not (observed live on PVZ
	// 2026-12-15, fallback-manifest-items-changed).
	RegenSymbol bool
}

func TestReplayCorpus(t *testing.T) {
	b, err := os.ReadFile("testdata/replay.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []replayCase
	if err = json.Unmarshal(b, &cases); err != nil || len(cases) == 0 {
		t.Fatal("invalid replay corpus", err)
	}
	for _, tc := range cases {
		if tc.Name == "" || !filepath.IsLocal(tc.File) || tc.Before == tc.After || (tc.Project != "pvz" && tc.Project != "dig") || (tc.Route != "merge" && tc.Route != "graph-only") || (tc.RegenSymbol && tc.Route != "merge") {
			t.Fatal(tc)
		}
	}
	for _, project := range []string{"pvz", "dig"} {
		t.Run(project, func(t *testing.T) {
			key := "FC_TEST_PROJECT"
			if project == "dig" {
				key = "FC_GRAPH_PROJECT"
			}
			source := os.Getenv(key)
			if source == "" {
				t.Skip("set " + key)
			}
			compiler := os.Getenv("FC_TEST_COMPILER")
			if compiler == "" {
				t.Fatal("set FC_TEST_COMPILER")
			}
			a := compileEditedCopy(t, source, func(copyDir string) {
				if project != "pvz" || os.Getenv("FC_TEST_PVZ_EDITORGEN") == "" {
					return
				}
				saved := os.Getenv("FC_TEST_PVZ_EDITORGEN")
				live := filepath.Join(copyDir, "Temp/UGCLanguage/editorGen")
				from, err := generation.ReadIdentity(live)
				to, err2 := generation.ReadIdentity(saved)
				liveCore, liveOK := generation.SymbolCoreOfEgen(live)
				savedCore, savedOK := generation.SymbolCoreOfEgen(saved)
				if err != nil || err2 != nil || from.Seed != to.Seed || !liveOK || !savedOK || liveCore != savedCore || symbolBad(saved) {
					t.Fatal("saved EditorGen does not match the fixture")
				}
				if err := restoreEgen(saved, live); err != nil {
					t.Fatal(err)
				}
				t.Log("using complete saved EditorGen")
			})
			clean := filepath.Join(a, compiledDirName)
			eg := filepath.Join(a, "Temp/UGCLanguage/editorGen")
			ctx, err := generation.NewGeneration(compiler, eg)
			if err != nil {
				t.Fatal(err)
			}
			if !generation.ProcessGeneration.CompareAndSwap(nil, ctx) {
				t.Fatal("generation already active")
			}
			defer generation.ProcessGeneration.CompareAndSwap(ctx, nil)
			t.Log("profile", ctx.ProfileHash, "registry", ctx.RegistryHash, "seed", ctx.Symbol.Seed, "types", len(ctx.Registry.Types), "apis", len(ctx.Registry.APIs))
			hashes := func(t *testing.T, p string) map[string]string {
				h, ok := fileHashes(p, []string{"Assets"})
				if !ok || len(h) == 0 {
					t.Fatal("incomplete inputs")
				}
				return h
			}
			digest := func(t *testing.T, p string) string {
				h, err := generation.HashFileHex(p)
				if err != nil {
					t.Fatal(err)
				}
				return h
			}
			before := hashes(t, a)
			t.Log("compiler", generation.CompilerHashOf(compiler), "inputs", len(before), "symbol", digest(t, filepath.Join(eg, editorGenSymbolName)))
			checkFull := func(t *testing.T, want map[string]string) string {
				b := compileProjectCopy(t, a)
				if !reflect.DeepEqual(hashes(t, b), want) || digest(t, filepath.Join(eg, editorGenSymbolName)) != digest(t, filepath.Join(b, "Temp/UGCLanguage/editorGen", editorGenSymbolName)) {
					t.Fatal("fixture changed")
				}
				return filepath.Join(b, compiledDirName)
			}
			t.Run("full-full", func(t *testing.T) { replayCompare(t, clean, checkFull(t, before)) })
			t.Run("negative", func(t *testing.T) { replayMutations(t, clean) })
			cache := t.TempDir()
			snapshot := func(t *testing.T, dir string, h map[string]string, parent string) string {
				k := generation.ComputeKey(a, []string{"-i", "Assets", "-g"}, h)
				k = ctx.Input(k)
				prev := compactPath(cache, k)
				m := Meta{Key: k, Cwd: a, fullCompile: dir == clean || graphOnlyOutput(dir, h), RegHash: generation.RegFingerprint(a, eg), CompilerHash: generation.CompilerHashOf(compiler), GenerationToken: generation.GenerationTokenOfEgen(eg)}
				m.parent = parent
				if err := storeSnapshotOnce(prev, m, h, dir, eg, nil, nil, merge.NormalizedContractHashes(a)); err != nil {
					t.Fatal(err)
				}
				meta, ok := loadMeta(snapshotPath(cache, k))
				if !ok || meta.ArchiveSHA == "" || !compatibleSnapshot(prev, meta) || meta.Generation.Parent != m.parent {
					t.Fatal("cache lookup failed")
				}
				live, out := t.TempDir(), t.TempDir()
				if err := store.CopyTreeDir(eg, live); err != nil {
					t.Fatal(err)
				}
				if result := serveHitDirs(prev, out, live, meta, io.Discard, io.Discard); !result.Served {
					t.Fatal(result.Reasons)
				}
				seal, err := graphSeal(k, dir, eg)
				if err != nil {
					t.Fatal(err)
				}
				got, err := graphSeal(k, out, live)
				if err != nil || got != seal {
					t.Fatal("restore changed bytes", err)
				}
				t.Log("exact HIT", len(h), k[:12])
				return prev
			}
			base := snapshot(t, clean, before, "")
			for _, tc := range cases {
				if tc.Project != project {
					continue
				}
				t.Run(tc.Name, func(t *testing.T) {
					path := filepath.Join(a, tc.File)
					src, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					defer func() {
						if err := os.WriteFile(path, src, 0644); err != nil {
							t.Error(err)
						}
					}()
					edited := string(src) + tc.After
					if tc.Before != "" {
						if strings.Count(string(src), tc.Before) != 1 {
							t.Fatal("ambiguous fixture anchor", tc.File)
						}
						edited = strings.Replace(string(src), tc.Before, tc.After, 1)
					}
					for _, op := range tc.Extra {
						if op.Before == "" || strings.Count(edited, op.Before) != 1 {
							t.Fatal("ambiguous extra edit", tc.File)
						}
						edited = strings.Replace(edited, op.Before, op.After, 1)
					}
					if tc.RegenSymbol {
						symbolPath := filepath.Join(eg, editorGenSymbolName)
						origSymbol, err := os.ReadFile(symbolPath)
						if err != nil {
							t.Fatal(err)
						}
						defer func() {
							if err := os.WriteFile(symbolPath, origSymbol, 0644); err != nil {
								t.Error(err)
							}
						}()
						mutateRegeneratedSymbol(t, symbolPath)
					}
					if err := os.WriteFile(path, []byte(edited), 0644); err != nil {
						t.Fatal(err)
					}
					after := hashes(t, a)
					modified, added, removed := merge.DiffHashes(after, before)
					if len(modified) != 1 || modified[0] != tc.File || len(added)+len(removed) != 0 {
						t.Fatal("edit did not isolate source", modified)
					}
					if tc.RegenSymbol {
						full := checkFull(t, after)
						replayRegeneratedServe(t, a, eg, compiler, base, full, after)
						return
					}
					if tc.Route == "graph-only" {
						if why, ok := mergeEligibility(Invocation{}, &GateInput{}, base, true, false); ok || why != "merge:graph-only" {
							t.Fatal("unexpected merge gate", why)
						}
						full := checkFull(t, after)
						if !graphOnlyOutput(full, after) {
							t.Fatal("expected graph-only")
						}
						snapshot(t, full, after, "")
						replayCompare(t, clean, full)
						return
					}
					merged, _, _, verdict, detail := tryMergeServe(generation.ProcessGeneration.Load(), a, nil, nil, clean, eg, base, compiler, before, after)
					if verdict != merge.VerdictPass || merged == "" || detail.Transformed != 1 {
						t.Fatalf("expected merge, got %s reasons=%v validation=%v pairMismatch=%v conflicts=%v", verdict, detail.Extra["reasons"], detail.ValidationError, detail.PairMismatch, detail.Conflicts)
					}
					if err := validateReplication(merged); err != nil {
						t.Fatal(err)
					}
					t.Log("merge", detail.Extra["stagedGraphs"], detail.Extra["stubSec"])
					full := checkFull(t, after)
					if err := validateReplication(full); err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(hashes(t, a), after) {
						t.Fatal("test input changed during compile")
					}
					replayCompare(t, merged, full)
					snapshot(t, merged, after, generationParent(base))
				})
			}
		})
	}
}

// mutateRegeneratedSymbol rewrites volatile identifiers the way an
// editor regeneration does: EResKey enum IDs and the Res graph ID get
// fresh values (unique here, same string length for the Res ID) while
// names, items and UIDSeed stay untouched. Only the EditorGenLib
// FileSpace is mutated, mirroring generation.ResourceKeyIDs' filter.
func mutateRegeneratedSymbol(t *testing.T, path string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	spaces, _ := doc["FileSpaces"].([]any)
	used := map[float64]bool{}
	var collect func(any)
	collect = func(v any) {
		m, _ := v.(map[string]any)
		if _, isEnum := m["Items"]; isEnum {
			if id, ok := m["ID"].(float64); ok {
				used[id] = true
			}
		}
		for _, child := range m {
			switch c := child.(type) {
			case map[string]any:
				collect(c)
			case []any:
				for _, e := range c {
					collect(e)
				}
			}
		}
	}
	collect(doc)
	changed := 0
	for _, rawSpace := range spaces {
		space, _ := rawSpace.(map[string]any)
		if space["Path"] != "EditorGenLib.fcc" {
			continue
		}
		symbol, _ := space["Symbol"].(map[string]any)
		for _, rawEnum := range symbol["Enums"].([]any) {
			enum, _ := rawEnum.(map[string]any)
			name, _ := enum["Name"].(string)
			oldID, _ := enum["ID"].(float64)
			if !strings.HasPrefix(name, "EResKey") || len(name) <= len("EResKey") {
				continue
			}
			// Fresh IDs come only from a high free range: a regenerated
			// ID must never collide with builtin/custom IDs below it,
			// which share the numeric space in compiled assemblies.
			newID := oldID
			for cand := float64(800000); ; cand++ {
				if cand >= 1000000 {
					cand = 700000
				}
				probe := cand + float64(changed)*7919
				if probe >= 1000000 {
					probe -= 300000
				}
				if !used[probe] && probe != oldID {
					newID = probe
					break
				}
				if cand > 800000+400000 {
					t.Fatal("no free EResKey ID for regeneration fixture")
				}
			}
			used[newID] = true
			enum["ID"] = newID
			changed++
		}
		for _, rawGraph := range symbol["Graphs"].([]any) {
			graph, _ := rawGraph.(map[string]any)
			if graph["Name"] != "Res" {
				continue
			}
			id, _ := graph["ID"].(string)
			i := strings.Index(id, registrationIDPrefix)
			if i < 0 {
				t.Fatal("Res graph ID lost the registration prefix")
			}
			suffix := []byte(id[i+len(registrationIDPrefix):])
			if len(suffix) == 0 {
				t.Fatal("empty Res registration suffix")
			}
			for j, ch := range suffix {
				switch {
				case ch >= 'a' && ch < 'z':
					suffix[j] = ch + 1
				case ch == 'z':
					suffix[j] = 'a'
				case ch >= '0' && ch < '9':
					suffix[j] = ch + 1
				case ch == '9':
					suffix[j] = '0'
				}
			}
			graph["ID"] = id[:i+len(registrationIDPrefix)] + string(suffix)
			changed++
		}
	}
	if changed == 0 {
		t.Fatal("regeneration fixture changed nothing")
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0644); err != nil {
		t.Fatal(err)
	}
	t.Log("regenerated volatile symbol ids:", changed)
}

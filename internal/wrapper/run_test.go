package wrapper

import (
	"bytes"
	"craftland/internal/generation"
	"craftland/internal/store"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeRunner stands in for the real compiler. Direct returns directCode
// without touching the filesystem (like a delegate); Capture returns
// captureCode with fixed streams and also creates no outputs (the
// live compiled dir fixture already exists, which is all the store
// path needs).
type fakeRunner struct {
	directCalls  int
	captureCalls int
	directCode   int
	captureCode  int
	// captureHook, when set, runs inside Capture (same goroutine) so
	// tests can mutate the live editorGen mid-compile.
	captureHook func()
}

func (f *fakeRunner) Direct(realExe string, args []string, cwd string) int {
	f.directCalls++
	return f.directCode
}

func (f *fakeRunner) Capture(realExe string, args []string, cwd string) (int, []byte, []byte) {
	f.captureCalls++
	if f.captureHook != nil {
		f.captureHook()
	}
	return f.captureCode, []byte("capture-stdout"), []byte("capture-stderr")
}

// runFixture is a full fake project + cache for runCanonical tests.
type runFixture struct {
	inv Invocation
	key string
}

func baseRunFixture(t *testing.T, withSnapshot bool) runFixture {
	t.Helper()
	cwd := t.TempDir()
	exeDir := t.TempDir()
	writeTestFile(t, filepath.Join(exeDir, realExePrimaryName), "fake-compiler-binary")
	writeTestFile(t, filepath.Join(cwd, "Assets", "A.fcg"), "graph-a")
	writeTestFile(t, filepath.Join(cwd, "Assets", "A.prefab"), "prefab")
	egenAbs := filepath.Join(cwd, "Temp", "UGCLanguage", "editorGen")
	makeGoodEgen(t, egenAbs, "AAA111")
	outAbs := filepath.Join(cwd, "compiled")
	writeTestFile(t, filepath.Join(outAbs, scriptManifestName), `{"GraphID2Path":{"blob.txt":"./Assets/A.fcg"},"ScriptDepend":{}}`)
	writeTestFile(t, filepath.Join(outAbs, "blob.txt"), "live-blob")

	inv := discover(canonicalArgs(), cwd, exeDir)
	if inv.Delegate || !inv.RealExeFound {
		t.Fatalf("fixture invocation bad: delegate=%v found=%v", inv.Delegate, inv.RealExeFound)
	}
	inv.CacheRoot = t.TempDir()
	if err := os.MkdirAll(inv.CacheRoot, 0o755); err != nil {
		t.Fatal(err)
	}

	hashes, complete := fileHashes(cwd, inv.InDirs)
	if !complete {
		t.Fatal("fixture hashing incomplete")
	}
	key := generation.ComputeKey(cwd, inv.Args, hashes)

	if withSnapshot {
		// Compact-format fixture: pack the compiled tree into
		// graphs.zip under an s- slot (legacy full-key dirs are no
		// longer resolved; see loadMeta/SnapshotPath).
		cacheDir := compactPath(inv.CacheRoot, key)
		writeTestFile(t, filepath.Join(cacheDir, compiledDirName, scriptManifestName), "{}")
		writeTestFile(t, filepath.Join(cacheDir, compiledDirName, "blob.txt"), "snap-blob")
		makeGoodEgen(t, filepath.Join(cacheDir, editorGenDirName), "AAA111")
		writeTestFile(t, filepath.Join(cacheDir, snapshotStdoutName), "snap-out")
		writeTestFile(t, filepath.Join(cacheDir, snapshotStderrName), "snap-err")
		digest, err := store.PackCompiled(cacheDir, key)
		if err != nil {
			t.Fatal(err)
		}
		meta := Meta{
			Key: key, Cwd: cwd, Exit: 3, Time: "2026-01-01T00:00:00Z",
			Version:         currentMetaVersion,
			ArchiveSHA:      digest,
			RegHash:         generation.RegFingerprint(cwd, egenAbs),
			CompilerHash:    generation.CompilerHashOf(inv.RealExe),
			GenerationToken: generation.GenerationTokenOfEgen(egenAbs),
		}
		b, _ := json.MarshalIndent(meta, "", "  ")
		writeTestFile(t, filepath.Join(cacheDir, snapshotMetaName), string(b))
	}
	return runFixture{inv: inv, key: key}
}

func readJSONLines(t *testing.T, path string) []map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("bad JSON line %q: %v", line, err)
		}
		out = append(out, rec)
	}
	return out
}

func assertShadowV2Phases(t *testing.T, rec map[string]any) {
	t.Helper()
	for _, k := range []string{"hashMs", "lockMs", "gateMs", "serveMs"} {
		v, ok := rec[k]
		if !ok {
			t.Fatalf("shadow-v2 record missing %s: %v", k, rec)
		}
		if _, isNum := v.(float64); !isNum {
			t.Fatalf("shadow-v2 %s must be a number, got %T", k, v)
		}
	}
}

func TestRunShadowDelegatesAndLogsDecision(t *testing.T) {
	f := baseRunFixture(t, true)
	fr := &fakeRunner{directCode: 7, captureCode: 0}
	var out, errb bytes.Buffer
	code := runCanonical(f.inv, modeShadow, fr, &out, &errb)

	if code != 7 {
		t.Fatalf("shadow must return the delegate's code, got %d", code)
	}
	if fr.directCalls != 1 || fr.captureCalls != 0 {
		t.Fatalf("shadow must delegateDirect exactly once, calls=%+v", fr)
	}
	// Snapshot must NOT be served in shadow mode.
	blob, _ := os.ReadFile(filepath.Join(f.inv.OutAbs, "blob.txt"))
	if string(blob) != "live-blob" {
		t.Fatalf("shadow served unexpectedly: blob=%q", blob)
	}
	// One shadow-v2 line with the would-take HIT decision.
	recs := readJSONLines(t, filepath.Join(f.inv.CacheRoot, shadowV2LogName))
	if len(recs) != 1 {
		t.Fatalf("shadow-v2 lines = %d, want 1", len(recs))
	}
	rec := recs[0]
	if rec["verdict"] != verdictHit || rec["wouldVerdict"] != verdictHit {
		t.Fatalf("shadow verdict = %v, want HIT", rec["verdict"])
	}
	if rec["mode"] != modeShadow || rec["path"] != "hit" {
		t.Fatalf("shadow record mode/path = %v/%v", rec["mode"], rec["path"])
	}
	if rec["serveMs"] != float64(0) {
		t.Fatalf("shadow serveMs must be 0 (nothing served), got %v", rec["serveMs"])
	}
	if rec["exit"] != float64(-1) {
		t.Fatalf("shadow exit must be -1 (decision only), got %v", rec["exit"])
	}
	assertShadowV2Phases(t, rec)
	gates, _ := rec["gates"].([]any)
	if len(gates) != len(hitGateDefs) {
		t.Fatalf("shadow gates n=%d want %d", len(gates), len(hitGateDefs))
	}
	// Shadow mode must not write the v1 trail at all.
	if _, err := os.Stat(filepath.Join(f.inv.CacheRoot, shadowLogName)); !os.IsNotExist(err) {
		t.Fatal("shadow mode must not write shadow-log.jsonl")
	}
}

func TestRunServeHit(t *testing.T) {
	f := baseRunFixture(t, true)
	fr := &fakeRunner{directCode: 7, captureCode: 9}
	var out, errb bytes.Buffer
	code := runCanonical(f.inv, modeServe, fr, &out, &errb)

	if code != 3 {
		t.Fatalf("serve HIT must return snapshot exit 3, got %d", code)
	}
	if fr.directCalls != 0 || fr.captureCalls != 0 {
		t.Fatalf("serve HIT must not invoke the compiler, calls=%+v", fr)
	}
	blob, _ := os.ReadFile(filepath.Join(f.inv.OutAbs, "blob.txt"))
	if string(blob) != "snap-blob" {
		t.Fatalf("HIT must copy snapshot blob out, got %q", blob)
	}
	if out.String() != "snap-out" || errb.String() != "snap-err" {
		t.Fatalf("HIT replay = %q/%q", out.String(), errb.String())
	}
	recs := readJSONLines(t, filepath.Join(f.inv.CacheRoot, shadowV2LogName))
	if len(recs) != 1 || recs[0]["verdict"] != verdictHit {
		t.Fatalf("shadow-v2 = %v", recs)
	}
	assertShadowV2Phases(t, recs[0])
	// v1 trail gains a HIT record in serve mode (parity shape).
	v1 := readJSONLines(t, filepath.Join(f.inv.CacheRoot, shadowLogName))
	found := false
	for _, r := range v1 {
		if r["verdict"] == verdictHit {
			found = true
			if r["key"] != key12(f.key) {
				t.Fatalf("v1 HIT key=%v want %s", r["key"], key12(f.key))
			}
		}
	}
	if !found {
		t.Fatalf("serve mode must write a HIT record to shadow-log.jsonl: %v", v1)
	}
}

func TestRunServeFullFallbackStores(t *testing.T) {
	f := baseRunFixture(t, false)
	fr := &fakeRunner{directCode: 7, captureCode: 0}
	var out, errb bytes.Buffer
	code := runCanonical(f.inv, modeServe, fr, &out, &errb)

	if code != 0 || fr.captureCalls != 1 || fr.directCalls != 0 {
		t.Fatalf("serve without snapshot must full-compile once via Capture: code=%d calls=%+v", code, fr)
	}
	// A snapshot was stored for this key and loads with a good meta.
	cacheDir := snapshotPath(f.inv.CacheRoot, f.key)
	meta, ok := loadMeta(cacheDir)
	if !ok {
		t.Fatal("full path must store a snapshot")
	}
	if meta.Key != f.key || meta.Cwd != f.inv.Cwd || meta.SymbolBad {
		t.Fatalf("stored meta = %+v", meta)
	}
	if meta.RegHash != generation.RegFingerprint(f.inv.Cwd, f.inv.EgenAbs) {
		t.Fatal("stored RegHash must equal current generation.RegFingerprint")
	}
	if meta.CompilerHash != generation.CompilerHashOf(f.inv.RealExe) {
		t.Fatal("stored CompilerHash must equal current compiler hash")
	}
	if meta.GenerationToken == "" || meta.GenerationToken != generation.GenerationTokenOfEgen(f.inv.EgenAbs) {
		t.Fatalf("stored GenerationToken = %q, want token of stored symbol copy", meta.GenerationToken)
	}
	if meta.GenerationToken != generation.GenerationTokenOfEgen(filepath.Join(cacheDir, editorGenDirName)) {
		t.Fatal("stored GenerationToken must equal token of snapshot editorGen copy")
	}
	// No previous snapshot existed => baseline-stored verdict.
	recs := readJSONLines(t, filepath.Join(f.inv.CacheRoot, shadowV2LogName))
	if len(recs) != 1 || recs[0]["verdict"] != verdictBaselineStored {
		t.Fatalf("shadow-v2 verdict = %v, want baseline-stored", recs)
	}
	assertShadowV2Phases(t, recs[0])
	if recs[0]["path"] != "full" {
		t.Fatalf("shadow-v2 path = %v, want full", recs[0]["path"])
	}
	// Reasons accumulate HIT + merge-eligibility (v1 gateReasons,
	// design 2.2): no snapshot for the key, then no previous snapshot
	// to merge from. The verdict stays baseline-stored because the
	// no-prev branch wins over gate-blocked (v1 order).
	reasons, _ := recs[0]["reasons"].([]any)
	if len(reasons) != 2 || reasons[0] != "hit:no-snapshot-for-key" || reasons[1] != "merge:no-prev" {
		t.Fatalf("reasons = %v, want [hit:no-snapshot-for-key merge:no-prev]", reasons)
	}
}

func TestRunShadowGateFailWouldVerdict(t *testing.T) {
	f := baseRunFixture(t, false)
	fr := &fakeRunner{directCode: 5, captureCode: 0}
	var out, errb bytes.Buffer
	code := runCanonical(f.inv, modeShadow, fr, &out, &errb)
	if code != 5 || fr.directCalls != 1 || fr.captureCalls != 0 {
		t.Fatalf("shadow gate-fail must still delegateDirect: code=%d calls=%+v", code, fr)
	}
	recs := readJSONLines(t, filepath.Join(f.inv.CacheRoot, shadowV2LogName))
	if len(recs) != 1 {
		t.Fatalf("shadow-v2 lines = %d", len(recs))
	}
	// No snapshot and no previous => v2 would have full-compiled and
	// stored a baseline.
	if recs[0]["verdict"] != verdictBaselineStored {
		t.Fatalf("would verdict = %v, want baseline-stored", recs[0]["verdict"])
	}
	reasons, _ := recs[0]["reasons"].([]any)
	if len(reasons) != 1 || reasons[0] != "hit:no-snapshot-for-key" {
		t.Fatalf("reasons = %v", reasons)
	}
}

// --- 1.0.20 bad-symbol store guard + delegate-direct record ---

func assertFullNoStoreBadSymbol(t *testing.T, f runFixture) {
	t.Helper()
	if _, err := os.Stat(snapshotPath(f.inv.CacheRoot, f.key)); !os.IsNotExist(err) {
		t.Fatalf("bad-symbol full compile must NOT store a snapshot (stat err=%v)", err)
	}
	recs := readJSONLines(t, filepath.Join(f.inv.CacheRoot, shadowV2LogName))
	if len(recs) != 1 || recs[0]["verdict"] != verdictFullNoStore {
		t.Fatalf("shadow-v2 = %v, want one full-nostore", recs)
	}
	if recs[0]["path"] != "full" || recs[0]["exit"] != float64(0) {
		t.Fatalf("shadow-v2 path/exit = %v/%v, want full/0", recs[0]["path"], recs[0]["exit"])
	}
	v1 := readJSONLines(t, filepath.Join(f.inv.CacheRoot, shadowLogName))
	found := false
	for _, r := range v1 {
		if r["verdict"] == verdictFullNoStore {
			found = true
			if r["reason"] != "bad-symbol" {
				t.Fatalf("full-nostore reason = %v, want bad-symbol", r["reason"])
			}
		}
	}
	if !found {
		t.Fatalf("v1 trail must carry full-nostore/bad-symbol: %v", v1)
	}
}

func TestRunServeFullBadSymbolNoStore(t *testing.T) {
	f := baseRunFixture(t, false)
	// Symbol already bad at entry and still bad after compile:
	// no store, full-nostore/bad-symbol (1.0.20).
	writeTestFile(t, filepath.Join(f.inv.EgenAbs, editorGenSymbolName), badSymbolJSON())
	fr := &fakeRunner{captureCode: 0}
	var out, errb bytes.Buffer
	code := runCanonical(f.inv, modeServe, fr, &out, &errb)
	if code != 0 || fr.captureCalls != 1 {
		t.Fatalf("code=%d calls=%+v, want one successful full compile", code, fr)
	}
	assertFullNoStoreBadSymbol(t, f)
}

func TestRunServeFullSymbolTurnsBadDuringCompileNoStore(t *testing.T) {
	f := baseRunFixture(t, false)
	// Symbol good at entry, bad by the time the compile finishes:
	// the post-compile re-read must still block the store.
	fr := &fakeRunner{captureCode: 0, captureHook: func() {
		writeTestFile(t, filepath.Join(f.inv.EgenAbs, editorGenSymbolName), badSymbolJSON())
	}}
	var out, errb bytes.Buffer
	code := runCanonical(f.inv, modeServe, fr, &out, &errb)
	if code != 0 || fr.captureCalls != 1 {
		t.Fatalf("code=%d calls=%+v", code, fr)
	}
	assertFullNoStoreBadSymbol(t, f)
}

func TestRunServeFullBadSymbolRecoversOnRecheckStores(t *testing.T) {
	f := baseRunFixture(t, false)
	// Bad at entry, good again by post-compile recheck: store
	// proceeds (baseline, symbolWasBad=true in the v1 trail).
	writeTestFile(t, filepath.Join(f.inv.EgenAbs, editorGenSymbolName), badSymbolJSON())
	fr := &fakeRunner{captureCode: 0, captureHook: func() {
		makeGoodEgen(t, f.inv.EgenAbs, "AAA111")
	}}
	var out, errb bytes.Buffer
	code := runCanonical(f.inv, modeServe, fr, &out, &errb)
	if code != 0 || fr.captureCalls != 1 {
		t.Fatalf("code=%d calls=%+v", code, fr)
	}
	meta, ok := loadMeta(snapshotPath(f.inv.CacheRoot, f.key))
	if !ok || meta.SymbolBad {
		t.Fatalf("recovered symbol must store a good snapshot: meta=%+v ok=%v", meta, ok)
	}
	recs := readJSONLines(t, filepath.Join(f.inv.CacheRoot, shadowV2LogName))
	if len(recs) != 1 || recs[0]["verdict"] != verdictBaselineStored {
		t.Fatalf("shadow-v2 = %v, want baseline-stored", recs)
	}
	v1 := readJSONLines(t, filepath.Join(f.inv.CacheRoot, shadowLogName))
	found := false
	for _, r := range v1 {
		if r["verdict"] == verdictBaselineStored {
			found = true
			if r["symbolWasBad"] != true {
				t.Fatalf("baseline symbolWasBad = %v, want true", r["symbolWasBad"])
			}
		}
	}
	if !found {
		t.Fatalf("v1 trail must carry baseline-stored: %v", v1)
	}
}

func TestDelegateForModeShadowRecord(t *testing.T) {
	mkDelegateInv := func(t *testing.T) Invocation {
		t.Helper()
		exeDir := t.TempDir()
		writeTestFile(t, filepath.Join(exeDir, realExePrimaryName), "fake-compiler-binary")
		inv := discover([]string{"-h", strings.Repeat("x", 300)}, t.TempDir(), exeDir)
		if !inv.Delegate || !inv.RealExeFound {
			t.Fatalf("fixture invocation bad: delegate=%v found=%v", inv.Delegate, inv.RealExeFound)
		}
		inv.CacheRoot = t.TempDir()
		return inv
	}
	joined := truncateStr(strings.Join([]string{"-h", strings.Repeat("x", 300)}, " "), delegateArgsMaxLen)
	if len(joined) != 240 {
		t.Fatalf("joined test args len = %d, want 240", len(joined))
	}
	// Shadow mode: delegate-direct record in both trails.
	inv := mkDelegateInv(t)
	fr := &fakeRunner{directCode: 4}
	code := delegateForMode(inv, modeShadow, fr)
	if code != 4 || fr.directCalls != 1 {
		t.Fatalf("code=%d calls=%+v", code, fr)
	}
	recs := readJSONLines(t, filepath.Join(inv.CacheRoot, shadowV2LogName))
	if len(recs) != 1 || recs[0]["verdict"] != verdictDelegateDirect {
		t.Fatalf("shadow-v2 = %v, want one delegate-direct", recs)
	}
	if recs[0]["mode"] != modeShadow || recs[0]["path"] != "pre-gate" || recs[0]["exit"] != float64(-1) {
		t.Fatalf("shadow-v2 mode/path/exit = %v/%v/%v", recs[0]["mode"], recs[0]["path"], recs[0]["exit"])
	}
	if recs[0]["args"] != joined {
		t.Fatalf("shadow-v2 args = %q, want the 240-byte truncation", recs[0]["args"])
	}
	v1 := readJSONLines(t, filepath.Join(inv.CacheRoot, shadowLogName))
	if len(v1) != 1 || v1[0]["verdict"] != verdictDelegateDirect || v1[0]["args"] != joined {
		t.Fatalf("shadow-log = %v, want one v1-shaped delegate-direct", v1)
	}
	// Serve/off delegate spawns write no record (documented gap vs v1).
	for _, mode := range []string{modeServe, ""} {
		inv2 := mkDelegateInv(t)
		fr2 := &fakeRunner{directCode: 6}
		if c := delegateForMode(inv2, mode, fr2); c != 6 || fr2.directCalls != 1 {
			t.Fatalf("mode %q: code=%d calls=%+v", mode, c, fr2)
		}
		if _, err := os.Stat(filepath.Join(inv2.CacheRoot, shadowV2LogName)); !os.IsNotExist(err) {
			t.Fatalf("mode %q must not write shadow-v2", mode)
		}
		if _, err := os.Stat(filepath.Join(inv2.CacheRoot, shadowLogName)); !os.IsNotExist(err) {
			t.Fatalf("mode %q must not write shadow-log", mode)
		}
	}
}

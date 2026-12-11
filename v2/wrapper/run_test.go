package main

import (
	"bytes"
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
}

func (f *fakeRunner) Direct(realExe string, args []string, cwd string) int {
	f.directCalls++
	return f.directCode
}

func (f *fakeRunner) Capture(realExe string, args []string, cwd string) (int, []byte, []byte) {
	f.captureCalls++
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
	writeTestFile(t, filepath.Join(outAbs, scriptManifestName), "{}")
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
	key := computeKey(cwd, inv.Args, hashes)

	if withSnapshot {
		cacheDir := filepath.Join(inv.CacheRoot, key)
		writeTestFile(t, filepath.Join(cacheDir, compiledDirName, scriptManifestName), "{}")
		writeTestFile(t, filepath.Join(cacheDir, compiledDirName, "blob.txt"), "snap-blob")
		makeGoodEgen(t, filepath.Join(cacheDir, editorGenDirName), "AAA111")
		writeTestFile(t, filepath.Join(cacheDir, snapshotStdoutName), "snap-out")
		writeTestFile(t, filepath.Join(cacheDir, snapshotStderrName), "snap-err")
		meta := Meta{
			Key: key, Cwd: cwd, Exit: 3, Time: "2026-01-01T00:00:00Z",
			RegHash:      regFingerprint(cwd, egenAbs),
			CompilerHash: compilerHashOf(inv.RealExe),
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
	cacheDir := filepath.Join(f.inv.CacheRoot, f.key)
	meta, ok := loadMeta(cacheDir)
	if !ok {
		t.Fatal("full path must store a snapshot")
	}
	if meta.Key != f.key || meta.Cwd != f.inv.Cwd || meta.SymbolBad {
		t.Fatalf("stored meta = %+v", meta)
	}
	if meta.RegHash != regFingerprint(f.inv.Cwd, f.inv.EgenAbs) {
		t.Fatal("stored RegHash must equal current regFingerprint")
	}
	if meta.CompilerHash != compilerHashOf(f.inv.RealExe) {
		t.Fatal("stored CompilerHash must equal current compiler hash")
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
	// The gate trace shows the first (and only) failing gate.
	reasons, _ := recs[0]["reasons"].([]any)
	if len(reasons) != 1 || reasons[0] != "hit:no-snapshot-for-key" {
		t.Fatalf("reasons = %v, want [hit:no-snapshot-for-key]", reasons)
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

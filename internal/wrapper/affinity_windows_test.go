package wrapper

import (
	"bytes"
	"craftland/internal/pathutil"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"craftland/internal/runtimecfg"
)

func TestCPUDuration(t *testing.T) {
	if got := cpuMillis(syscall.Filetime{HighDateTime: 1}, syscall.Filetime{LowDateTime: 2704}); got != 429497 {
		t.Fatalf("CPU duration = %d ms", got)
	}
}

func TestHybridMask(t *testing.T) {
	var topology []byte
	for i := 0; i < 10; i++ {
		rec := make([]byte, 32)
		binary.LittleEndian.PutUint32(rec, 32)
		rec[14], rec[15], rec[18] = byte(i), byte(i), byte(i%2)
		topology = append(topology, rec...)
	}
	check := func(data []byte, allowed uintptr, p string, want uintptr) {
		t.Helper()
		got, why := performanceMask(data, allowed, p)
		if got != want || got & ^allowed != 0 {
			t.Fatal(p, allowed, got, want, why)
		}
	}
	check(topology, 1023, "system", 0)
	check(topology, 1023, "auto", 682)
	check(topology, 31, "auto", 0)
	check(topology, 31, "performance", 10)
	check(topology, 341, "performance", 0)
	check(topology, 682, "performance", 0)
	check(topology, 2047, "performance", 0)
	check(topology[:32], 1, "performance", 0)
	check(topology[:35], 1, "performance", 0)
	check(append(bytes.Clone(topology), topology...), 1023, "auto", 0)
	topology[32+19] = 2
	check(topology, 31, "performance", 8)
	topology[12] = 1
	check(topology, 1023, "performance", 0)
	topology[0] = 0
	check(topology, 1023, "performance", 0)
}

func TestPreviewAffinityAndBypass(t *testing.T) {
	dir := t.TempDir()
	for _, k := range []string{"TEMP", "TMP", "APPDATA"} {
		t.Setenv(k, dir)
	}
	policy := "performance"
	path, err := runtimecfg.Path()
	if err != nil || filepath.Dir(filepath.Dir(path)) != dir {
		t.Fatal(path, err)
	}
	if err = runtimecfg.Save(path, runtimecfg.Options{CPUPolicy: &policy}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FCC_FOCUS_TRACE", "1")
	t.Setenv("FCC_PERF_TRACE", "1")
	t.Setenv("FCC_TRACE_ID", "123-456-1")
	name := filepath.Join(dir, "fc-compiler-perf.jsonl")
	exe, args := helperArgs(t, "echo-exit", "out", "err", "0")
	var out, stderr bytes.Buffer
	r := execRunner{Stdout: &out, Stderr: &stderr}
	for _, kind := range []string{"publish", "build", "release", "", "other"} {
		t.Setenv("FCC_BUILD_KIND", kind)
		if code, _, _ := r.Capture(exe, args, dir); code != 0 {
			t.Fatal(code)
		}
	}
	t.Setenv("FCC_BUILD_KIND", "preview")
	if code, _, _ := r.Capture(exe, append(args, "-c"), dir); code != 0 {
		t.Fatal(code)
	}
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatal("unexpected release telemetry", err)
	}
	if code, o, e := r.Capture(exe, args, dir); code != 0 || string(o) != "out" || string(e) != "err" {
		t.Fatal(code, o, e)
	}
	var rec map[string]any
	if err = json.Unmarshal(pathutil.ReadFileBytes(name), &rec); err != nil {
		t.Fatal(err)
	}
	t.Log(rec)
	if rec["cpuPolicy"] != policy || rec["traceId"] != "123-456-1" || rec["affinity"] == nil || rec["processExit"] == nil {
		t.Fatal(rec)
	}
	if rec["affinity"] == "applied" && rec["effectiveMask"] == rec["inheritedMask"] {
		t.Fatal(rec)
	}
	t.Setenv("FCC_TRACE_ID", "../bad")
	if traceID() != "" {
		t.Fatal("invalid trace id")
	}
}

package wrapper

import (
	"craftland/internal/pathutil"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCompilerResourceTrace(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
	t.Setenv("FCC_BUILD_KIND", "preview")
	t.Setenv("FCC_PERF_TRACE", "1")
	cmd := exec.Command("go", "version")
	if err := runCompiler(cmd); err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(pathutil.ReadFileBytes(filepath.Join(dir, "fc-compiler-perf.jsonl")), &m); err != nil {
		t.Fatal(err)
	}
	t.Log(m)
	for _, k := range []string{"cpuMs", "readBytes", "writeBytes", "peakWorkingSet", "start", "end"} {
		if m[k] == nil {
			t.Fatal(k)
		}
	}
}

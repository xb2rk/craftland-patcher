package analyze

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFocusReport(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	if FocusReport(dir, 1, &b) == nil || FocusReport(dir, 0, &b) == nil {
		t.Fatal("missing data")
	}
	for file, data := range map[string]string{
		"fc-trial-build.jsonl": `{"phase":"focus.start","pid":1,"end":100,"types":{"traceId":"1-100-1"}}
{"phase":"compiler.spawn","pid":1,"end":120,"types":{"traceId":"1-100-1"}}
{"phase":"focus.blur","pid":1,"end":130}
{"phase":"focus.blur","pid":2,"end":140}
{"phase":"focus.sample","pid":1,"end":900,"types":{"gap":750}}
{"phase":"compiler.exit","pid":1,"end":1000,"types":{"traceId":"1-100-1"}}
{"phase":"compiler.manifest","pid":1,"end":1025,"types":{"traceId":"1-100-1"}}
partial`,
		"fc-compiler-perf.jsonl": `{"phase":"wrapper","traceId":"1-100-1","end":600}
{"phase":"compiler","traceId":"1-100-1","cpuMs":429,"processExit":550,"affinity":"applied"}
{"phase":"compiler","traceId":"2-100-1","cpuMs":1000}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := FocusReport(dir, 1, &b); err != nil || !strings.Contains(b.String(), "calls=1 affinity=applied cpuMs=429 startToSpawnMs=20 childExitToWrapperMs=50 wrapperToRendererMs=400 manifestMs=25 blur=1 maxTickGapMs=750") {
		t.Fatal(err, b.String())
	}
}

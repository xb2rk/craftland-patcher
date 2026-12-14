package wrapper

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppendJSONLineRotatesAtCap(t *testing.T) {
	old := shadowLogMaxBytes
	shadowLogMaxBytes = 256
	defer func() { shadowLogMaxBytes = old }()

	path := filepath.Join(t.TempDir(), "shadow-v2.jsonl")
	rec := map[string]any{"verdict": "HIT", "payload": strings.Repeat("x", 64)}
	for i := 0; i < 20; i++ {
		if err := appendJSONLine(path, rec); err != nil {
			t.Fatal(err)
		}
	}
	backup, err := os.ReadFile(path + ".1")
	if err != nil {
		t.Fatalf("rotated backup missing: %v", err)
	}
	if len(backup) == 0 {
		t.Fatal("rotated backup is empty")
	}
	current, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(current)) >= shadowLogMaxBytes && len(backup) > 0 {
		// Rotation happens before an append crosses the cap; the
		// active file may exceed it by at most one record.
		if int64(len(current)) > shadowLogMaxBytes+1024 {
			t.Fatalf("active log grew unbounded: %d bytes", len(current))
		}
	}
	// Every line in both files must be valid JSON-ish (starts with {).
	for _, data := range [][]byte{backup, current} {
		for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
			if line != "" && !strings.HasPrefix(line, "{") {
				t.Fatalf("corrupt log line: %q", line)
			}
		}
	}
}

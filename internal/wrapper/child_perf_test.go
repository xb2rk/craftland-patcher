package wrapper

import (
	"bytes"
	"strings"
	"testing"
)

func TestGCTraceChunks(t *testing.T) {
	line := "gc 3 @0.064s 1%: 0.5+2.1+1 ms clock, 0+0/8.6/0+0 ms cpu, 7->8->5 MB, 7 MB goal, 0 MB stacks, 0 MB globals, 28 P\n"
	warning := "gc bad\r\n" + strings.Repeat("a", 1024) + "\n"
	for _, size := range []int{1, 2, 14, 1024, 4096} {
		var dst bytes.Buffer
		g := gcStream{dst: &dst}
		b := []byte(line + warning + line + "gc")
		for len(b) > 0 {
			n := min(size, len(b))
			if _, err := g.Write(b[:n]); err != nil {
				t.Fatal(err)
			}
			b = b[n:]
		}
		if g.flush() != nil || dst.String() != warning+"gc" || g.stats.Cycles != 2 || g.stats.AllocMiB != 11 || g.stats.PauseMs != 3 {
			t.Fatal(size, dst.String(), g.stats)
		}
	}
}
func TestEditorChildGate(t *testing.T) {
	for _, k := range []string{"preview", "editor"} {
		if !editorChild(k, []string{"-g", "-d"}) {
			t.Fatal(k)
		}
		for _, flag := range []string{"-c", "-c=true", "--c", "--c=true"} {
			if editorChild(k, []string{flag}) {
				t.Fatal(flag)
			}
		}
	}
	for _, k := range []string{"publish", "build", "release", "", "unknown"} {
		if editorChild(k, nil) {
			t.Fatal(k)
		}
	}
}

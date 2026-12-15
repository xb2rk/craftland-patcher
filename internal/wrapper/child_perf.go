package wrapper

import (
	"bytes"
	"craftland/internal/runtimecfg"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type childPerf struct {
	full   bool
	policy string
	first  atomic.Int64
	gc     *gcStream
}

type timedOutput struct {
	dst   io.Writer
	first *atomic.Int64
}

func (w timedOutput) Write(p []byte) (int, error) {
	if len(p) > 0 && w.first.Load() == 0 {
		w.first.CompareAndSwap(0, time.Now().UnixMilli())
	}
	return w.dst.Write(p)
}

// Only Capture uses these pipes. Direct children retain their original handles.
// Never enable Go's trace in the parent, a release, a stub or a merge worker.
func (p *childPerf) prepare(cmd *exec.Cmd) {
	p.full = true
	if runtime.GOOS != "windows" {
		return
	}
	opts := runtimecfg.Current()
	p.policy = opts.CPU()
	if os.Getenv("FCC_PERF_TRACE") == "0" {
		return
	}
	cmd.Stdout = timedOutput{cmd.Stdout, &p.first}
	cmd.Stderr = timedOutput{cmd.Stderr, &p.first}
	if !opts.TraceGC() || strings.Contains(os.Getenv("GODEBUG"), "gctrace=") {
		return
	}
	debug := os.Getenv("GODEBUG")
	if debug != "" {
		debug += ","
	}
	cmd.Env = append(cmd.Environ(), "GODEBUG="+debug+"gctrace=1")
	p.gc = &gcStream{dst: cmd.Stderr}
	cmd.Stderr = p.gc
}

type gcSummary struct {
	Cycles   int     `json:"cycles"`
	AllocMiB int     `json:"approxAllocMiB"`
	LiveMiB  int     `json:"lastLiveMiB"`
	PauseMs  float64 `json:"pauseMs"`
}

// The pinned Go runtime writes one line per GC on stderr. Strip only complete
// recognized records before forwarding diagnostics to Studio and the cache.
var gcLine = regexp.MustCompile(`^gc [0-9]+ @[0-9.]+s [0-9]+%: ([0-9.]+)\+[0-9.]+\+([0-9.]+) ms clock, [0-9.+/]+ ms cpu, [0-9]+->([0-9]+)->([0-9]+) MB, [0-9]+ MB goal, [0-9]+ MB stacks, [0-9]+ MB globals, [0-9]+ P( \(forced\))?\r?\n$`)

type gcStream struct {
	dst     io.Writer
	pending []byte
	pass    bool
	stats   gcSummary
}

func (g *gcStream) flush() error {
	if len(g.pending) == 0 {
		return nil
	}
	_, err := g.dst.Write(g.pending)
	g.pending = nil
	return err
}
func (g *gcStream) Write(b []byte) (int, error) {
	n := len(b)
	for len(b) > 0 {
		i := bytes.IndexByte(b, '\n')
		part := b
		if i >= 0 {
			part = b[:i+1]
		}
		b = b[len(part):]
		if !g.pass {
			g.pending = append(g.pending, part...)
			if len(g.pending) <= 512 && bytes.HasPrefix([]byte("gc "), g.pending[:min(3, len(g.pending))]) {
				if i < 0 {
					continue
				}
				if m := gcLine.FindSubmatch(g.pending); m != nil {
					a, _ := strconv.ParseFloat(string(m[1]), 64)
					c, _ := strconv.ParseFloat(string(m[2]), 64)
					heap, _ := strconv.Atoi(string(m[3]))
					live, _ := strconv.Atoi(string(m[4]))
					g.stats.Cycles++
					g.stats.PauseMs += a + c
					g.stats.AllocMiB += max(0, heap-g.stats.LiveMiB)
					g.stats.LiveMiB = live
					g.pending = nil
					continue
				}
			}
			if err := g.flush(); err != nil {
				return 0, err
			}
		} else if _, err := g.dst.Write(part); err != nil {
			return 0, err
		}
		g.pass = i < 0
	}
	return n, nil
}

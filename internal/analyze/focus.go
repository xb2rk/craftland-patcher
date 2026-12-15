package analyze

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
)

// Renderer observations are process-wide. Only events with an explicit
// traceId belong to an individual build, including when compiles overlap.
type focusEvent struct {
	Phase, TraceID, Affinity       string
	Start, End, ProcessExit, CPUMs int64
	PID                            int
	Types                          struct {
		TraceID string
		Gap     int64
	}
}
type buildTrace struct {
	id               string
	pid              int
	times            map[string]int64
	calls            int
	cpu, exit, ready int64
	affinity         string
}

func FocusReport(dir string, limit int, out io.Writer) error {
	if limit < 1 {
		return fmt.Errorf("limit must be positive")
	}
	traces := map[string]*buildTrace{}
	var events []focusEvent
	for _, name := range []string{"fc-trial-build.jsonl", "fc-compiler-perf.jsonl.1", "fc-compiler-perf.jsonl"} {
		file, err := os.Open(filepath.Join(dir, name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		s := bufio.NewScanner(file)
		s.Buffer(make([]byte, 65536), 1<<20)
		for s.Scan() {
			var e focusEvent
			if json.Unmarshal(s.Bytes(), &e) != nil {
				continue
			}
			id := e.TraceID
			if id == "" {
				id = e.Types.TraceID
			}
			if id == "" {
				if e.Phase == "focus.blur" || e.Phase == "focus.sample" || e.Phase == "focus.focus" {
					events = append(events, e)
				}
				continue
			}
			b := traces[id]
			if b == nil {
				b = &buildTrace{id: id, times: map[string]int64{}}
				traces[id] = b
			}
			switch e.Phase {
			case "compiler":
				b.calls++
				b.cpu += e.CPUMs
				b.exit = max(b.exit, e.ProcessExit)
				if e.Affinity != "" {
					b.affinity = e.Affinity
				}
			case "wrapper":
				b.times["wrapper"] = e.End
			default:
				b.pid = e.PID
				b.times[e.Phase] = e.End
				b.ready = max(b.ready, e.End)
			}
		}
		file.Close()
		if s.Err() != nil {
			return s.Err()
		}
	}
	var builds []*buildTrace
	for _, b := range traces {
		if b.times["focus.start"] > 0 {
			builds = append(builds, b)
		}
	}
	sort.Slice(builds, func(i, j int) bool { return builds[i].times["focus.start"] > builds[j].times["focus.start"] })
	if len(builds) == 0 {
		return fmt.Errorf("no correlated Studio builds in %s", dir)
	}
	delta := func(a, b int64) string {
		if a == 0 || b < a {
			return "-"
		}
		return fmt.Sprint(b - a)
	}
	for _, b := range builds[:min(limit, len(builds))] {
		t := b.times
		var gap int64
		blur := 0
		for _, e := range events {
			if b.pid == 0 || e.PID != b.pid || e.End < t["focus.start"] || e.End > b.ready {
				continue
			}
			if e.Phase == "focus.blur" {
				blur++
			}
			gap = max(gap, e.Types.Gap)
		}
		fmt.Fprintf(out, "%s calls=%d affinity=%s cpuMs=%d startToSpawnMs=%s childExitToWrapperMs=%s wrapperToRendererMs=%s manifestMs=%s blur=%d maxTickGapMs=%d\n", b.id, b.calls, b.affinity, b.cpu, delta(t["focus.start"], t["compiler.spawn"]), delta(b.exit, t["wrapper"]), delta(t["wrapper"], t["compiler.exit"]), delta(t["compiler.exit"], t["compiler.manifest"]), blur, gap)
	}
	return nil
}

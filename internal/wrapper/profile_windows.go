package wrapper

import (
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

var kernel = syscall.NewLazyDLL("kernel32.dll")
var getIO = kernel.NewProc("GetProcessIoCounters")
var getTimes = kernel.NewProc("GetSystemTimes")
var getMem = syscall.NewLazyDLL("psapi.dll").NewProc("GetProcessMemoryInfo")
var getCycles = kernel.NewProc("QueryProcessCycleTime")

type memoryCounters struct {
	Size, Faults               uint32
	PeakWorkingSet, WorkingSet uintptr
	Other                      [6]uintptr
}

func systemTimes() (v [3]uint64) {
	if getTimes.Find() != nil {
		return
	}
	getTimes.Call(uintptr(unsafe.Pointer(&v[0])), uintptr(unsafe.Pointer(&v[1])), uintptr(unsafe.Pointer(&v[2])))
	return
}

// Keep a separate query handle alive across Wait. CPU times are cumulative
// across cores. Process I/O includes pipes and cached operations, not just disk.
func profileCompiler(pid int, start time.Time, perf *childPerf) func(*os.ProcessState) {
	kind := os.Getenv("FCC_BUILD_KIND")
	full := perf.full
	rec := map[string]any{"start": start.UnixMilli(), "pid": pid, "wrapperPid": os.Getpid(), "kind": kind, "full": full}
	if full {
		rec["affinity"] = applyAffinity(pid, perf.policy, rec)
	}
	if os.Getenv("FCC_PERF_TRACE") == "0" {
		return nil
	}
	h, err := syscall.OpenProcess(0x0400|0x0010, false, uint32(pid))
	if err != nil {
		return nil
	}
	before := systemTimes()
	rec["phase"] = "compiler"
	var stop chan struct{}
	var samples chan []cpuPoint
	if id := traceID(); id != "" {
		rec["traceId"] = id
		stop = make(chan struct{})
		samples = make(chan []cpuPoint, 1)
		go sampleCompiler(h, stop, samples)
	}
	return func(state *os.ProcessState) {
		defer syscall.CloseHandle(h)
		end := time.Now()
		if stop != nil {
			close(stop)
			rec["samples"] = <-samples
		}
		rec["cycles"] = processCycles(h)
		if at := perf.first.Load(); at != 0 {
			rec["firstOutput"] = at
		}
		if perf.gc != nil {
			rec["gc"] = perf.gc.stats
		}
		rec["end"] = end.UnixMilli()
		rec["wallMs"] = end.Sub(start).Milliseconds()
		var creation, exit, kernelTime, userTime syscall.Filetime
		if syscall.GetProcessTimes(h, &creation, &exit, &kernelTime, &userTime) == nil && exit.HighDateTime != 0 {
			rec["processStart"] = creation.Nanoseconds() / 1e6
			rec["processExit"] = exit.Nanoseconds() / 1e6
		}
		if state != nil {
			rec["cpuMs"] = (state.UserTime() + state.SystemTime()).Milliseconds()
			rec["exit"] = state.ExitCode()
		}
		after := systemTimes()
		if before[1] > 0 && after[1] >= before[1] && after[2] >= before[2] {
			total := after[1] - before[1] + after[2] - before[2]
			idle := after[0] - before[0]
			if total > 0 && idle <= total {
				rec["systemBusyPct"] = 100 * (total - idle) / total
			}
		}
		var io [6]uint64
		if getIO.Find() == nil {
			if ok, _, _ := getIO.Call(uintptr(h), uintptr(unsafe.Pointer(&io))); ok != 0 {
				rec["readBytes"] = io[3]
				rec["writeBytes"] = io[4]
				rec["readOps"] = io[0]
				rec["writeOps"] = io[1]
			}
		}
		var mem memoryCounters
		mem.Size = uint32(unsafe.Sizeof(mem))
		if getMem.Find() == nil {
			if ok, _, _ := getMem.Call(uintptr(h), uintptr(unsafe.Pointer(&mem)), uintptr(mem.Size)); ok != 0 {
				rec["peakWorkingSet"] = mem.PeakWorkingSet
				rec["pageFaults"] = mem.Faults
			}
		}
		_ = appendJSONLine(filepath.Join(os.TempDir(), "fc-compiler-perf.jsonl"), rec)
	}
}

// GetProcessTimes returns durations in 100 ns ticks, without a calendar epoch.
func cpuMillis(k, u syscall.Filetime) int64 {
	ticks := func(f syscall.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
	return int64((ticks(k) + ticks(u)) / 10000)
}

type cpuPoint struct {
	At     int64  `json:"at"`
	CPU    int64  `json:"cpuMs"`
	Cycles uint64 `json:"cycles,omitempty"`
}

func processCycles(h syscall.Handle) uint64 {
	var n uint64
	if getCycles.Find() == nil {
		getCycles.Call(uintptr(h), uintptr(unsafe.Pointer(&n)))
	}
	return n
}

// Only a correlated editor build starts the sampler. Never write per tick or
// retain the query handle after the caller's Wait/close sequence.
func sampleCompiler(h syscall.Handle, stop <-chan struct{}, done chan<- []cpuPoint) {
	var points []cpuPoint
	defer func() { done <- points }()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for len(points) < 600 {
		select {
		case <-stop:
			return
		case <-ticker.C:
			var created, exit, k, u syscall.Filetime
			if syscall.GetProcessTimes(h, &created, &exit, &k, &u) != nil {
				return
			}
			points = append(points, cpuPoint{time.Now().UnixMilli(), cpuMillis(k, u), processCycles(h)})
		}
	}
}

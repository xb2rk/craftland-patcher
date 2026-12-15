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
func profileCompiler(pid int, start time.Time) func(*os.ProcessState) {
	kind := os.Getenv("FCC_BUILD_KIND")
	if (kind != "editor" && kind != "preview") || os.Getenv("FCC_PERF_TRACE") == "0" {
		return nil
	}
	h, err := syscall.OpenProcess(0x0400|0x0010, false, uint32(pid))
	if err != nil {
		return nil
	}
	before := systemTimes()
	return func(state *os.ProcessState) {
		defer syscall.CloseHandle(h)
		end := time.Now()
		rec := map[string]any{"start": start.UnixMilli(), "end": end.UnixMilli(), "pid": pid, "wrapperPid": os.Getpid(), "kind": os.Getenv("FCC_BUILD_KIND")}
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

package wrapper

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"syscall"
	"unsafe"
)

var (
	cpuSets     = kernel.NewProc("GetSystemCpuSetInformation")
	defaultSets = kernel.NewProc("GetProcessDefaultCpuSets")
	groupCount  = kernel.NewProc("GetActiveProcessorGroupCount")
	getMask     = kernel.NewProc("GetProcessAffinityMask")
	setMask     = kernel.NewProc("SetProcessAffinityMask")
)

// CPU set records are variable length. Only read the documented prefix
// through AllFlags. Never infer core classes from logical processor order.
func performanceMask(data []byte, allowed uintptr, policy string) (uintptr, string) {
	if policy != "auto" && policy != "performance" {
		return 0, "system"
	}
	var seen, top uintptr
	var highest, lowest byte = 0, 255
	cores := map[byte]bool{}
	for len(data) > 0 {
		if len(data) < 8 {
			return 0, "invalid-topology"
		}
		n := int(binary.LittleEndian.Uint32(data))
		if n < 8 || n > len(data) {
			return 0, "invalid-topology"
		}
		rec := data[:n]
		data = data[n:]
		if binary.LittleEndian.Uint32(rec[4:]) != 0 {
			continue
		}
		if n < 20 || binary.LittleEndian.Uint16(rec[12:]) != 0 || int(rec[14]) >= strconv.IntSize {
			return 0, "unsupported-topology"
		}
		bit := uintptr(1) << rec[14]
		if seen&bit != 0 {
			return 0, "duplicate-cpu"
		}
		seen |= bit
		class := rec[18]
		lowest = min(lowest, class)
		if class > highest {
			highest = class
			top = 0
			clear(cores)
		}
		// Skip cores reserved for another process.
		if class == highest && bit&allowed != 0 && rec[19]&6 != 2 {
			top |= bit
			cores[rec[15]] = true
		}
	}
	if allowed == 0 || seen&allowed != allowed {
		return 0, "incomplete-topology"
	}
	if highest == lowest {
		return 0, "uniform"
	}
	if top == 0 || top == allowed {
		return 0, "no-change"
	}
	if policy == "auto" && len(cores) < 4 {
		return 0, "few-performance-cores"
	}
	return top, "selected"
}
func affinityMask(h syscall.Handle) (uintptr, bool) {
	var mask, system uintptr
	ok, _, _ := getMask.Call(uintptr(h), uintptr(unsafe.Pointer(&mask)), uintptr(unsafe.Pointer(&system)))
	return mask, ok != 0 && mask != 0 && mask&system == mask
}
func applyAffinity(pid int, policy string, rec map[string]any) string {
	rec["cpuPolicy"] = policy
	if policy == "system" {
		return "system"
	}
	for _, p := range []*syscall.LazyProc{cpuSets, defaultSets, groupCount, getMask, setMask} {
		if p.Find() != nil {
			return "api-unavailable"
		}
	}
	if n, _, _ := groupCount.Call(); n != 1 {
		return "multiple-groups"
	}
	h, err := syscall.OpenProcess(0x0400|0x0200, false, uint32(pid))
	if err != nil {
		return "access-denied"
	}
	defer syscall.CloseHandle(h)
	mask, ok := affinityMask(h)
	if !ok {
		return "mask-unavailable"
	}
	rec["inheritedMask"] = fmt.Sprintf("%x", mask)
	var count uint32
	if r, _, _ := defaultSets.Call(uintptr(h), 0, 0, uintptr(unsafe.Pointer(&count))); r == 0 || count != 0 {
		return "cpu-set-restricted"
	}
	var size uint32
	cpuSets.Call(0, 0, uintptr(unsafe.Pointer(&size)), uintptr(h), 0)
	if size == 0 || size > 1<<20 {
		return "topology-unavailable"
	}
	buf := make([]byte, size)
	if r, _, _ := cpuSets.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&size)), uintptr(h), 0); r == 0 || int(size) > len(buf) {
		return "topology-unavailable"
	}
	target, reason := performanceMask(buf[:size], mask, policy)
	if target == 0 {
		return reason
	}
	if current, valid := affinityMask(h); !valid || current != mask {
		return "mask-changed"
	}
	if r, _, _ := setMask.Call(uintptr(h), target); r == 0 {
		return "set-failed"
	}
	actual, valid := affinityMask(h)
	if !valid || actual != target {
		return "unconfirmed"
	}
	rec["effectiveMask"] = fmt.Sprintf("%x", actual)
	return "applied"
}

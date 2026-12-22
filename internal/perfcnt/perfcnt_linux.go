// Package perfcnt reads CPU hardware counters (the ones `perf stat` shows)
// straight from a benchmark via perf_event_open.
// Only the current thread and only user-space code are counted.
package perfcnt

import (
	"encoding/binary"
	"os"
	"runtime"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Counts holds counter readings for the Start..Stop interval.
// A field is -1 if the event is unavailable on this machine.
type Counts struct {
	Cycles       int64
	Instructions int64
	L1Miss       int64 // loads that missed L1d
	LLCMiss      int64 // loads that missed the last-level cache (a trip to RAM)
	TLBMiss      int64 // dTLB load misses
	BranchMiss   int64 // mispredicted branches
}

// Session is a set of open counters; create it with Start, finish with Stop.
type Session struct {
	fds []int
}

const (
	cacheL1D  = unix.PERF_COUNT_HW_CACHE_L1D
	cacheLL   = unix.PERF_COUNT_HW_CACHE_LL
	cacheDTLB = unix.PERF_COUNT_HW_CACHE_DTLB
	opRead    = unix.PERF_COUNT_HW_CACHE_OP_READ << 8
	resMiss   = unix.PERF_COUNT_HW_CACHE_RESULT_MISS << 16
)

var events = []struct {
	typ    uint32
	config uint64
}{
	{unix.PERF_TYPE_HARDWARE, unix.PERF_COUNT_HW_CPU_CYCLES},
	{unix.PERF_TYPE_HARDWARE, unix.PERF_COUNT_HW_INSTRUCTIONS},
	{unix.PERF_TYPE_HW_CACHE, cacheL1D | opRead | resMiss},
	{unix.PERF_TYPE_HW_CACHE, cacheLL | opRead | resMiss},
	{unix.PERF_TYPE_HW_CACHE, cacheDTLB | opRead | resMiss},
	{unix.PERF_TYPE_HARDWARE, unix.PERF_COUNT_HW_BRANCH_MISSES},
}

// Pin locks the current goroutine to its OS thread and the thread to one core.
// On hybrid Intel CPUs it picks a performance core (P-core).
// The core can be set explicitly with the BENCH_CPU environment variable.
// It returns the core number, or -1 if pinning failed.
func Pin() int {
	runtime.LockOSThread()
	cpu := -1
	if v, err := strconv.Atoi(os.Getenv("BENCH_CPU")); err == nil {
		cpu = v
	} else if list := readSys("/sys/devices/cpu_core/cpus"); list != "" {
		// "0-5" or "0,2,4": take the first core in the list
		first := strings.FieldsFunc(list, func(r rune) bool { return r == '-' || r == ',' })[0]
		cpu, _ = strconv.Atoi(first)
	}
	if cpu < 0 {
		return -1
	}
	var set unix.CPUSet
	set.Set(cpu)
	if unix.SchedSetaffinity(0, &set) != nil {
		return -1
	}
	return cpu
}

// Start opens and enables the counters for the current thread.
// Call Pin (or at least runtime.LockOSThread) first.
func Start() *Session {
	// On hybrid CPUs an event must be addressed to a specific PMU:
	// its type goes into the upper 32 bits of config.
	var pmu uint64
	if v, err := strconv.ParseUint(readSys("/sys/devices/cpu_core/type"), 10, 32); err == nil {
		pmu = v << 32
	}
	s := &Session{fds: make([]int, len(events))}
	for i, ev := range events {
		attr := unix.PerfEventAttr{
			Type:   ev.typ,
			Size:   uint32(unsafe.Sizeof(unix.PerfEventAttr{})),
			Config: ev.config | pmu,
			Bits:   unix.PerfBitDisabled | unix.PerfBitExcludeKernel | unix.PerfBitExcludeHv,
		}
		fd, err := unix.PerfEventOpen(&attr, 0, -1, -1, unix.PERF_FLAG_FD_CLOEXEC)
		if err != nil {
			fd = -1
		}
		s.fds[i] = fd
	}
	for _, fd := range s.fds {
		if fd >= 0 {
			unix.IoctlSetInt(fd, unix.PERF_EVENT_IOC_RESET, 0)
			unix.IoctlSetInt(fd, unix.PERF_EVENT_IOC_ENABLE, 0)
		}
	}
	return s
}

// Stop disables the counters and returns the readings.
func (s *Session) Stop() Counts {
	for _, fd := range s.fds {
		if fd >= 0 {
			unix.IoctlSetInt(fd, unix.PERF_EVENT_IOC_DISABLE, 0)
		}
	}
	vals := make([]int64, len(s.fds))
	var buf [8]byte
	for i, fd := range s.fds {
		vals[i] = -1
		if fd < 0 {
			continue
		}
		if n, err := unix.Read(fd, buf[:]); err == nil && n == 8 {
			vals[i] = int64(binary.LittleEndian.Uint64(buf[:]))
		}
		unix.Close(fd)
	}
	return Counts{vals[0], vals[1], vals[2], vals[3], vals[4], vals[5]}
}

func readSys(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

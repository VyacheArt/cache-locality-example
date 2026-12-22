//go:build !linux

package perfcnt

import "runtime"

// On non-Linux systems hardware counters are unavailable: the benchmark runs
// but reports time only.

type Counts struct {
	Cycles, Instructions, L1Miss, LLCMiss, TLBMiss, BranchMiss int64
}

// Session is a no-op stand-in for the Linux implementation.
type Session struct{}

func Pin() int {
	runtime.LockOSThread()
	return -1
}

func Start() *Session { return &Session{} }

func (*Session) Stop() Counts { return Counts{-1, -1, -1, -1, -1, -1} }

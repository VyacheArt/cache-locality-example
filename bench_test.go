package locality

import (
	"fmt"
	"runtime"
	"testing"

	"cachelocality/internal/perfcnt"
)

// Dataset sizes. The loop touches ~0.5 KB of memory per campaign
// (Campaign + Targeting + IDSet + Mask), so:
//
//	     64 campaigns ~  36 KB: fits in L1d
//	  2,048 campaigns ~ 1.1 MB: fits in L2
//	 33,856 campaigns ~  19 MB: as in production; beyond L2, on the edge of L3
//	262,144 campaigns ~ 147 MB: fits in no cache
var sizes = []int{64, 2048, 33856, 262144}

type scanFunc func(q *Request) int

// layouts are the layouts being compared. The data and the loop are the same;
// the only difference is where the objects live in memory.
var layouts = []struct {
	name  string
	build func(specs []Spec) scanFunc
}{
	{"A_scattered", func(s []Spec) scanFunc {
		campaigns := BuildScattered(s, 1)
		return func(q *Request) int { return Scan(campaigns, q) }
	}},
	{"B_fresh", func(s []Spec) scanFunc {
		campaigns := BuildFresh(s)
		return func(q *Request) int { return Scan(campaigns, q) }
	}},
	{"C_compact", func(s []Spec) scanFunc {
		campaigns := Compact(BuildScattered(s, 1))
		return func(q *Request) int { return Scan(campaigns, q) }
	}},
	{"C2_compact_sets", func(s []Spec) scanFunc {
		campaigns := CompactSets(BuildScattered(s, 1))
		return func(q *Request) int { return Scan(campaigns, q) }
	}},
	{"C3_compact_all", func(s []Spec) scanFunc {
		campaigns := CompactAll(BuildScattered(s, 1))
		return func(q *Request) int { return Scan(campaigns, q) }
	}},
	{"D_flat", func(s []Spec) scanFunc {
		campaigns := BuildFlat(s)
		return func(q *Request) int { return ScanFlat(campaigns, q) }
	}},
	{"E_compact_all_random_order", func(s []Spec) scanFunc {
		campaigns := Shuffled(CompactAll(BuildScattered(s, 1)), 2)
		return func(q *Request) int { return Scan(campaigns, q) }
	}},
}

var sink int

// run is the shared measurement: one b.N iteration is one full scan.
// Besides the standard ns/op it reports time and cache misses per campaign.
func run(b *testing.B, n int, build func([]Spec) scanFunc) {
	perfcnt.Pin()
	defer runtime.UnlockOSThread()

	scan := build(Generate(n, 1))
	runtime.GC() // drop setup garbage before measuring
	q := DefaultRequest()
	scan(&q) // warm-up

	total := 0
	pc := perfcnt.Start()
	for b.Loop() {
		q.ID++ // look up a different ID on every pass
		total += scan(&q)
	}
	c := pc.Stop()
	sink = total

	elems := float64(b.N) * float64(n)
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/elems, "ns/elem")
	report := func(v int64, unit string) {
		if v >= 0 {
			b.ReportMetric(float64(v)/elems, unit)
		}
	}
	report(c.L1Miss, "L1miss/elem")
	report(c.LLCMiss, "LLCmiss/elem")
	report(c.TLBMiss, "TLBmiss/elem")
	report(c.BranchMiss, "BRmiss/elem")
	if c.Cycles > 0 && c.Instructions > 0 {
		b.ReportMetric(float64(c.Instructions)/elems, "instr/elem")
		b.ReportMetric(float64(c.Instructions)/float64(c.Cycles), "instr/cycle")
	}
}

// BenchmarkScan is the main benchmark: every layout at every size.
func BenchmarkScan(b *testing.B) {
	for _, n := range sizes {
		for _, l := range layouts {
			b.Run(fmt.Sprintf("n=%d/%s", n, l.name), func(b *testing.B) {
				run(b, n, l.build)
			})
		}
	}
}

// BenchmarkFilterOrder compares filter order: the selective filter (the set
// check) last and first, on the scattered and on the compacted layout.
func BenchmarkFilterOrder(b *testing.B) {
	const n = 33856
	cases := []struct {
		name  string
		build func(specs []Spec) scanFunc
	}{
		{"A_scattered/set_last", func(s []Spec) scanFunc {
			campaigns := BuildScattered(s, 1)
			return func(q *Request) int { return Scan(campaigns, q) }
		}},
		{"A_scattered/set_first", func(s []Spec) scanFunc {
			campaigns := BuildScattered(s, 1)
			return func(q *Request) int { return ScanSetFirst(campaigns, q) }
		}},
		{"C2_compact_sets/set_last", func(s []Spec) scanFunc {
			campaigns := CompactSets(BuildScattered(s, 1))
			return func(q *Request) int { return Scan(campaigns, q) }
		}},
		{"C2_compact_sets/set_first", func(s []Spec) scanFunc {
			campaigns := CompactSets(BuildScattered(s, 1))
			return func(q *Request) int { return ScanSetFirst(campaigns, q) }
		}},
	}
	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) { run(b, n, c.build) })
	}
}

// BenchmarkParallel has several goroutines scan the same dataset at once
// (like requests in a service). The data is read-only, but the L3 cache and
// the memory bus are shared. Run with -cpu 1,2,4,...; ns/elem is the time
// one thread spends per campaign.
func BenchmarkParallel(b *testing.B) {
	const n = 33856
	for _, name := range []string{"A_scattered", "C3_compact_all", "D_flat"} {
		for _, l := range layouts {
			if l.name != name {
				continue
			}
			b.Run(l.name, func(b *testing.B) {
				scan := l.build(Generate(n, 1))
				runtime.GC()
				b.ResetTimer()
				b.RunParallel(func(pb *testing.PB) {
					q := DefaultRequest()
					total := 0
					for pb.Next() {
						q.ID++
						total += scan(&q)
					}
					_ = total
				})
				procs := float64(runtime.GOMAXPROCS(0))
				b.ReportMetric(float64(b.Elapsed().Nanoseconds())*procs/(float64(b.N)*float64(n)), "ns/elem")
			})
		}
	}
}

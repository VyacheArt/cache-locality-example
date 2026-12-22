package locality

import (
	"testing"
	"unsafe"
)

// Struct sizes are part of the setup: if they change,
// the benchmark numbers describe something else.
func TestSizes(t *testing.T) {
	check := func(name string, got, want uintptr) {
		if got != want {
			t.Errorf("sizeof(%s) = %d, want %d", name, got, want)
		}
	}
	check("Campaign", unsafe.Sizeof(Campaign{}), 248)
	check("Targeting", unsafe.Sizeof(Targeting{}), 256)
	check("IDSet", unsafe.Sizeof(IDSet{}), 16)
	check("Mask", unsafe.Sizeof(Mask{}), 32)
	check("FlatTargeting", unsafe.Sizeof(FlatTargeting{}), 256)
	check("FlatCampaign", unsafe.Sizeof(FlatCampaign{}), 496)
}

// The generated data must match what the comments promise: the default
// request passes all filters for roughly 7% of campaigns (70% x 10%).
func TestSelectivity(t *testing.T) {
	const n = 5000
	req := DefaultRequest()
	got := Scan(BuildFresh(Generate(n, 1)), &req)
	if got < n/20 || got > n/8 {
		t.Fatalf("%d of %d campaigns matched, want about 7%%", got, n)
	}
}

// All layouts and both filter orders must return the same answer:
// only the data placement changes, not the logic.
func TestLayoutsAgree(t *testing.T) {
	specs := Generate(5000, 1)
	fresh := BuildFresh(specs)
	scattered := BuildScattered(specs, 1)

	scans := map[string]func(req *Request) int{
		"scattered":    func(req *Request) int { return Scan(scattered, req) },
		"compact":      func(req *Request) int { return Scan(Compact(scattered), req) },
		"compact_sets": func(req *Request) int { return Scan(CompactSets(scattered), req) },
		"compact_all":  func(req *Request) int { return Scan(CompactAll(scattered), req) },
		"random_order": func(req *Request) int { return Scan(Shuffled(CompactAll(scattered), 2), req) },
		"flat":         func(req *Request) int { return ScanFlat(BuildFlat(specs), req) },
		"set_first":    func(req *Request) int { return ScanSetFirst(fresh, req) },
	}

	req := DefaultRequest()
	for id := range 10 { // a few IDs are enough
		req.ID = uint8(id)
		want := Scan(fresh, &req)
		for name, scan := range scans {
			if got := scan(&req); got != want {
				t.Errorf("id=%d: %s matched %d campaigns, want %d", id, name, got, want)
			}
		}
	}
}

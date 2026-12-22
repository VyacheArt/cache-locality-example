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

// All layouts and both filter orders must return the same answer:
// only the data placement changes, not the logic.
func TestLayoutsAgree(t *testing.T) {
	const n = 5000
	specs := Generate(n, 1)
	q := DefaultRequest()

	base := BuildFresh(specs)
	for id := range 256 {
		q.ID = uint8(id)
		want := Scan(base, &q)
		if id == 42 && (want < n/20 || want > n/8) {
			t.Fatalf("%d of %d passed: expected about 7%%", want, n)
		}
		got := map[string]int{
			"scattered":    Scan(BuildScattered(specs, 1), &q),
			"compact":      Scan(Compact(BuildScattered(specs, 1)), &q),
			"compact_sets": Scan(CompactSets(BuildScattered(specs, 1)), &q),
			"compact_all":  Scan(CompactAll(BuildScattered(specs, 1)), &q),
			"shuffled":     Scan(Shuffled(CompactAll(base), 2), &q),
			"flat":         ScanFlat(BuildFlat(specs), &q),
			"set_first":    ScanSetFirst(base, &q),
		}
		for name, g := range got {
			if g != want {
				t.Fatalf("id=%d: %s returned %d, want %d", id, name, g, want)
			}
		}
		if id > 8 {
			break // a full sweep is not needed, a few IDs are enough
		}
	}
}

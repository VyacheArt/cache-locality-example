package locality

import "math/rand/v2"

// Spec is the content of one campaign, independent of memory layout.
// Every layout is built from the same Specs, so all of them must produce
// the same scan result.
type Spec struct {
	ID        uint32
	Enabled   bool
	Formats   uint32
	MinBid    uint32
	MaxBid    uint32
	Countries Mask
	Allow     Mask
}

// Generate creates n deterministic campaigns.
// DefaultRequest passes the cheap filters in about 70% of cases
// and the set check in about 10%.
func Generate(n int, seed uint64) []Spec {
	rng := rand.New(rand.NewPCG(seed, 0xCAFE))
	specs := make([]Spec, n)
	for i := range specs {
		s := &specs[i]
		s.ID = uint32(i)
		s.Enabled = rng.IntN(100) < 95
		s.Formats = randBits32(rng, 90)
		s.MinBid = rng.Uint32N(100)
		s.MaxBid = 400 + rng.Uint32N(1600)
		s.Countries = randMask(rng, 90)
		s.Allow = randMask(rng, 10)
	}
	return specs
}

// DefaultRequest is the request the probabilities in Generate are tuned for.
func DefaultRequest() Request {
	return Request{ID: 42, Country: 7, Format: 3, Bid: 500}
}

func randBits32(rng *rand.Rand, percent int) uint32 {
	var v uint32
	for b := range 32 {
		if rng.IntN(100) < percent {
			v |= 1 << b
		}
	}
	return v
}

func randMask(rng *rand.Rand, percent int) Mask {
	var m Mask
	for b := range 256 {
		if rng.IntN(100) < percent {
			m[b>>6] |= 1 << (b & 63)
		}
	}
	return m
}

func fillTargeting(r *Targeting, s *Spec, set *IDSet) {
	r.Enabled = s.Enabled
	r.Formats = s.Formats
	r.MinBid = s.MinBid
	r.MaxBid = s.MaxBid
	r.Countries = s.Countries
	r.Allow = set
}

// BuildFresh is layout B: every object is a separate new(), but allocated
// strictly in traversal order. In a fresh heap the Go allocator places objects
// of one size class almost back to back, so this is the lucky case.
func BuildFresh(specs []Spec) []*Campaign {
	res := make([]*Campaign, len(specs))
	for i := range specs {
		s := &specs[i]
		mask := new(Mask)
		*mask = s.Allow
		set := &IDSet{bits: mask, n: 256}
		targetings := new(Targeting)
		fillTargeting(targetings, s, set)
		res[i] = &Campaign{Targeting: targetings, ID: s.ID}
	}
	return res
}

// BuildScattered is layout A: the same separate objects, but traversal order
// differs from allocation order. Campaign, Targeting, IDSet and Mask are
// shuffled independently of each other.
//
// In a live service perfectly ordinary things lead to this: sort.Slice on
// []*Campaign, building from a map, loading parts in different orders, reusing
// heap holes after GC. Here the scatter is created explicitly to keep the
// benchmark reproducible.
func BuildScattered(specs []Spec, seed uint64) []*Campaign {
	n := len(specs)
	rng := rand.New(rand.NewPCG(seed, 0xBEEF))

	campaigns := make([]*Campaign, n)
	targetings := make([]*Targeting, n)
	sets := make([]*IDSet, n)
	masks := make([]*Mask, n)
	for i := range n {
		campaigns[i] = new(Campaign)
		targetings[i] = new(Targeting)
		sets[i] = new(IDSet)
		masks[i] = new(Mask)
	}
	rng.Shuffle(n, func(i, j int) { campaigns[i], campaigns[j] = campaigns[j], campaigns[i] })
	rng.Shuffle(n, func(i, j int) { targetings[i], targetings[j] = targetings[j], targetings[i] })
	rng.Shuffle(n, func(i, j int) { sets[i], sets[j] = sets[j], sets[i] })
	rng.Shuffle(n, func(i, j int) { masks[i], masks[j] = masks[j], masks[i] })

	for i := range specs {
		s := &specs[i]
		*masks[i] = s.Allow
		*sets[i] = IDSet{bits: masks[i], n: 256}
		fillTargeting(targetings[i], s, sets[i])
		campaigns[i].Targeting = targetings[i]
		campaigns[i].ID = s.ID
	}
	return campaigns
}

// Compact is the production fix: copy Campaign and Targeting into two
// contiguous arrays in traversal order and hand out pointers to array elements.
// Types do not change and the pointer chain keeps its length.
// Set headers and masks stay where they were.
func Compact(src []*Campaign) []*Campaign {
	campaigns := make([]Campaign, len(src))
	targetings := make([]Targeting, len(src))
	res := make([]*Campaign, len(src))

	for i, c := range src {
		campaigns[i] = *c
		if c.Targeting != nil {
			targetings[i] = *c.Targeting
		}
		campaigns[i].Targeting = &targetings[i]
		res[i] = &campaigns[i]
	}
	return res
}

// CompactSets goes one step further: on top of Compact, the IDSet headers
// also move into a contiguous array. The masks stay scattered across the heap.
func CompactSets(src []*Campaign) []*Campaign {
	res := Compact(src)
	sets := make([]IDSet, len(res))
	for i, c := range res {
		sets[i] = *c.Targeting.Allow
		c.Targeting.Allow = &sets[i]
	}
	return res
}

// CompactAll takes the technique to the end: the masks go into a contiguous
// array too. All four pointer hops remain, but each one lands in adjacent
// memory.
func CompactAll(src []*Campaign) []*Campaign {
	res := CompactSets(src)
	masks := make([]Mask, len(res))
	for i, c := range res {
		masks[i] = *c.Targeting.Allow.bits
		c.Targeting.Allow.bits = &masks[i]
	}
	return res
}

// BuildFlat is layout D: []FlatCampaign, everything by value, no pointers.
func BuildFlat(specs []Spec) []FlatCampaign {
	res := make([]FlatCampaign, len(specs))
	for i := range specs {
		s := &specs[i]
		res[i].ID = s.ID
		r := &res[i].Targeting
		r.Enabled = s.Enabled
		r.Formats = s.Formats
		r.MinBid = s.MinBid
		r.MaxBid = s.MaxBid
		r.Countries = s.Countries
		r.Allow = s.Allow
	}
	return res
}

// Shuffled returns the same pointers in random traversal order.
// Used for layout E: the objects sit in one contiguous block, but are not
// visited in order.
func Shuffled(campaigns []*Campaign, seed uint64) []*Campaign {
	res := make([]*Campaign, len(campaigns))
	copy(res, campaigns)
	rng := rand.New(rand.NewPCG(seed, 0xF00D))
	rng.Shuffle(len(res), func(i, j int) { res[i], res[j] = res[j], res[i] })
	return res
}

// Package locality is a teaching example: how the memory layout of objects
// affects the speed of a pointer-chasing loop.
//
// On every campaign the hot loop follows this chain:
//
//	campaigns[i]       pointer, 8 bytes (the only thing stored contiguously)
//	  -> Campaign      248 bytes, the loop needs one field: the Targeting pointer
//	    -> Targeting   256 bytes, this is where the filters work
//	      -> IDSet     set header, 16 bytes
//	        -> Mask    bitmask, 32 bytes
package locality

// Mask is a set of IDs 0..255 stored as a bitmask.
type Mask [4]uint64

// Has reports whether id is in the set: word id/64, bit id%64.
func (m *Mask) Has(id uint8) bool { return m[id>>6]&(1<<(id&63)) != 0 }

// IDSet is a set header: the mask is a separate heap object.
type IDSet struct {
	bits *Mask
	n    int // capacity in IDs (256); the hot loop never reads it
}

func (s *IDSet) Has(id uint8) bool { return s.bits.Has(id) }

// Campaign is an ad campaign. The hot loop needs only its Targeting pointer;
// the other 240 bytes are payload read by other code.
type Campaign struct {
	Targeting *Targeting
	ID        uint32
	Priority  uint32
	_         [232]byte
}

// Targeting holds the campaign's targeting rules: who may see it.
// 256 bytes = 4 cache lines of 64 bytes.
// The fields the filters read sit in lines 0, 1 and 3; the blank fields stand
// in for everything the hot loop never touches.
type Targeting struct {
	// cache line 0
	Enabled bool
	Formats uint32
	MinBid  uint32
	MaxBid  uint32
	_       [48]byte
	// cache line 1
	Countries Mask
	_         [32]byte
	// cache line 2: nothing the filters read
	_ [64]byte
	// cache line 3
	Allow *IDSet
	_     [56]byte
}

// Request is what the targeting rules are matched against.
type Request struct {
	ID      uint8 // looked up in Allow; ~10% of campaigns pass
	Country uint8
	Format  uint8
	Bid     uint32
}

// Match applies the filters in the original order: cheap field checks first
// (each rejects 5-10%), the set check last (rejects 90%).
func (t *Targeting) Match(req *Request) bool {
	if !t.Enabled {
		return false
	}
	if t.Formats&(1<<req.Format) == 0 {
		return false
	}
	if req.Bid < t.MinBid || req.Bid > t.MaxBid {
		return false
	}
	if !t.Countries.Has(req.Country) {
		return false
	}
	return t.Allow.Has(req.ID)
}

// MatchSetFirst applies the same filters with the most selective one first.
// The result is the same, but 90% of campaigns are rejected before any other
// field is read.
func (t *Targeting) MatchSetFirst(req *Request) bool {
	if !t.Allow.Has(req.ID) {
		return false
	}
	if !t.Enabled {
		return false
	}
	if t.Formats&(1<<req.Format) == 0 {
		return false
	}
	if req.Bid < t.MinBid || req.Bid > t.MaxBid {
		return false
	}
	return t.Countries.Has(req.Country)
}

// Scan is the hot loop: walk all campaigns and count the matching ones.
func Scan(campaigns []*Campaign, req *Request) int {
	n := 0
	for _, c := range campaigns {
		if c.Targeting.Match(req) {
			n++
		}
	}
	return n
}

// ScanSetFirst is the same loop with the selective filter first.
func ScanSetFirst(campaigns []*Campaign, req *Request) int {
	n := 0
	for _, c := range campaigns {
		if c.Targeting.MatchSetFirst(req) {
			n++
		}
	}
	return n
}

// --- Flat variant: no pointers at all ---

// FlatTargeting has the same fields as Targeting, but the Allow set is embedded
// by value instead of sitting behind two pointers.
type FlatTargeting struct {
	Enabled   bool
	Formats   uint32
	MinBid    uint32
	MaxBid    uint32
	_         [48]byte
	Countries Mask
	_         [32]byte
	_         [64]byte
	Allow     Mask
	_         [32]byte
}

// FlatCampaign is a Campaign with its targeting embedded by value. Walking
// []FlatCampaign follows no pointers.
type FlatCampaign struct {
	ID        uint32
	Priority  uint32
	_         [232]byte
	Targeting FlatTargeting
}

// Match applies the same filters in the same order as Targeting.Match.
func (t *FlatTargeting) Match(req *Request) bool {
	if !t.Enabled {
		return false
	}
	if t.Formats&(1<<req.Format) == 0 {
		return false
	}
	if req.Bid < t.MinBid || req.Bid > t.MaxBid {
		return false
	}
	if !t.Countries.Has(req.Country) {
		return false
	}
	return t.Allow.Has(req.ID)
}

// ScanFlat is Scan for the flat layout.
func ScanFlat(campaigns []FlatCampaign, req *Request) int {
	n := 0
	for i := range campaigns {
		if campaigns[i].Targeting.Match(req) {
			n++
		}
	}
	return n
}

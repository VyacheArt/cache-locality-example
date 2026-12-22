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

func (m *Mask) Has(id uint8) bool { return m[id>>6]&(1<<(id&63)) != 0 }

// IDSet is a set header: the mask is a separate heap object.
type IDSet struct {
	bits *Mask
	n    int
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
// The fields the filters read sit in lines 0, 1 and 3.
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
	// cache line 2: cold fields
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
func (r *Targeting) Match(q *Request) bool {
	if !r.Enabled {
		return false
	}
	if r.Formats&(1<<q.Format) == 0 {
		return false
	}
	if q.Bid < r.MinBid || q.Bid > r.MaxBid {
		return false
	}
	if !r.Countries.Has(q.Country) {
		return false
	}
	return r.Allow.Has(q.ID)
}

// MatchSetFirst applies the same filters with the most selective one first.
// The result is the same; 90% of campaigns are rejected before other fields are read.
func (r *Targeting) MatchSetFirst(q *Request) bool {
	if !r.Allow.Has(q.ID) {
		return false
	}
	if !r.Enabled {
		return false
	}
	if r.Formats&(1<<q.Format) == 0 {
		return false
	}
	if q.Bid < r.MinBid || q.Bid > r.MaxBid {
		return false
	}
	return r.Countries.Has(q.Country)
}

// Scan is the hot loop: walk all campaigns and count the matching ones.
func Scan(campaigns []*Campaign, q *Request) int {
	n := 0
	for _, c := range campaigns {
		if c.Targeting.Match(q) {
			n++
		}
	}
	return n
}

// ScanSetFirst is the same loop with the selective filter first.
func ScanSetFirst(campaigns []*Campaign, q *Request) int {
	n := 0
	for _, c := range campaigns {
		if c.Targeting.MatchSetFirst(q) {
			n++
		}
	}
	return n
}

// --- Flat variant: no pointers at all ---

// FlatTargeting has the same fields as Targeting, but the set is embedded by value.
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

func (r *FlatTargeting) Match(q *Request) bool {
	if !r.Enabled {
		return false
	}
	if r.Formats&(1<<q.Format) == 0 {
		return false
	}
	if q.Bid < r.MinBid || q.Bid > r.MaxBid {
		return false
	}
	if !r.Countries.Has(q.Country) {
		return false
	}
	return r.Allow.Has(q.ID)
}

func ScanFlat(campaigns []FlatCampaign, q *Request) int {
	n := 0
	for i := range campaigns {
		if campaigns[i].Targeting.Match(q) {
			n++
		}
	}
	return n
}

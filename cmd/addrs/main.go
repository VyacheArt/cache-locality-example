// Command addrs shows where objects actually live in each layout: the
// addresses of the first campaigns in traversal order, and how often the
// next object ends up close to the previous one.
//
//	go run ./cmd/addrs
package main

import (
	"fmt"
	"unsafe"

	locality "cachelocality"
)

const (
	total = 33856 // campaigns per layout
	shown = 6     // rows printed per layout
	page  = 4096  // "close" means within one 4 KB page
)

func main() {
	fmt.Printf("sizeof: Campaign=%d  Targeting=%d  IDSet=%d  Mask=%d\n\n",
		unsafe.Sizeof(locality.Campaign{}), unsafe.Sizeof(locality.Targeting{}),
		unsafe.Sizeof(locality.IDSet{}), unsafe.Sizeof(locality.Mask{}))

	specs := locality.Generate(total, 1)

	// B goes first on purpose: it needs a heap nothing has been freed from yet.
	show("B. fresh: separate new() calls in traversal order", locality.BuildFresh(specs))

	scattered := locality.BuildScattered(specs, 1)
	show("A. scattered: separate new() calls, traversal order != allocation order", scattered)
	show("C. compact: Campaign and Targeting in contiguous arrays", locality.Compact(scattered))
}

// show prints the addresses of the first few campaigns and their targetings,
// with the distance from the previous object, then a summary for the whole set.
func show(title string, campaigns []*locality.Campaign) {
	fmt.Println(title)
	fmt.Println("    i   &Campaign            step   &Targeting           step")
	for i := range shown {
		fmt.Printf("  %3d   %#-14x %10s   %#-14x %10s\n", i,
			campaignAddr(campaigns, i), step(campaigns, i, campaignAddr),
			targetingAddr(campaigns, i), step(campaigns, i, targetingAddr))
	}
	fmt.Printf("  next object within 4 KB:  Campaign %.1f%%   Targeting %.1f%%\n\n",
		nearShare(campaigns, campaignAddr), nearShare(campaigns, targetingAddr))
}

// addrFunc returns the address of one object that belongs to campaign i.
type addrFunc func(campaigns []*locality.Campaign, i int) uintptr

func campaignAddr(campaigns []*locality.Campaign, i int) uintptr {
	return uintptr(unsafe.Pointer(campaigns[i]))
}

func targetingAddr(campaigns []*locality.Campaign, i int) uintptr {
	return uintptr(unsafe.Pointer(campaigns[i].Targeting))
}

// step formats the distance in bytes from object i-1 to object i.
func step(campaigns []*locality.Campaign, i int, addr addrFunc) string {
	if i == 0 {
		return ""
	}
	return fmt.Sprintf("%+d", distance(campaigns, i, addr))
}

// nearShare is the percentage of objects that lie within one page of their
// predecessor in traversal order: the range where hardware prefetching works.
func nearShare(campaigns []*locality.Campaign, addr addrFunc) float64 {
	near := 0
	for i := 1; i < len(campaigns); i++ {
		if d := distance(campaigns, i, addr); d > -page && d < page {
			near++
		}
	}
	return 100 * float64(near) / float64(len(campaigns)-1)
}

func distance(campaigns []*locality.Campaign, i int, addr addrFunc) int64 {
	return int64(addr(campaigns, i)) - int64(addr(campaigns, i-1))
}

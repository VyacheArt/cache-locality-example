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

const n = 33856

func main() {
	fmt.Printf("sizeof: Campaign=%d  Targeting=%d  IDSet=16  Mask=%d  FlatCampaign=%d\n\n",
		unsafe.Sizeof(locality.Campaign{}), unsafe.Sizeof(locality.Targeting{}),
		unsafe.Sizeof(locality.Mask{}), unsafe.Sizeof(locality.FlatCampaign{}))

	specs := locality.Generate(n, 1)
	show("B. fresh: separate new() calls in traversal order", locality.BuildFresh(specs))
	scattered := locality.BuildScattered(specs, 1)
	show("A. scattered: separate new() calls, traversal order != allocation order", scattered)
	show("C. compact: Campaign and Targeting in contiguous arrays", locality.Compact(scattered))
}

func show(title string, campaigns []*locality.Campaign) {
	fmt.Println(title)
	fmt.Println("    i   &Campaign     step        &Targeting    step")
	var prevI, prevR uintptr
	for i := range 6 {
		ai := uintptr(unsafe.Pointer(campaigns[i]))
		ar := uintptr(unsafe.Pointer(campaigns[i].Targeting))
		fmt.Printf("  %3d   %#x  %9s   %#x  %9s\n", i, ai, step(i, ai, prevI), ar, step(i, ar, prevR))
		prevI, prevR = ai, ar
	}

	// Share of traversal neighbours that lie within one page (4 KB): the
	// distance at which hardware prefetching works.
	nearI, nearR := 0, 0
	for i := 1; i < len(campaigns); i++ {
		if near(unsafe.Pointer(campaigns[i]), unsafe.Pointer(campaigns[i-1])) {
			nearI++
		}
		if near(unsafe.Pointer(campaigns[i].Targeting), unsafe.Pointer(campaigns[i-1].Targeting)) {
			nearR++
		}
	}
	total := float64(len(campaigns) - 1)
	fmt.Printf("  next object within 4 KB:  Campaign %.1f%%   Targeting %.1f%%\n\n",
		100*float64(nearI)/total, 100*float64(nearR)/total)
}

func step(i int, cur, prev uintptr) string {
	if i == 0 {
		return ""
	}
	return fmt.Sprintf("%+d", int64(cur)-int64(prev))
}

func near(a, b unsafe.Pointer) bool {
	d := int64(uintptr(a)) - int64(uintptr(b))
	return d > -4096 && d < 4096
}

// The standalone Research Engine has been retired and deprecated.
// Reusable components are migrated into Discovery Phase 2, and decision logic
// is migrated into Qualification Phase 3.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Println("The standalone Research Engine has been retired and deprecated.")
	fmt.Println("Please run 'cmd/discovery' for Phase 1 & 2 (Discovery & Enrichment) and 'cmd/qualify' for Phase 3 (Qualification).")
	os.Exit(0)
}

//go:build production

package main

import (
	"flag"
	"testing"
)

func TestProductionClientHasNoCaptureFlags(t *testing.T) {
	captureConfigFlags()
	if flag.Lookup("capture-dir") != nil || flag.Lookup("capture-interval") != nil {
		t.Fatal("production client registered developer capture flags")
	}
}

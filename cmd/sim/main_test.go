package main

import (
	"testing"

	"github.com/ignoxx/spaceminer/internal/simulation"
)

func TestSelectedSensitivityVariants(t *testing.T) {
	selected, err := selectedSensitivityVariants(simulation.DefaultConfig(), "range_-20pct,range_+20pct")
	if err != nil {
		t.Fatal(err)
	}
	if len(selected) != 2 || selected[0].name != "range_-20pct" || selected[1].name != "range_+20pct" {
		t.Fatalf("selected variants = %+v", selected)
	}
	if _, err := selectedSensitivityVariants(simulation.DefaultConfig(), "unknown"); err == nil {
		t.Fatal("unknown sensitivity variant was accepted")
	}
}

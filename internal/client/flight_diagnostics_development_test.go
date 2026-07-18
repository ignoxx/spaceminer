//go:build !production

package client

import (
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/movement"
)

func TestFlightCorrectionDiagnosticsExposeErrorAndAppliedDistance(t *testing.T) {
	now := time.Unix(1, 0)
	flight := Flight{State: movement.State{Speed: 120, UpdatedAt: now}}
	flight.Correct(movement.State{Position: movement.Point{X: 4}, Speed: 120, UpdatedAt: now}, now)
	got, available := flight.CorrectionDiagnostics()
	if !available || got.Kind != CorrectionGradual || got.ErrorDistance != 4 || got.AppliedDistance != 1 || got.Count != 1 {
		t.Fatalf("diagnostics = %+v, available=%v", got, available)
	}
}

//go:build !production

package client

import (
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/movement"
)

func TestFlightCorrectionDiagnosticsExposeErrorAndAppliedDistance(t *testing.T) {
	now := time.Unix(1, 0)
	flight := NewAuthoritativeFlight(movement.State{Speed: 120, UpdatedAt: now}, now)
	flight.ApplyAuthoritative(movement.State{Position: movement.Point{X: 40}, Speed: 120, UpdatedAt: now}, now)
	got, available := flight.CorrectionDiagnostics()
	if !available || got.Kind != CorrectionGradual || got.ErrorDistance != 40 || got.AppliedDistance != 4 || got.Count != 1 {
		t.Fatalf("diagnostics = %+v, available=%v", got, available)
	}
}

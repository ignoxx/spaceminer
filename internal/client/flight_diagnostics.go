package client

// CorrectionDiagnostics describes the latest local movement reconciliation.
// Development builds retain these values for the diagnostics overlay.
type CorrectionDiagnostics struct {
	ErrorDistance   float64
	AppliedDistance float64
	Kind            string
	Count           uint64
}

package client

// CorrectionKind is the closed set of local reconciliation outcomes.
type CorrectionKind string

const (
	CorrectionTolerated         CorrectionKind = "tolerated"
	CorrectionGradual           CorrectionKind = "gradual"
	CorrectionSevereSnap        CorrectionKind = "severe snap"
	CorrectionAuthoritativeIdle CorrectionKind = "authoritative idle"
)

// CorrectionDiagnostics describes the latest local movement reconciliation.
// Development builds retain these values for the diagnostics overlay.
type CorrectionDiagnostics struct {
	ErrorDistance   float64
	AppliedDistance float64
	Kind            CorrectionKind
	Count           uint64
}

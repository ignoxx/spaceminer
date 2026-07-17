//go:build !production

package client

type flightDiagnostics struct {
	correction CorrectionDiagnostics
}

func (f *Flight) recordCorrection(errorDistance, appliedDistance float64, kind CorrectionKind) {
	f.diagnostics.correction = CorrectionDiagnostics{
		ErrorDistance:   errorDistance,
		AppliedDistance: appliedDistance,
		Kind:            kind,
		Count:           f.diagnostics.correction.Count + 1,
	}
}

func (f *Flight) CorrectionDiagnostics() (CorrectionDiagnostics, bool) {
	return f.diagnostics.correction, true
}

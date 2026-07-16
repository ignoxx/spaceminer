//go:build production

package client

type flightDiagnostics struct{}

func (f *Flight) recordCorrection(_, _ float64, _ string) {}

func (f *Flight) CorrectionDiagnostics() (CorrectionDiagnostics, bool) {
	return CorrectionDiagnostics{}, false
}

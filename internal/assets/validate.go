// Package assets validates the loose client asset bundle.
package assets

import (
	"os"
	"path/filepath"
)

const PlaceholderReference = "placeholder://missing-visual"

type Resolution struct {
	Path        string
	Placeholder bool
	Report      string
}

// Resolve never returns an invisible reference. Missing visuals use the
// renderer's conspicuous crossed-box placeholder and include a report message.
func Resolve(root, logicalPath string) Resolution {
	path := filepath.Join(root, filepath.FromSlash(logicalPath))
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return Resolution{Path: PlaceholderReference, Placeholder: true, Report: "missing asset " + logicalPath + "; using explicit placeholder"}
	}
	return Resolution{Path: path}
}

// Report lists required logical asset paths that could not be loaded.
type Report struct {
	Missing []string
}

func (r Report) OK() bool { return len(r.Missing) == 0 }

// Validate checks required logical paths beneath root in stable input order.
func Validate(root string, required []string) Report {
	report := Report{}
	for _, logicalPath := range required {
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(logicalPath)))
		if err != nil || info.IsDir() {
			report.Missing = append(report.Missing, logicalPath)
		}
	}
	return report
}

// Package assets validates the loose client asset bundle.
package assets

import (
	"os"
	"path/filepath"
)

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

package assets

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestValidateReportsMissingAssetsInInputOrder(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "images", "station.png"), []byte("fixture"), 0o644); err != nil {
		t.Fatal(err)
	}

	report := Validate(root, []string{
		"images/ship.png",
		"images/station.png",
		"fonts/ui.ttf",
	})

	want := []string{"images/ship.png", "fonts/ui.ttf"}
	if !reflect.DeepEqual(report.Missing, want) {
		t.Fatalf("missing = %v, want %v", report.Missing, want)
	}
	if report.OK() {
		t.Fatal("report with missing assets unexpectedly passed")
	}
}

func TestResolveUsesExplicitPlaceholderForMissingVisual(t *testing.T) {
	resolution := Resolve(t.TempDir(), "ships/missing.png")
	if !resolution.Placeholder || resolution.Path != PlaceholderReference || resolution.Report == "" {
		t.Fatalf("Resolve() = %+v", resolution)
	}
}

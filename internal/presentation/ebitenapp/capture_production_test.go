//go:build production

package ebitenapp

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestProductionCaptureIsInert(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "must-not-exist")
	sink, err := newCaptureSink(CaptureConfig{Directory: directory, Interval: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(directory); !os.IsNotExist(err) {
		t.Fatalf("production capture created output directory: %v", err)
	}
}

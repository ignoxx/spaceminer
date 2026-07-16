//go:build !production

package main

import (
	"flag"
	"time"

	"github.com/ignoxx/spaceminer/internal/presentation/ebitenapp"
)

func captureConfigFlags() func() ebitenapp.CaptureConfig {
	directory := flag.String("capture-dir", "", "developer capture output directory; empty disables capture")
	interval := flag.Duration("capture-interval", 5*time.Second, "interval between developer capture checkpoints")
	return func() ebitenapp.CaptureConfig {
		return ebitenapp.CaptureConfig{Directory: *directory, Interval: *interval}
	}
}

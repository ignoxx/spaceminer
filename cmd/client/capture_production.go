//go:build production

package main

import "github.com/ignoxx/spaceminer/internal/presentation/ebitenapp"

func captureConfigFlags() func() ebitenapp.CaptureConfig {
	return func() ebitenapp.CaptureConfig { return ebitenapp.CaptureConfig{} }
}

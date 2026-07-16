//go:build production

package ebitenapp

import (
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/ignoxx/spaceminer/internal/movement"
)

type productionCaptureSink struct{}

func newCaptureSink(CaptureConfig) (captureSink, error)                            { return productionCaptureSink{}, nil }
func (productionCaptureSink) Action(string, map[string]any, time.Time)             {}
func (productionCaptureSink) Correction(movement.Point, movement.Point, time.Time) {}
func (productionCaptureSink) Draw(*ebiten.Image, *game, time.Time)                 {}
func (productionCaptureSink) Err() error                                           { return nil }
func (productionCaptureSink) Close() error                                         { return nil }

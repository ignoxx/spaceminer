package ebitenapp

import (
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/ignoxx/spaceminer/internal/movement"
)

// CaptureConfig enables sparse, agent-readable development captures.
// It is intentionally inert in production builds.
type CaptureConfig struct {
	Directory string
	Interval  time.Duration
}

type captureSink interface {
	Action(name string, details map[string]any, now time.Time)
	Correction(local, authoritative movement.Point, now time.Time)
	Draw(screen *ebiten.Image, game *game, now time.Time)
	Err() error
	Close() error
}

func (g *game) captureAction(name string, details map[string]any, now time.Time) {
	if g.capture != nil {
		g.capture.Action(name, details, now)
	}
}

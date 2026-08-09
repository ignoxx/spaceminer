package ebitenapp

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Quiet UI surfaces: opaque panels with a single accent edge. No grids, no
// brackets — the world stays visible and readable.

func drawQuietPanel(screen *ebiten.Image, panel rectangle, fill, stroke color.RGBA) {
	vector.FillRect(screen, panel.x, panel.y, panel.width, panel.height, fill, false)
	if stroke.A > 0 {
		vector.StrokeRect(screen, panel.x, panel.y, panel.width, panel.height, 1, stroke, true)
	}
}

func drawFloatingCard(screen *ebiten.Image, panel rectangle, fill, accent color.RGBA) {
	fill.A = min(fill.A, 235)
	vector.FillRect(screen, panel.x, panel.y, panel.width, panel.height, fill, false)
	vector.FillRect(screen, panel.x, panel.y, 3, panel.height, accent, false)
}

package ebitenapp

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/ignoxx/spaceminer/internal/session"
)

// Expedition shell: the world owns the screen. Vitals and context sit at the
// edges; the radial scope stays at the bottom; everything else is one overlay.

func (g *game) drawExpeditionContext(screen *ebiten.Image, p uiPalette, biome session.BiomeDefinition, docked bool) {
	if g.hasFocusedUI() {
		return
	}
	scale := responsiveTextScale(g.settings.TextScale, float32(g.width), 1200)
	right := float64(g.width) - 20
	y := 16.0
	if docked {
		drawTextRight(screen, fmt.Sprintf("%d credits", g.credits), right, y, .82*scale, p.cargo)
		y += 20
	}
	if name := biome.Name; name != "" {
		drawTextRight(screen, name, right, y, .68*scale, p.muted)
	}
}

func (g *game) drawKeyHints(screen *ebiten.Image, p uiPalette, l interfaceLayout) {
	if g.hasFocusedUI() {
		return
	}
	scale := .52 * responsiveTextScale(g.settings.TextScale, float32(g.width), 1100)
	hints := "Tab map  ·  H station  ·  F10 settings"
	if g.station != nil && g.station.Docked && !g.stationOpen {
		hints = "H open station  ·  " + hints
	}
	x := float64(l.FlightConsole.Bounds.x + l.FlightConsole.Bounds.width - 8)
	y := float64(l.FlightConsole.Bounds.y - 10)
	drawTextRight(screen, hints, x, y, scale, p.muted)
}

func drawSlimChatPanel(screen *ebiten.Image, r rectangle, p uiPalette) {
	fill := p.panel
	fill.A = 200
	vector.FillRect(screen, r.x, r.y, r.width, r.height, fill, false)
	vector.FillRect(screen, r.x, r.y, 2, r.height, p.cyanSoft, false)
}

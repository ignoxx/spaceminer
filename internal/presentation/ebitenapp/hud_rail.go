package ebitenapp

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/ignoxx/spaceminer/internal/presentation"
)

type hudControlIcon uint8

const (
	hudControlChat hudControlIcon = iota
	hudControlRadar
	hudControlMap
	hudControlSettings
	hudControlDiagnostics
)

func (g *game) drawHUDControls(screen *ebiten.Image, l interfaceLayout, p uiPalette) {
	drawHUDControl(screen, l.ChatToggle, hudControlChat, panelExpanded(g.settings, "chat"), p)
	drawHUDControl(screen, l.MinimapToggle, hudControlRadar, panelExpanded(g.settings, "minimap"), p)
	drawHUDControl(screen, l.MapButton, hudControlMap, g.worldMapOpen, p)
	drawHUDControl(screen, l.SettingsButton, hudControlSettings, g.settingsOpen, p)
	drawHUDControl(screen, l.DiagnosticsButton, hudControlDiagnostics, g.settings.Diagnostics, p)
}

func drawHUDControl(screen *ebiten.Image, r rectangle, icon hudControlIcon, active bool, p uiPalette) {
	stroke := p.muted
	fill := p.panel
	fill.A = 218
	if active {
		stroke = p.cyan
		fill = color.RGBA{R: 8, G: 34, B: 49, A: 238}
	}
	cut := float32(7)
	points := []presentation.Point{
		{X: r.x + cut, Y: r.y},
		{X: r.x + r.width, Y: r.y},
		{X: r.x + r.width, Y: r.y + r.height - cut},
		{X: r.x + r.width - cut, Y: r.y + r.height},
		{X: r.x, Y: r.y + r.height},
		{X: r.x, Y: r.y + cut},
	}
	fillHUDPolygon(screen, points, fill, p.cyanSoft)
	if active {
		vector.FillRect(screen, r.x, r.y+cut, 3, r.height-cut*2, p.cyan, false)
	}
	cx, cy := r.x+r.width/2, r.y+r.height/2
	switch icon {
	case hudControlChat:
		vector.StrokeRect(screen, cx-10, cy-8, 20, 14, 1.5, stroke, true)
		vector.StrokeLine(screen, cx-5, cy+6, cx-9, cy+11, 1.5, stroke, true)
		vector.StrokeLine(screen, cx-9, cy+11, cx, cy+6, 1.5, stroke, true)
		for i := float32(-5); i <= 5; i += 5 {
			vector.FillCircle(screen, cx+i, cy-1, 1.1, stroke, true)
		}
	case hudControlRadar:
		vector.StrokeCircle(screen, cx, cy, 11, 1.5, stroke, true)
		vector.StrokeCircle(screen, cx, cy, 3, 1.2, stroke, true)
		vector.StrokeLine(screen, cx, cy, cx+8, cy-7, 1.5, stroke, true)
	case hudControlMap:
		vector.StrokeLine(screen, cx-12, cy-9, cx-4, cy-12, 1.5, stroke, true)
		vector.StrokeLine(screen, cx-4, cy-12, cx+5, cy-8, 1.5, stroke, true)
		vector.StrokeLine(screen, cx+5, cy-8, cx+12, cy-11, 1.5, stroke, true)
		vector.StrokeLine(screen, cx-12, cy-9, cx-12, cy+10, 1.5, stroke, true)
		vector.StrokeLine(screen, cx+12, cy-11, cx+12, cy+8, 1.5, stroke, true)
		vector.StrokeLine(screen, cx-12, cy+10, cx-4, cy+7, 1.5, stroke, true)
		vector.StrokeLine(screen, cx-4, cy+7, cx+5, cy+11, 1.5, stroke, true)
		vector.StrokeLine(screen, cx+5, cy+11, cx+12, cy+8, 1.5, stroke, true)
	case hudControlSettings:
		vector.StrokeCircle(screen, cx, cy, 8, 1.7, stroke, true)
		vector.StrokeCircle(screen, cx, cy, 2.5, 1.3, stroke, true)
		for i := 0; i < 8; i++ {
			angle := float64(i) * math.Pi / 4
			vector.StrokeLine(screen,
				cx+9*float32(math.Cos(angle)), cy+9*float32(math.Sin(angle)),
				cx+13*float32(math.Cos(angle)), cy+13*float32(math.Sin(angle)),
				1.8, stroke, true,
			)
		}
	case hudControlDiagnostics:
		// A small scope/waveform distinguishes the developer surface from the
		// player-facing radar while still reading clearly at 44px.
		vector.StrokeRect(screen, cx-12, cy-9, 24, 18, 1.3, stroke, true)
		path := &vector.Path{}
		path.MoveTo(cx-9, cy+3)
		path.LineTo(cx-5, cy+3)
		path.LineTo(cx-2, cy-4)
		path.LineTo(cx+2, cy+6)
		path.LineTo(cx+5, cy-2)
		path.LineTo(cx+9, cy-2)
		options := &vector.DrawPathOptions{AntiAlias: true}
		options.ColorScale.ScaleWithColor(stroke)
		vector.StrokePath(screen, path, &vector.StrokeOptions{Width: 1.5, LineJoin: vector.LineJoinRound}, options)
		drawTextCentered(screen, "F3", float64(cx), float64(cy+11), .38, stroke)
	}
}

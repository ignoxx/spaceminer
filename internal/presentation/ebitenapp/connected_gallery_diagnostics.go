package ebitenapp

import (
	"fmt"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

type diagnosticsLayout struct {
	Panel, Close                  rectangle
	Overview, Timing, Environment rectangle
	Switches, Camera, CameraTrack rectangle
	Rows                          map[string]rectangle
	Unit                          float32
}

func diagnosticsPanelLayout(width, height int) diagnosticsLayout {
	u := min(float32(1), min((float32(width)-48)/464, (float32(height)-48)/840))
	if u <= 0 {
		u = 1
	}
	panel := rectangle{
		x:      float32(width) - 24 - 464*u,
		y:      24,
		width:  464 * u,
		height: 840 * u,
	}
	card := func(y, h float32) rectangle {
		return rectangle{x: panel.x + 20*u, y: panel.y + y*u, width: panel.width - 40*u, height: h * u}
	}
	l := diagnosticsLayout{
		Panel:       panel,
		Close:       rectangle{x: panel.x + panel.width - 56*u, y: panel.y + 18*u, width: 36 * u, height: 36 * u},
		Overview:    card(82, 106),
		Timing:      card(200, 126),
		Environment: card(338, 88),
		Switches:    card(438, 248),
		Camera:      card(698, 118),
		Rows:        make(map[string]rectangle),
		Unit:        u,
	}
	for i, id := range []string{"reduced", "background", "indicators", "radar", "feedback"} {
		l.Rows[id] = rectangle{
			x: l.Switches.x + 10*u, y: l.Switches.y + (38+39*float32(i))*u,
			width: l.Switches.width - 20*u, height: 34 * u,
		}
	}
	l.CameraTrack = rectangle{x: l.Camera.x + 14*u, y: l.Camera.y + 84*u, width: l.Camera.width - 28*u, height: 5 * u}
	return l
}

func (g *game) drawConnectedGalleryDiagnostics(screen *ebiten.Image, now time.Time) {
	l := diagnosticsPanelLayout(g.width, g.height)
	u := l.Unit
	textScale := g.settings.TextScale * float64(u)
	drawGallerySurface(screen, l.Panel, galleryPanelSurface())
	galleryText(screen, "LIVE TELEMETRY", l.Panel.x+20*u, l.Panel.y+18*u, galleryTitle, textScale, galleryTheme.Text)
	galleryText(screen, "Runtime presentation monitor", l.Panel.x+20*u, l.Panel.y+48*u, galleryCaption, textScale, galleryTheme.TextMuted)
	drawGalleryIconButton(screen, l.Close, adaptiveIconClose, false, true)

	drawGallerySurface(screen, l.Overview, gallerySurfaceStyle{fill: galleryTheme.CanvasRaised, border: galleryTheme.BorderQuiet, radius: 9 * u})
	messages, bytes := uint64(0), uint64(0)
	rtt := "OFFLINE"
	if g.session != nil {
		messages, bytes = g.session.InboundTraffic()
		if measured := g.session.RTT(); measured > 0 {
			rtt = strings.ToUpper(measured.Round(time.Millisecond).String())
		}
	}
	type metric struct{ label, value string }
	metrics := []metric{
		{"FRAME RATE", fmt.Sprintf("%.0f FPS", g.frame.FPS)},
		{"ROUND TRIP", rtt},
		{"VISIBLE", fmt.Sprintf("%d / %d", g.render.DrawnObjects, g.render.TotalObjects)},
		{"INBOUND", fmt.Sprintf("%d · %s", messages, diagnosticsBytes(bytes))},
	}
	cellW := (l.Overview.width - 28*u) / 2
	for i, metric := range metrics {
		column, row := float32(i%2), float32(i/2)
		cell := rectangle{x: l.Overview.x + 12*u + column*(cellW+4*u), y: l.Overview.y + 9*u + row*46*u, width: cellW, height: 42 * u}
		galleryText(screen, metric.label, cell.x, cell.y, galleryCaption, textScale, galleryTheme.TextMuted)
		galleryText(screen, galleryFitText(metric.value, cell.width, galleryHeading, textScale), cell.x, cell.y+18*u, galleryHeading, textScale, galleryTheme.Text)
	}

	drawGallerySurface(screen, l.Timing, gallerySurfaceStyle{fill: galleryTheme.CanvasRaised, border: galleryTheme.BorderQuiet, radius: 9 * u})
	galleryText(screen, "FRAME COMPOSITION", l.Timing.x+12*u, l.Timing.y+11*u, galleryLabel, textScale, galleryTheme.Text)
	timings := []metric{
		{"UPDATE", diagnosticsDuration(g.frame.Update)}, {"DRAW", diagnosticsDuration(g.frame.Draw)},
		{"WORLD", diagnosticsDuration(g.render.World)}, {"EFFECTS", diagnosticsDuration(g.render.Effects)},
		{"INTERFACE", diagnosticsDuration(g.render.UI)},
	}
	for i, timing := range timings {
		row := rectangle{x: l.Timing.x + 12*u, y: l.Timing.y + (34+17*float32(i))*u, width: l.Timing.width - 24*u, height: 16 * u}
		galleryTextVCenter(screen, timing.label, rectangle{row.x, row.y, row.width * .6, row.height}, galleryCaption, textScale, galleryTheme.TextMuted)
		galleryTextRightVCenter(screen, timing.value, rectangle{row.x + row.width*.6, row.y, row.width * .4, row.height}, galleryMono, textScale, galleryTheme.Accent)
	}

	drawGallerySurface(screen, l.Environment, gallerySurfaceStyle{fill: galleryTheme.CanvasRaised, border: galleryTheme.BorderQuiet, radius: 9 * u})
	galleryText(screen, "WORLD STATE", l.Environment.x+12*u, l.Environment.y+11*u, galleryLabel, textScale, galleryTheme.Text)
	biome := strings.ToUpper(strings.TrimSpace(g.currentBiomeID))
	if biome == "" {
		biome = "UNCHARTED"
	}
	worldRows := []metric{
		{"BIOME", biome},
		{"TRANSITION", fmt.Sprintf("FTL %.2f  ·  FLOW %.2f", g.worldTransition.ftlIntensity, g.worldTransition.flow)},
	}
	for i, rowData := range worldRows {
		row := rectangle{x: l.Environment.x + 12*u, y: l.Environment.y + (37+22*float32(i))*u, width: l.Environment.width - 24*u, height: 18 * u}
		galleryTextVCenter(screen, rowData.label, rectangle{row.x, row.y, row.width * .32, row.height}, galleryCaption, textScale, galleryTheme.TextMuted)
		galleryTextRightVCenter(screen, galleryFitText(rowData.value, row.width*.66, galleryMono, textScale), rectangle{row.x + row.width*.34, row.y, row.width * .66, row.height}, galleryMono, textScale, galleryTheme.Text)
	}

	drawGallerySurface(screen, l.Switches, gallerySurfaceStyle{fill: galleryTheme.CanvasRaised, border: galleryTheme.BorderQuiet, radius: 9 * u})
	galleryText(screen, "PRESENTATION SWITCHES", l.Switches.x+12*u, l.Switches.y+11*u, galleryLabel, textScale, galleryTheme.Text)
	switches := []struct {
		id, label string
		on        bool
	}{
		{"reduced", "CALM EFFECTS", g.settings.ReducedEffects},
		{"background", "STARFIELD", g.settings.SpaceBackground},
		{"indicators", "SHAPE CUES", g.settings.ColorblindIndicators},
		{"radar", "LOCAL SCAN", g.debugLegacyRadar},
		{"feedback", "MINING FEEDBACK", g.miningFeedback},
	}
	for _, item := range switches {
		row := l.Rows[item.id]
		hovered, pressed := galleryPointerState(row)
		fill, border := galleryTheme.SurfaceInteractive, galleryTheme.BorderQuiet
		if pressed {
			fill, border = galleryTheme.SurfacePressed, galleryTheme.Accent
		} else if hovered {
			fill, border = galleryTheme.SurfaceHover, galleryTheme.Border
		}
		drawGallerySurface(screen, row, galleryControlSurface(fill, border))
		galleryTextVCenter(screen, item.label, rectangle{row.x + 11*u, row.y, row.width - 76*u, row.height}, galleryLabel, textScale, galleryTheme.Text)
		target := float32(0)
		if item.on {
			target = 1
		}
		duration := 160 * time.Millisecond
		if g.settings.ReducedEffects {
			duration = 80 * time.Millisecond
		}
		progress := g.galleryAnimate("diagnostics-toggle:"+item.id, target, duration, now)
		drawGalleryToggle(screen, rectangle{x: row.x + row.width - 57*u, y: row.y + (row.height-20*u)/2, width: 46 * u, height: 20 * u}, progress, hovered)
	}

	drawGallerySurface(screen, l.Camera, gallerySurfaceStyle{fill: galleryTheme.CanvasRaised, border: galleryTheme.BorderQuiet, radius: 9 * u})
	galleryText(screen, "CAMERA RESPONSE", l.Camera.x+12*u, l.Camera.y+11*u, galleryLabel, textScale, galleryTheme.Text)
	galleryTextVCenter(screen, "FLIGHT LOOKAHEAD", rectangle{l.Camera.x + 12*u, l.Camera.y + 38*u, l.Camera.width * .55, 28 * u}, galleryCaption, textScale, galleryTheme.TextMuted)
	galleryTextRightVCenter(screen, fmt.Sprintf("%.2f", g.cameraLookahead), rectangle{l.Camera.x + l.Camera.width*.62, l.Camera.y + 38*u, l.Camera.width*.38 - 12*u, 28 * u}, galleryMono, textScale, galleryTheme.Accent)
	trackHover, _ := galleryPointerState(rectangle{x: l.CameraTrack.x, y: l.CameraTrack.y - 12*u, width: l.CameraTrack.width, height: 29 * u})
	drawGallerySlider(screen, l.CameraTrack, float32(g.cameraLookahead/.8), trackHover || g.diagnosticsSlider)
}

func (g *game) handleDiagnosticsPointer(x, y float32, pressed, down bool) bool {
	l := diagnosticsPanelLayout(g.width, g.height)
	if g.diagnosticsSlider {
		if down {
			g.setDiagnosticsCameraLookahead(x, l)
		} else {
			g.diagnosticsSlider = false
			g.persistSettings()
		}
		return true
	}
	if !l.Panel.contains(x, y) {
		return false
	}
	if !pressed {
		return true
	}
	if l.Close.contains(x, y) {
		g.settings.Diagnostics = false
		g.persistSettings()
		return true
	}
	for id, row := range l.Rows {
		if !row.contains(x, y) {
			continue
		}
		switch id {
		case "reduced":
			g.settings.ReducedEffects = !g.settings.ReducedEffects
		case "background":
			g.settings.SpaceBackground = !g.settings.SpaceBackground
		case "indicators":
			g.settings.ColorblindIndicators = !g.settings.ColorblindIndicators
		case "radar":
			g.debugLegacyRadar = !g.debugLegacyRadar
		case "feedback":
			g.miningFeedback = !g.miningFeedback
		}
		g.persistSettings()
		return true
	}
	trackHit := rectangle{x: l.CameraTrack.x, y: l.CameraTrack.y - 16*l.Unit, width: l.CameraTrack.width, height: 37 * l.Unit}
	if trackHit.contains(x, y) {
		g.diagnosticsSlider = true
		g.setDiagnosticsCameraLookahead(x, l)
	}
	return true
}

func (g *game) setDiagnosticsCameraLookahead(x float32, l diagnosticsLayout) {
	fraction := (x - l.CameraTrack.x) / max(float32(1), l.CameraTrack.width)
	g.cameraLookahead = float64(max(float32(0), min(float32(1), fraction))) * .8
}

func diagnosticsDuration(value time.Duration) string {
	if value <= 0 {
		return "0.00 MS"
	}
	return fmt.Sprintf("%.2f MS", float64(value)/float64(time.Millisecond))
}

func diagnosticsBytes(value uint64) string {
	if value < 1024 {
		return fmt.Sprintf("%d B", value)
	}
	if value < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(value)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(value)/(1024*1024))
}

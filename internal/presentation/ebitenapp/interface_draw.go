package ebitenapp

import (
	"fmt"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	text "github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/presentation"
	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

func (g *game) drawInterface(screen *ebiten.Image, p uiPalette, now time.Time, position movement.Point, biome session.BiomeDefinition) {
	l := layoutFor(g.width, g.height, g.settings.UIScale)
	// The console is one composed flight instrument: the radar is its visual
	// centre and the essential ship state wraps around it.
	if panelExpanded(g.settings, "minimap") {
		g.drawMinimap(screen, l.Minimap, p, position)
	}
	g.drawStatus(screen, l.Console, p, position, biome)
	if panelExpanded(g.settings, "chat") {
		g.drawChatPanel(screen, l.Chat, p)
	}
	g.drawHUDControls(screen, l, p)
	if g.worldMapOpen {
		g.drawWorldMap(screen, l.Map, p, position)
	}
	if g.settings.Diagnostics {
		g.drawDiagnostics(screen, l.Diagnostics, p)
	}
	if g.settingsOpen {
		g.drawSettings(screen, l.Map, p)
	}
	if g.stationOpen {
		g.drawStation(screen, l.Station, p)
	}
	// The post-expedition summary is its own docking modal and intentionally
	// renders above the station workspace if state arrives in the same frame.
	if g.returnSummaryOpen {
		g.drawReturnSummary(screen, l.Station, p)
	}
	if g.profileOpen {
		g.drawProfileOverlay(screen, l.Profile, p)
	}
	if g.controlsOpen {
		g.drawControls(screen, l.Controls, p)
	}
	g.drawNotifications(screen, l.Notifications, p, now)
}

func drawConsolePanel(screen *ebiten.Image, r rectangle, p uiPalette) {
	fill := p.panel
	fill.A = 218
	cut := min(float32(18), r.width*.05)
	fillHUDPolygon(screen, []presentation.Point{
		{X: r.x + cut, Y: r.y},
		{X: r.x + r.width, Y: r.y},
		{X: r.x + r.width, Y: r.y + r.height - cut},
		{X: r.x + r.width - cut, Y: r.y + r.height},
		{X: r.x, Y: r.y + r.height},
		{X: r.x, Y: r.y + cut},
	}, fill, p.cyanSoft)
	vector.FillRect(screen, r.x, r.y+cut, 3, r.height-cut*2, p.cyanSoft, false)
	vector.StrokeLine(screen, r.x+14, r.y+29, r.x+r.width-14, r.y+29, 1, p.cyanSoft, true)
}

func radiationStatus(position movement.Point, world session.WorldDefinition, exposure, resistance float64) string {
	distance := math.Hypot(position.X-world.StationX, position.Y-world.StationY)
	if distance <= world.SafeZoneRadius {
		return fmt.Sprintf("RADIATION SAFE  ·  %.0f GU TO HAZARD", max(0, world.SafeZoneRadius-distance))
	}
	if exposure <= resistance {
		return fmt.Sprintf("RADIATION SHIELDED  %.1f / %.1f", exposure, resistance)
	}
	return fmt.Sprintf("RADIATION HULL DAMAGE  %.1f / %.1f", exposure, resistance)
}

func (g *game) drawChatPanel(screen *ebiten.Image, r rectangle, p uiPalette) {
	drawConsolePanel(screen, r, p)
	textScale := responsiveTextScale(g.settings.TextScale, r.width, 680)
	drawText(screen, "COMMS  /  LOCAL", float64(r.x+14), float64(r.y+10), .92*textScale, p.cyan)
	muteRows := 0
	if g.chatAdministrator {
		muteRows = min(2, len(g.activeMutes))
	}
	muteHeight := muteRows * 22
	if muteRows > 0 {
		muteHeight += 22
	}
	count := int((r.height - 70 - float32(muteHeight)) / 24)
	start, end, clamped := chatWindow(len(g.chat), count, g.chatScroll)
	g.chatScroll = clamped
	for i, m := range g.chat[start:end] {
		marker := g.chatIdentityMarker(m.AccountId)
		drawText(screen, marker+m.DisplayName+": "+m.Text, float64(r.x+14), float64(r.y+38+float32(i)*22), .86*textScale, p.text)
	}
	if maxOffset := max(0, len(g.chat)-count); maxOffset > 0 {
		trackY := r.y + 37
		trackHeight := max(24, r.height-78-float32(muteHeight))
		thumbHeight := max(20, trackHeight*float32(count)/float32(len(g.chat)))
		progress := float32(g.chatScroll) / float32(maxOffset)
		thumbY := trackY + (trackHeight-thumbHeight)*(1-progress)
		vector.FillRect(screen, r.x+r.width-7, trackY, 2, trackHeight, p.cyanSoft, false)
		vector.FillRect(screen, r.x+r.width-8, thumbY, 4, thumbHeight, p.cyan, false)
	}
	composer := "Enter · chat"
	if g.chatTyping {
		composer = "> " + g.chatInput
	}
	drawText(screen, composer, float64(r.x+14), float64(r.y+r.height-25), .86*textScale, p.cyan)
	if g.chatAdministrator {
		drawText(screen, "ADMIN  ·  select identity  ·  M mute 10m  ·  U unmute  ·  L list", float64(r.x+190), float64(r.y+16), .78*textScale, p.amber)
		if muteRows > 0 {
			muteStart, muteEnd, page, pages := mutePageWindow(len(g.activeMutes), g.mutePage, 2)
			startY := r.y + r.height - 52 - float32(muteRows*22)
			drawText(screen, fmt.Sprintf("ACTIVE MUTES  %d/%d  ·  PgUp/PgDn", page+1, pages), float64(r.x+20), float64(startY), .78*textScale, p.amber)
			for i, mute := range g.activeMutes[muteStart:muteEnd] {
				marker := ""
				if mute.AccountId == g.moderationAccountID {
					marker = "ADMIN TARGET · "
				}
				drawText(screen, fmt.Sprintf("%s%s  ·  until %s", marker, mute.DisplayName, time.UnixMilli(mute.ExpiresAtMillis).Format("15:04")), float64(r.x+20), float64(startY+20+float32(i)*22), .82*textScale, p.text)
			}
		}
	}
}

type asteroidMinimapMarker uint8

const (
	asteroidMinimapAvailable asteroidMinimapMarker = iota
	asteroidMinimapDepleted
)

func minimapMarkerForAsteroid(state *spaceminerpb.AsteroidState) asteroidMinimapMarker {
	if asteroidIsDepleted(state) {
		return asteroidMinimapDepleted
	}
	return asteroidMinimapAvailable
}

func drawMinimapAsteroidMarker(screen *ebiten.Image, x, y, size float32, marker asteroidMinimapMarker, p uiPalette) {
	switch marker {
	case asteroidMinimapDepleted:
		vector.FillRect(screen, x-size, y-size, size*2, size*2, p.muted, false)
		vector.StrokeLine(screen, x-size, y-size, x+size, y+size, 1, p.panel, true)
		vector.StrokeLine(screen, x+size, y-size, x-size, y+size, 1, p.panel, true)
	default:
		vector.StrokeRect(screen, x-size, y-size, size*2, size*2, 2, p.amber, true)
	}
}

func minimapLegendLines(colorblind bool, availableWidth float32, scale float64) []string {
	if !colorblind {
		return []string{"NEARBY"}
	}
	candidates := [][]string{
		{"SHAPES  □ asteroid  ● player  ◇ station/destination"},
		{"SHAPES  □ asteroid  ● player", "◇ station / destination"},
		{"SHAPES", "□ asteroid  ● player", "◇ station / destination"},
	}
	face := activeFontRuntime.face(scale)
	for _, lines := range candidates {
		fits := true
		for _, line := range lines {
			width, _ := text.Measure(line, face, 0)
			if width > float64(availableWidth) {
				fits = false
				break
			}
		}
		if fits {
			return lines
		}
	}
	return candidates[len(candidates)-1]
}

func (g *game) drawWorldMap(screen *ebiten.Image, r rectangle, p uiPalette, player movement.Point) {
	drawReferenceCanvas(screen, r, rectangle{width: r.width, height: r.height}, &g.worldMapSurface, func(surface *ebiten.Image, reference rectangle) {
		g.drawWorldMapBase(surface, reference, p, player)
	})
}

func (g *game) drawMapMarkerInput(screen *ebiten.Image, l worldMapLayout, p uiPalette, s float64) {
	prompt := "LABEL: " + g.mapMarkerInput + "_"
	drawText(screen, prompt, float64(l.AddDestination.x), float64(l.AddDestination.y+l.AddDestination.height+10), s, p.text)
}

// drawReferenceCanvas composes a panel in local reference coordinates, clips
// every child to that canvas, then scales the complete result into its target.
func drawReferenceCanvas(screen *ebiten.Image, target, reference rectangle, surface **ebiten.Image, draw func(*ebiten.Image, rectangle)) {
	width, height := int(math.Ceil(float64(reference.width))), int(math.Ceil(float64(reference.height)))
	if *surface == nil || (*surface).Bounds().Dx() != width || (*surface).Bounds().Dy() != height {
		*surface = ebiten.NewImage(width, height)
	}
	(*surface).Clear()
	draw(*surface, reference)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(float64(target.width/reference.width), float64(target.height/reference.height))
	op.GeoM.Translate(float64(target.x), float64(target.y))
	screen.DrawImage(*surface, op)
}

func (g *game) drawWorldMapBase(screen *ebiten.Image, r rectangle, p uiPalette, player movement.Point) {
	l := worldMapPanelLayout(r)
	fillPanel(screen, r, p.panel, p.cyan)
	s := responsiveTextScale(g.settings.TextScale, r.width, 1440)
	drawText(screen, "PERSONAL MAP", float64(r.x+30), float64(r.y+22), 1.6*s, p.text)
	drawText(screen, "Explored space, saved locations, and straight-line autopilot", float64(r.x+30), float64(r.y+52), .9*s, p.muted)
	button(screen, l.Close, g.settings.Bindings["world_map"]+"  ·  CLOSE", true, p, s)
	button(screen, l.AddMarker, "ADD MARKER", !g.mapMarkerTyping, p, s)
	button(screen, l.AddDestination, "SAVE LOCATION", !g.mapMarkerTyping, p, s)
	_, _, hasSelection := g.selectedMapCoordinate()
	button(screen, l.Rename, "RENAME", hasSelection && !g.mapMarkerTyping, p, .78*s)
	button(screen, l.Delete, "DELETE", hasSelection && !g.mapMarkerTyping, p, .78*s)
	button(screen, l.ZoomIn, "+", true, p, 1.15*s)
	button(screen, l.ZoomOut, "−", true, p, 1.15*s)
	if g.mapMarkerTyping {
		g.drawMapMarkerInput(screen, l, p, s)
	}
	g.ensureWorldMapView()
	center, radius := g.mapViewCenter, g.mapViewRadius
	mapArea := l.MapArea
	vector.FillRect(screen, mapArea.x, mapArea.y, mapArea.width, mapArea.height, color.RGBA{R: 3, G: 11, B: 22, A: 255}, false)
	tileSize := g.session.Initial.ExplorationTileSize
	if tileSize <= 0 {
		tileSize = 250
	}
	for tile := range g.personalMap.Tiles {
		if tileRect, ok := revealedTileRect(tile, tileSize, center, radius, mapArea); ok {
			vector.FillRect(screen, tileRect.x, tileRect.y, tileRect.width, tileRect.height, p.cyanSoft, false)
			vector.StrokeRect(screen, tileRect.x, tileRect.y, tileRect.width, tileRect.height, 1, p.cyan, true)
		}
	}
	station := movement.Point{X: g.content.world.StationX, Y: g.content.world.StationY}
	if x, y, ok := projectMapPoint(station, center, radius, mapArea); ok {
		vector.StrokeRect(screen, x-7, y-7, 14, 14, 2, p.cyan, true)
	}
	if x, y, ok := projectMapPoint(player, center, radius, mapArea); ok {
		vector.FillCircle(screen, x, y, 7, p.text, true)
	}
	for _, v := range g.personalMap.Destinations {
		if x, y, ok := projectMapPoint(v.Point, center, radius, mapArea); ok {
			drawWaypointIcon(screen, presentation.Point{X: x, Y: y}, 8, p.amber, g.mapSelectedID == v.ID)
		}
	}
	for _, v := range g.personalMap.Markers {
		if x, y, ok := projectMapPoint(v.Point, center, radius, mapArea); ok {
			accent := p.text
			if strings.HasPrefix(v.ID, "death-") {
				accent = color.RGBA{R: 255, G: 76, B: 67, A: 255}
			}
			drawSavedLocationIcon(screen, x, y, 7, accent, g.mapSelectedID == v.ID)
		}
	}
	x := l.Biomes.x
	drawText(screen, "DISCOVERED BIOMES", float64(x), float64(l.Biomes.y), 1.0*s, p.cyan)
	biomeY := l.Biomes.y + 26
	maxBiomeRows := max(1, int((l.Biomes.height-26)/22))
	biomeRows := 0
	for _, biome := range g.content.biomes {
		if _, known := g.personalMap.Biomes[biome.ID]; known && biomeRows < maxBiomeRows {
			drawText(screen, elide(biome.Name, 26), float64(x), float64(biomeY), .95*s, p.text)
			biomeY += 22
			biomeRows++
		}
	}
	drawText(screen, "SAVED LOCATIONS", float64(x), float64(l.Destinations.y-30), 1.05*s, p.cyan)
	destinations := sortedCoordinates(g.personalMap.SavedCoordinates())
	maxDestinationRows := max(0, int(l.Destinations.height/34))
	for i, v := range destinations[:min(len(destinations), maxDestinationRows)] {
		accent := p.text
		prefix := "◇"
		if v.ID == g.mapSelectedID {
			accent = p.amber
			prefix = "◆"
		}
		drawText(screen, elide(fmt.Sprintf("%s %s  [%.0f, %.0f]", prefix, v.Label, v.Point.X, v.Point.Y), 31), float64(x), float64(l.Destinations.y+float32(i)*34), s, accent)
	}
	drawText(screen, "◇ saved location  ⊕ marker  □ station · select twice to navigate · wheel zooms", float64(l.Legend.x), float64(l.Legend.y), s, p.muted)
}

func drawSavedLocationIcon(screen *ebiten.Image, x, y, size float32, accent color.RGBA, selected bool) {
	width := float32(1.6)
	if selected {
		width = 2.8
		vector.StrokeCircle(screen, x, y, size+4, 1, accent, true)
	}
	vector.StrokeCircle(screen, x, y-size*.2, size*.55, width, accent, true)
	vector.StrokeLine(screen, x, y+size*.35, x, y+size, width, accent, true)
	vector.StrokeLine(screen, x-size*.38, y+size*.72, x+size*.38, y+size*.72, width, accent, true)
}

func revealedTileRect(tile exploration.Tile, tileSize float64, center movement.Point, radius float64, area rectangle) (rectangle, bool) {
	minPoint := movement.Point{X: float64(tile.X) * tileSize, Y: float64(tile.Y) * tileSize}
	maxPoint := movement.Point{X: minPoint.X + tileSize, Y: minPoint.Y + tileSize}
	x1, y1, _ := projectMapPoint(minPoint, center, radius, area)
	x2, y2, _ := projectMapPoint(maxPoint, center, radius, area)
	tileRect := rectangle{
		x:      min(x1, x2),
		y:      min(y1, y2),
		width:  float32(math.Abs(float64(x2 - x1))),
		height: float32(math.Abs(float64(y2 - y1))),
	}
	left := max(tileRect.x, area.x)
	top := max(tileRect.y, area.y)
	right := min(tileRect.x+tileRect.width, area.x+area.width)
	bottom := min(tileRect.y+tileRect.height, area.y+area.height)
	if right <= left || bottom <= top {
		return rectangle{}, false
	}
	// Preserve the exact intersection. Reapplying the old two-pixel minimum
	// after clipping could extend an edge tile beyond the map viewport.
	return rectangle{x: left, y: top, width: right - left, height: bottom - top}, true
}

func projectMapPoint(point, center movement.Point, radius float64, area rectangle) (float32, float32, bool) {
	dx, dy := (point.X-center.X)/radius, (point.Y-center.Y)/radius
	x := area.x + area.width/2 + float32(dx)*area.width/2
	y := area.y + area.height/2 + float32(dy)*area.height/2
	return x, y, math.Abs(dx) <= 1 && math.Abs(dy) <= 1
}

func (g *game) drawDiagnostics(screen *ebiten.Image, r rectangle, p uiPalette) {
	fillPanel(screen, r, p.panel, p.muted)
	messages, bytes := g.session.InboundTraffic()
	correction := "unavailable in production"
	if flight := g.flights[g.session.Initial.World.PlayerShipID]; flight != nil {
		if value, available := flight.CorrectionDiagnostics(); available {
			correction = fmt.Sprintf("#%d %s  error %.2f GU  applied %.2f GU", value.Count, value.Kind, value.ErrorDistance, value.AppliedDistance)
		}
	}
	lines := diagnosticLines(g.frame.FPS, g.frame.Update, g.frame.Draw, g.session.RTT(), messages, bytes, len(g.flights)+len(g.asteroids), g.session.Initial.Content.Version, correction)
	textScale := responsiveTextScale(g.settings.TextScale, r.width, 430)
	step := diagnosticLineStep(r.height, len(lines))
	for i, line := range lines {
		drawText(screen, line, float64(r.x+18), float64(r.y+12+float32(i)*step), .95*textScale, p.text)
	}
}

func (g *game) drawNotifications(screen *ebiten.Image, area rectangle, p uiPalette, now time.Time) {
	rects := notificationRects(area, len(g.notifications))
	visible := g.notifications[len(g.notifications)-len(rects):]
	for i, n := range visible {
		drawNotificationCard(screen, rects[i], n.Kind, n.Message, p, responsiveTextScale(g.settings.TextScale, area.width, 470))
	}
}

func drawNotificationCard(screen *ebiten.Image, r rectangle, kind notificationKind, message string, p uiPalette, scale float64) {
	vector.FillRect(screen, r.x, r.y, r.width, r.height, p.panel, false)
	drawText(screen, string(kind), float64(r.x+20), float64(r.y+10), .9*scale, p.amber)
	drawText(screen, message, float64(r.x+20), float64(r.y+32), scale, p.text)
}

func (g *game) drawSettings(screen *ebiten.Image, r rectangle, p uiPalette) {
	r = rectangle{x: r.x + r.width*.25, y: r.y + 80, width: r.width * .5, height: r.height - 160}
	fillPanel(screen, r, p.panel, p.cyan)
	drawText(screen, "LOCAL SETTINGS", float64(r.x+28), float64(r.y+24), 1.5*g.settings.TextScale, p.text)
	lines := []string{fmt.Sprintf("VSync: %t", g.settings.VSync), fmt.Sprintf("Audio: %.0f%%", g.settings.MasterVolume*100), fmt.Sprintf("UI scale: %.0f%%", g.settings.UIScale*100), fmt.Sprintf("Text size: %.0f%%", g.settings.TextScale*100), fmt.Sprintf("Reduced effects: %t", g.settings.ReducedEffects), fmt.Sprintf("Space background: %t", g.settings.SpaceBackground), "Background detail: " + backgroundQualityLabel(g.settings.BackgroundQuality), fmt.Sprintf("Shape indicators: %t", g.settings.ColorblindIndicators), fmt.Sprintf("Chat panel: %t", g.settings.Panels["chat"]), fmt.Sprintf("Minimap panel: %t", g.settings.Panels["minimap"]), "Station binding: " + g.settings.Bindings["station"] + "  (click)", "Map binding: " + g.settings.Bindings["world_map"] + "  (click)", "Diagnostics binding: " + g.settings.Bindings["diagnostics"] + "  (click)", "Mine binding: " + g.settings.Bindings["mine"] + "  (click)", "Cancel binding: " + g.settings.Bindings["cancel_autopilot"] + "  (click)", "Settings binding: " + g.settings.Bindings["settings"] + "  (click)", "Controls binding: " + g.settings.Bindings["controls"] + "  (click)", g.bindingFeedback, "Window position and size save on exit."}
	step := settingsRowStep(r)
	for i, line := range lines {
		drawText(screen, line, float64(r.x+28), float64(r.y+82+float32(i)*step), 1.05*g.settings.TextScale, p.text)
	}
}

func settingsRowStep(r rectangle) float32 { return max(22, min(44, (r.height-100)/19)) }

func (g *game) drawControls(screen *ebiten.Image, r rectangle, p uiPalette) {
	fillPanel(screen, r, p.panel, p.cyan)
	drawText(screen, "DEVELOPMENT CONTROLS", float64(r.x+30), float64(r.y+24), 1.5*g.settings.TextScale, p.text)
	button(screen, controlsCloseRect(r), "CLOSE", true, p, g.settings.TextScale)
	lines := controlReference(g.settings)
	step := max(float32(28), min(float32(38), (r.height-110)/float32(len(lines))))
	for i, line := range lines {
		y := r.y + 84 + float32(i)*step
		drawText(screen, line.Input, float64(r.x+32), float64(y), 1.02*g.settings.TextScale, p.cyan)
		drawText(screen, line.Action, float64(r.x+r.width*.38), float64(y), 1.02*g.settings.TextScale, p.text)
	}
}

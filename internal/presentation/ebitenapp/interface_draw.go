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
	// The bottom console owns the only live navigation scope. Its side rails
	// carry essential ship and expedition state without competing with the
	// world or creating a second minimap elsewhere on the flight HUD.
	g.drawBottomFlightConsole(screen, l.FlightConsole, p, now, position, biome)
	if label, available := g.stationAccess(); available && !g.stationOpen && !g.worldMapOpen && !g.returnSummaryOpen {
		drawTextCentered(screen, label, float64(l.FlightConsole.Bounds.x+l.FlightConsole.Bounds.width/2), float64(l.FlightConsole.Bounds.y-18), .58*responsiveTextScale(g.settings.TextScale, l.FlightConsole.Bounds.width, 900), p.cyan)
	}
	if panelExpanded(g.settings, "chat") {
		g.drawChatPanel(screen, l.Chat, p)
	}
	g.drawHUDControls(screen, l, p)
	// Transient awards belong to flight feedback. Focused workspaces keep the
	// durable recent-progress journal visible instead of stacking a notification
	// card over another interaction surface.
	if !g.hasFocusedUI() {
		g.drawNotifications(screen, l.Notifications, p, now)
	}
	if g.worldMapOpen {
		g.drawWorldMap(screen, l.Map, p, position)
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
	if g.deathNoticeOpen {
		g.drawDeathNotice(screen, l.Station, p)
	}
	if g.profileOpen {
		g.drawProfileOverlay(screen, l.Profile, p)
	}
	if g.controlsOpen {
		g.drawControls(screen, l.Controls, p)
	}
}

func drawConsolePanel(screen *ebiten.Image, r rectangle, p uiPalette) {
	fill := p.panel
	fill.A = 164
	stroke := p.cyanSoft
	stroke.A = 150
	cut := min(float32(18), r.width*.05)
	fillHUDPolygon(screen, []presentation.Point{
		{X: r.x + cut, Y: r.y},
		{X: r.x + r.width, Y: r.y},
		{X: r.x + r.width, Y: r.y + r.height - cut},
		{X: r.x + r.width - cut, Y: r.y + r.height},
		{X: r.x, Y: r.y + r.height},
		{X: r.x, Y: r.y + cut},
	}, fill, stroke)
	vector.FillRect(screen, r.x, r.y+cut, 2, r.height-cut*2, stroke, false)
	vector.StrokeLine(screen, r.x+14, r.y+29, r.x+r.width-14, r.y+29, 1, stroke, true)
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
	if g.chatRejection != "" {
		drawText(screen, elide("CHAT BLOCKED  "+g.chatRejection, 58), float64(r.x+14), float64(r.y+r.height-47), .78*textScale, p.amber)
	}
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

func (g *game) drawRecoveryOverlay(screen *ebiten.Image, p uiPalette) {
	overlay := color.RGBA{R: 3, G: 10, B: 20, A: 228}
	vector.FillRect(screen, 0, 0, float32(g.width), float32(g.height), overlay, false)
	cx, cy := float64(g.width)/2, float64(g.height)/2
	drawTextCentered(screen, "WORLD SYNCHRONIZATION", cx, cy-42, 1.35*g.settings.TextScale, p.cyan)
	drawTextCentered(screen, "Authoritative state is recovering. Flight input is paused.", cx, cy+4, .82*g.settings.TextScale, p.text)
	drawTextCentered(screen, "Global comms remain available  ·  please hold", cx, cy+34, .72*g.settings.TextScale, p.muted)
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
	drawUIModalBackdrop(screen, float32(g.width), float32(g.height))
	drawReferenceCanvas(screen, r, rectangle{width: r.width, height: r.height}, &g.worldMapSurface, func(surface *ebiten.Image, reference rectangle) {
		g.drawWorldMapBase(surface, reference, p, player)
	})
}

func (g *game) drawMapMarkerInput(screen *ebiten.Image, l worldMapLayout, p uiPalette, s float64) {
	prompt := "LABEL: " + g.mapMarkerInput + "_"
	drawTextRight(screen, prompt, float64(l.Close.x-16), float64(l.SaveLocation.y+l.SaveLocation.height+9), s, p.text)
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
	drawText(screen, "NAVIGATION ARCHIVE", float64(r.x+30), float64(r.y+20), 1.55*s, p.text)
	drawText(screen, "PERSONAL MAP  /  EXPLORED SPACE", float64(r.x+30), float64(r.y+52), .78*s, p.cyan)
	button(screen, l.Close, g.settings.Bindings["world_map"]+"  ·  CLOSE", true, p, s)
	button(screen, l.SaveLocation, "SAVE CURRENT", !g.mapMarkerTyping, p, s)
	_, _, hasSelection := g.selectedMapCoordinate()
	button(screen, l.Rename, "RENAME", hasSelection && !g.mapMarkerTyping, p, .78*s)
	button(screen, l.Delete, "DELETE", hasSelection && !g.mapMarkerTyping, p, .78*s)
	if g.mapMarkerTyping {
		g.drawMapMarkerInput(screen, l, p, s)
	}
	g.ensureWorldMapView()
	center, radius := g.mapViewCenter, g.mapViewRadius
	mapArea := l.MapArea
	vector.FillRect(screen, mapArea.x, mapArea.y, mapArea.width, mapArea.height, color.RGBA{R: 3, G: 11, B: 22, A: 255}, false)
	tileSize := g.explorationTileSize()
	// Explored space should read as an owned area without becoming a second
	// opaque panel. A quieter fill keeps the player marker and saved locations
	// legible when a zoomed-out map collapses many tiles into one bucket.
	mapTileFill := color.RGBA{R: 8, G: 43, B: 58, A: 255}
	mapTileStroke := p.cyan
	mapTileStroke.A = 178
	requestedBucketSize := mapTileBucketSize(len(g.personalMap.Tiles), tileSize, radius, mapArea)
	if g.mapTileGroupRevision != g.mapRevision || g.mapTileGroupRequestedSize != requestedBucketSize || (len(g.mapTileGroups) == 0 && len(g.personalMap.Tiles) > 0) {
		g.mapTileGroupRequestedSize = requestedBucketSize
		g.mapTileGroupSize, g.mapTileGroups = boundedMapTileGroups(g.personalMap.Tiles, requestedBucketSize)
		g.mapTileGroupRevision = g.mapRevision
	}
	bucketSize := g.mapTileGroupSize
	if bucketSize <= 0 {
		bucketSize = 1
	}
	for _, tile := range g.mapTileGroups {
		if bucketSize > 1 {
			tile = exploration.Tile{X: tile.X * bucketSize, Y: tile.Y * bucketSize}
		}
		if tileRect, ok := revealedTileRect(tile, tileSize*float64(bucketSize), center, radius, mapArea); ok {
			vector.FillRect(screen, tileRect.x, tileRect.y, tileRect.width, tileRect.height, mapTileFill, false)
			if bucketSize == 1 {
				vector.StrokeRect(screen, tileRect.x, tileRect.y, tileRect.width, tileRect.height, 1, mapTileStroke, true)
			}
		}
	}
	station := movement.Point{X: g.content.world.StationX, Y: g.content.world.StationY}
	if x, y, ok := projectMapPoint(station, center, radius, mapArea); ok {
		vector.StrokeRect(screen, x-7, y-7, 14, 14, 2, p.cyan, true)
	}
	// Locations and travel intent render first so the player craft is always
	// the topmost navigation reference when symbols overlap.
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
	if x, y, ok := projectMapPoint(player, center, radius, mapArea); ok {
		vector.FillCircle(screen, x, y, 7, p.text, true)
		vector.StrokeCircle(screen, x, y, 11, 1, p.cyan, true)
	}
	// The map surface is painted after the panel controls, so draw its zoom
	// controls last to keep them above the explored-tile canvas.
	button(screen, l.ZoomIn, "+", true, p, 1.15*s)
	button(screen, l.ZoomOut, "−", true, p, 1.15*s)
	button(screen, l.ResetView, "FIT MAP", true, p, .72*s)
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
	drawText(screen, "SAVED LOCATIONS", float64(x), float64(l.Rename.y-40), 1.05*s, p.cyan)
	drawText(screen, "Click a map pin to engage autopilot", float64(x), float64(l.Rename.y-20), .66*s, p.muted)
	destinations := sortedCoordinates(g.personalMap.SavedCoordinates())
	maxDestinationRows := max(0, int(l.Destinations.height/34))
	for i, v := range destinations[:min(len(destinations), maxDestinationRows)] {
		accent := p.text
		prefix := "⌖"
		if v.ID == g.mapSelectedID {
			accent = p.amber
			prefix = "◉"
		}
		drawText(screen, elide(fmt.Sprintf("%s %s  [%.0f, %.0f]", prefix, v.Label, v.Point.X, v.Point.Y), 31), float64(x), float64(l.Destinations.y+float32(i)*34), s, accent)
	}
	drawText(screen, "⌖ saved location   □ station   ● you   ·   click location to navigate   ·   wheel or +/− to zoom", float64(l.Legend.x), float64(l.Legend.y), .76*s, p.muted)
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
	fill := p.panel
	fill.A = 244
	vector.FillRect(screen, r.x, r.y, r.width, r.height, fill, false)
	vector.FillRect(screen, r.x, r.y, 3, r.height, notificationAccent(kind, p), false)
	drawText(screen, notificationGlyph(kind)+"  "+string(kind), float64(r.x+14), float64(r.y+7), .62*scale, notificationAccent(kind, p))
	drawText(screen, elide(message, max(18, int(r.width/8))), float64(r.x+14), float64(r.y+25), .84*scale, p.text)
}

func notificationGlyph(kind notificationKind) string {
	switch kind {
	case notificationAchievement:
		return "+"
	case notificationTitle:
		return "*"
	case notificationShip:
		return ">"
	case notificationDiscovery, notificationCollection:
		return "·"
	default:
		return "!"
	}
}

func notificationAccent(kind notificationKind, p uiPalette) color.RGBA {
	if kind == notificationDiscovery || kind == notificationCollection {
		return p.cyan
	}
	return p.amber
}

func (g *game) drawSettings(screen *ebiten.Image, r rectangle, p uiPalette) {
	l := settingsPanelLayout(r)
	drawUIModalBackdrop(screen, float32(g.width), float32(g.height))
	fillPanel(screen, l.Panel, p.panel, p.cyan)
	vector.FillRect(screen, l.Panel.x, l.Panel.y, 5, l.Panel.height, p.cyan, false)
	s := responsiveTextScale(g.settings.TextScale, l.Panel.width, 1040)
	drawText(screen, "FLIGHT SYSTEMS", float64(l.Panel.x+30), float64(l.Panel.y+22), 1.55*s, p.text)
	drawText(screen, "LOCAL CONFIGURATION  /  CHANGES SAVE AUTOMATICALLY", float64(l.Panel.x+30), float64(l.Panel.y+54), .68*s, p.muted)
	button(screen, l.Close, "CLOSE", true, p, .8*s)
	drawSettingsColumn(screen, l.Display, "DISPLAY + AUDIO", "Rendering and atmosphere", p, s)
	drawSettingsColumn(screen, l.Interface, "INTERFACE", "Readability and access", p, s)
	drawSettingsColumn(screen, l.Controls, "FLIGHT CONTROLS", "Click a keycap to rebind", p, s)

	drawSettingChoice(screen, l.Rows["vsync"], "VERTICAL SYNC", onOff(g.settings.VSync), p, s)
	drawSettingSlider(screen, l.Rows["volume"], "MASTER AUDIO", settingsSliderFraction("volume", g.settings.MasterVolume), settingsPercent(g.settings.MasterVolume), p, s)
	drawSettingChoice(screen, l.Rows["background"], "SPACE BACKGROUND", onOff(g.settings.SpaceBackground), p, s)
	drawSettingChoice(screen, l.Rows["quality"], "BACKGROUND DETAIL", strings.ToUpper(backgroundQualityLabel(g.settings.BackgroundQuality)), p, s)
	drawSettingChoice(screen, l.Rows["reduced"], "REDUCED EFFECTS", onOff(g.settings.ReducedEffects), p, s)

	drawSettingSlider(screen, l.Rows["ui_scale"], "HUD SCALE", settingsSliderFraction("ui_scale", g.settings.UIScale), settingsPercent(g.settings.UIScale), p, s)
	drawSettingSlider(screen, l.Rows["text_scale"], "TEXT SCALE", settingsSliderFraction("text_scale", g.settings.TextScale), settingsPercent(g.settings.TextScale), p, s)
	drawSettingChoice(screen, l.Rows["indicators"], "SHAPE INDICATORS", onOff(g.settings.ColorblindIndicators), p, s)
	drawSettingChoice(screen, l.Rows["chat"], "COMMS PANEL", onOff(panelExpanded(g.settings, "chat")), p, s)

	for _, action := range []string{"lock_heading", "mine", "world_map", "cancel_autopilot", "station", "diagnostics", "settings", "controls"} {
		drawBindingChoice(screen, l.Rows[action], settingActionLabel(action), g.settings.Bindings[action], g.rebindingAction == action, p, s)
	}
	feedback := g.bindingFeedback
	if feedback == "" {
		feedback = "Drag the sliders · select any other setting to change it"
	}
	drawText(screen, elide(feedback, 86), float64(l.Panel.x+30), float64(l.Panel.y+l.Panel.height-24), .68*s, p.muted)
}

func onOff(value bool) string {
	if value {
		return "ON"
	}
	return "OFF"
}

func settingsPercent(value float64) string {
	return fmt.Sprintf("%.0f%%", value*100)
}

func settingActionLabel(action string) string {
	return map[string]string{
		"lock_heading": "LOCK FLIGHT HEADING", "mine": "MINING LASERS", "world_map": "PERSONAL MAP",
		"cancel_autopilot": "CANCEL AUTOPILOT", "station": "STATION LINK", "diagnostics": "DIAGNOSTICS",
		"settings": "SETTINGS", "controls": "CONTROL REFERENCE",
	}[action]
}

func drawSettingsColumn(screen *ebiten.Image, r rectangle, title, subtitle string, p uiPalette, scale float64) {
	fill := p.panel
	fill.A = 152
	vector.FillRect(screen, r.x, r.y, r.width, r.height, fill, false)
	vector.StrokeRect(screen, r.x, r.y, r.width, r.height, 1, p.cyanSoft, false)
	drawText(screen, title, float64(r.x+12), float64(r.y+12), .82*scale, p.cyan)
	drawText(screen, subtitle, float64(r.x+12), float64(r.y+31), .58*scale, p.muted)
}

func drawSettingChoice(screen *ebiten.Image, r rectangle, label, value string, p uiPalette, scale float64) {
	drawUISettingRow(screen, newUISettingRow(r, label, value, p, scale))
}

func drawSettingSlider(screen *ebiten.Image, r rectangle, label string, fraction float64, value string, p uiPalette, scale float64) {
	row := newUISettingRow(r, label, value, p, scale)
	row.HasMeter = true
	row.HasSlider = true
	row.MeterFraction = fraction
	drawUISettingRow(screen, row)
}

func drawBindingChoice(screen *ebiten.Image, r rectangle, label, binding string, listening bool, p uiPalette, scale float64) {
	row := newUISettingRow(r, label, binding, p, scale)
	row.Listening = listening
	if listening {
		row.Value = "PRESS KEY"
	}
	drawUISettingRow(screen, row)
}

func (g *game) drawControls(screen *ebiten.Image, r rectangle, p uiPalette) {
	drawUIModalBackdrop(screen, float32(g.width), float32(g.height))
	fillPanel(screen, r, p.panel, p.cyan)
	drawText(screen, "DEVELOPMENT CONTROLS", float64(r.x+30), float64(r.y+24), 1.5*g.settings.TextScale, p.text)
	button(screen, controlsCloseRect(r), "CLOSE", true, p, g.settings.TextScale)
	lines := controlReference(g.settings)
	viewport := controlsViewport(r)
	const rowHeight = float32(42)
	g.controlsScroll.Set(float32(len(lines))*rowHeight, viewport.height)
	drawUIViewport(screen, viewport, g.controlsScroll, newUIViewportStyle(p))
	for i, line := range lines {
		y := viewport.y + 10 + float32(i)*rowHeight - g.controlsScroll.Offset()
		if y < viewport.y+4 || y+30 > viewport.y+viewport.height-4 {
			continue
		}
		drawText(screen, elide(line.Input, 25), float64(viewport.x+12), float64(y), .9*g.settings.TextScale, p.cyan)
		drawText(screen, elide(line.Action, 64), float64(viewport.x+viewport.width*.38), float64(y), .9*g.settings.TextScale, p.text)
	}
	drawText(screen, "WHEEL / PAGE UP · PAGE DOWN TO SCROLL", float64(r.x+30), float64(r.y+r.height-22), .64*g.settings.TextScale, p.muted)
}

func controlsViewport(r rectangle) rectangle {
	return rectangle{x: r.x + 26, y: r.y + 72, width: r.width - 52, height: max(40, r.height-124)}
}

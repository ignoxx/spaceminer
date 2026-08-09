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
	docked := g.station != nil && g.station.Docked

	if !g.hasFocusedUI() {
		g.drawExpeditionContext(screen, p, biome, docked)
		g.drawKeyHints(screen, p, l)
	}
	g.drawBottomFlightConsole(screen, l.FlightConsole, p, now, position, biome)
	g.drawHUDControls(screen, l, p)

	if label, available := g.stationAccess(); available && !g.stationOpen && !g.worldMapOpen && !g.returnSummaryOpen {
		drawTextCentered(screen, label, float64(l.FlightConsole.Bounds.x+l.FlightConsole.Bounds.width/2), float64(l.FlightConsole.Bounds.y-28), .56*responsiveTextScale(g.settings.TextScale, l.FlightConsole.Bounds.width, 900), p.cyan)
	}
	if panelExpanded(g.settings, "chat") && !g.hasFocusedUI() {
		g.drawChatPanel(screen, l.Chat, p)
	}
	if !g.hasFocusedUI() {
		g.drawNotifications(screen, l.Notifications, p, now)
	}
	if g.worldMapOpen {
		player := position
		if flight := g.flights[g.session.Initial.World.PlayerShipID]; flight != nil {
			player = flight.PresentedAt(now).Position
		}
		g.drawWorldMap(screen, l.Map, p, player)
	}
	if g.settingsOpen {
		g.drawSettings(screen, l.Map, p)
	}
	if g.stationOpen {
		g.drawStation(screen, l.Station, p)
	}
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
	drawSlimChatPanel(screen, r, p)
	textScale := responsiveTextScale(g.settings.TextScale, r.width, 480)
	drawText(screen, "Comms", float64(r.x+10), float64(r.y+6), .82*textScale, p.cyan)
	muteRows := 0
	if g.chatAdministrator {
		muteRows = min(2, len(g.activeMutes))
	}
	muteHeight := muteRows * 18
	if muteRows > 0 {
		muteHeight += 18
	}
	count := int((r.height - 52 - float32(muteHeight)) / 18)
	start, end, clamped := chatWindow(len(g.chat), count, g.chatScroll)
	g.chatScroll = clamped
	for i, m := range g.chat[start:end] {
		marker := g.chatIdentityMarker(m.AccountId)
		drawText(screen, marker+m.DisplayName+": "+m.Text, float64(r.x+10), float64(r.y+26+float32(i)*18), .78*textScale, p.text)
	}
	if maxOffset := max(0, len(g.chat)-count); maxOffset > 0 {
		trackY := r.y + 24
		trackHeight := max(16, r.height-50-float32(muteHeight))
		thumbHeight := max(14, trackHeight*float32(count)/float32(len(g.chat)))
		progress := float32(g.chatScroll) / float32(maxOffset)
		thumbY := trackY + (trackHeight-thumbHeight)*(1-progress)
		vector.FillRect(screen, r.x+r.width-5, trackY, 1.5, trackHeight, p.cyanSoft, false)
		vector.FillRect(screen, r.x+r.width-6, thumbY, 3, thumbHeight, p.cyan, false)
	}
	composer := "Enter to chat"
	if g.chatTyping {
		composer = "> " + g.chatInput
	}
	drawText(screen, composer, float64(r.x+10), float64(r.y+r.height-18), .78*textScale, p.cyan)
	if g.chatRejection != "" {
		drawText(screen, elide("Blocked: "+g.chatRejection, 48), float64(r.x+10), float64(r.y+r.height-34), .7*textScale, p.amber)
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
	drawUIModalBackdrop(screen, float32(g.width), float32(g.height))
	cx, cy := float64(g.width)/2, float64(g.height)/2
	drawTextCentered(screen, "Synchronizing world state", cx, cy-20, 1.1*g.settings.TextScale, p.cyan)
	drawTextCentered(screen, "Flight input paused · comms still work", cx, cy+10, .74*g.settings.TextScale, p.muted)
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
	prompt := "Label: " + g.mapMarkerInput + "_"
	drawTextRight(screen, prompt, float64(l.Close.x-16), float64(l.SaveLocation.y+l.SaveLocation.height+9), s, p.text)
}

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
	fill := p.panel
	fill.A = 248
	drawQuietPanel(screen, r, fill, p.cyanSoft)
	s := responsiveTextScale(g.settings.TextScale, r.width, 1440)
	drawText(screen, "Your map", float64(r.x+24), float64(r.y+18), 1.2*s, p.text)
	drawText(screen, "Explored belts · saved pins · autopilot", float64(r.x+24), float64(r.y+42), .68*s, p.muted)
	button(screen, l.Close, g.settings.Bindings["world_map"]+" close", true, p, s)
	button(screen, l.SaveLocation, "Pin here", !g.mapMarkerTyping, p, s)
	_, _, hasSelection := g.selectedMapCoordinate()
	button(screen, l.Rename, "Rename", hasSelection && !g.mapMarkerTyping, p, .78*s)
	button(screen, l.Delete, "Delete", hasSelection && !g.mapMarkerTyping, p, .78*s)
	if g.mapMarkerTyping {
		g.drawMapMarkerInput(screen, l, p, s)
	}
	g.ensureWorldMapView()
	center, radius := g.mapViewCenter, g.mapViewRadius
	mapArea := l.MapArea
	vector.FillRect(screen, mapArea.x, mapArea.y, mapArea.width, mapArea.height, color.RGBA{R: 2, G: 8, B: 16, A: 255}, false)
	tileSize := g.explorationTileSize()
	mapTileFill := color.RGBA{R: 8, G: 43, B: 58, A: 255}
	mapTileStroke := p.cyanSoft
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
	for _, v := range g.personalMap.Destinations {
		if x, y, ok := projectMapPoint(v.Point, center, radius, mapArea); ok {
			drawWaypointIcon(screen, presentation.Point{X: x, Y: y}, 8, p.amber, g.mapSelectedID == v.ID)
		}
	}
	for _, v := range g.personalMap.Markers {
		if x, y, ok := projectMapPoint(v.Point, center, radius, mapArea); ok {
			accent := p.text
			if strings.HasPrefix(v.ID, "death-") {
				accent = p.danger
			}
			drawSavedLocationIcon(screen, x, y, 7, accent, g.mapSelectedID == v.ID)
		}
	}
	if x, y, ok := projectMapPoint(player, center, radius, mapArea); ok {
		vector.FillCircle(screen, x, y, 7, p.text, true)
		vector.StrokeCircle(screen, x, y, 11, 1, p.cyan, true)
	}
	button(screen, l.ZoomIn, "+", true, p, 1.15*s)
	button(screen, l.ZoomOut, "−", true, p, 1.15*s)
	button(screen, l.ResetView, "Fit", true, p, .72*s)
	x := l.Biomes.x
	drawText(screen, "Biomes", float64(x), float64(l.Biomes.y), .88*s, p.cyan)
	biomeY := l.Biomes.y + 22
	maxBiomeRows := max(1, int((l.Biomes.height-22)/20))
	biomeRows := 0
	for _, biome := range g.content.biomes {
		if _, known := g.personalMap.Biomes[biome.ID]; known && biomeRows < maxBiomeRows {
			drawText(screen, elide(biome.Name, 26), float64(x), float64(biomeY), .88*s, p.text)
			biomeY += 20
			biomeRows++
		}
	}
	drawText(screen, "Saved pins", float64(x), float64(l.Rename.y-32), .92*s, p.cyan)
	destinations := sortedCoordinates(g.personalMap.SavedCoordinates())
	maxDestinationRows := max(0, int(l.Destinations.height/30))
	for i, v := range destinations[:min(len(destinations), maxDestinationRows)] {
		accent := p.text
		prefix := "⌖"
		if v.ID == g.mapSelectedID {
			accent = p.amber
			prefix = "◉"
		}
		drawText(screen, elide(fmt.Sprintf("%s %s", prefix, v.Label), 28), float64(x), float64(l.Destinations.y+float32(i)*30), s, accent)
	}
	drawText(screen, "Click pin to autopilot · wheel to zoom", float64(l.Legend.x), float64(l.Legend.y), .68*s, p.muted)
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
		x: min(x1, x2), y: min(y1, y2),
		width: float32(math.Abs(float64(x2 - x1))), height: float32(math.Abs(float64(y2 - y1))),
	}
	left := max(tileRect.x, area.x)
	top := max(tileRect.y, area.y)
	right := min(tileRect.x+tileRect.width, area.x+area.width)
	bottom := min(tileRect.y+tileRect.height, area.y+area.height)
	if right <= left || bottom <= top {
		return rectangle{}, false
	}
	return rectangle{x: left, y: top, width: right - left, height: bottom - top}, true
}

func projectMapPoint(point, center movement.Point, radius float64, area rectangle) (float32, float32, bool) {
	dx, dy := (point.X-center.X)/radius, (point.Y-center.Y)/radius
	x := area.x + area.width/2 + float32(dx)*area.width/2
	y := area.y + area.height/2 + float32(dy)*area.height/2
	return x, y, math.Abs(dx) <= 1 && math.Abs(dy) <= 1
}

func (g *game) drawDiagnostics(screen *ebiten.Image, r rectangle, p uiPalette) {
	fill := p.panel
	fill.A = 230
	drawQuietPanel(screen, r, fill, p.muted)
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
		drawText(screen, line, float64(r.x+14), float64(r.y+10+float32(i)*step), .9*textScale, p.text)
	}
}

func (g *game) drawNotifications(screen *ebiten.Image, area rectangle, p uiPalette, now time.Time) {
	rects := notificationRects(area, len(g.notifications))
	visible := g.notifications[len(g.notifications)-len(rects):]
	for i, n := range visible {
		drawNotificationCard(screen, rects[i], n.Kind, n.Message, p, responsiveTextScale(g.settings.TextScale, area.width, 360))
	}
}

func drawNotificationCard(screen *ebiten.Image, r rectangle, kind notificationKind, message string, p uiPalette, scale float64) {
	fill := p.panel
	fill.A = 220
	drawFloatingCard(screen, r, fill, notificationAccent(kind, p))
	drawText(screen, string(kind), float64(r.x+12), float64(r.y+6), .58*scale, notificationAccent(kind, p))
	drawText(screen, elide(message, max(16, int(r.width/7))), float64(r.x+12), float64(r.y+22), .8*scale, p.text)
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
	fill := p.panel
	fill.A = 248
	drawQuietPanel(screen, l.Panel, fill, p.cyanSoft)
	s := responsiveTextScale(g.settings.TextScale, l.Panel.width, 900)
	drawText(screen, "Settings", float64(l.Panel.x+24), float64(l.Panel.y+18), 1.2*s, p.text)
	button(screen, l.Close, "Close", true, p, .78*s)
	drawSettingsColumn(screen, l.Display, "Display", "Rendering & audio", p, s)
	drawSettingsColumn(screen, l.Interface, "Interface", "Readability", p, s)
	drawSettingsColumn(screen, l.Controls, "Controls", "Key bindings", p, s)

	drawSettingChoice(screen, l.Rows["vsync"], "V-SYNC", onOff(g.settings.VSync), p, s)
	drawSettingSlider(screen, l.Rows["volume"], "VOLUME", settingsSliderFraction("volume", g.settings.MasterVolume), settingsPercent(g.settings.MasterVolume), p, s)
	drawSettingChoice(screen, l.Rows["background"], "STARFIELD", onOff(g.settings.SpaceBackground), p, s)
	drawSettingChoice(screen, l.Rows["quality"], "SKY DETAIL", strings.ToUpper(backgroundQualityLabel(g.settings.BackgroundQuality)), p, s)
	drawSettingChoice(screen, l.Rows["reduced"], "REDUCE FX", onOff(g.settings.ReducedEffects), p, s)

	drawSettingSlider(screen, l.Rows["ui_scale"], "HUD SCALE", settingsSliderFraction("ui_scale", g.settings.UIScale), settingsPercent(g.settings.UIScale), p, s)
	drawSettingSlider(screen, l.Rows["text_scale"], "TEXT SIZE", settingsSliderFraction("text_scale", g.settings.TextScale), settingsPercent(g.settings.TextScale), p, s)
	drawSettingChoice(screen, l.Rows["indicators"], "SHAPES", onOff(g.settings.ColorblindIndicators), p, s)
	drawSettingChoice(screen, l.Rows["own_label"], "OWN NAME", onOff(g.settings.ShowOwnShipLabel), p, s)
	drawSettingChoice(screen, l.Rows["chat"], "COMMS", onOff(panelExpanded(g.settings, "chat")), p, s)

	for _, action := range []string{"lock_heading", "mine", "world_map", "cancel_autopilot", "station", "diagnostics", "settings", "controls"} {
		drawBindingChoice(screen, l.Rows[action], settingActionLabel(action), g.settings.Bindings[action], g.rebindingAction == action, p, s)
	}
	feedback := g.bindingFeedback
	if feedback == "" {
		feedback = "Click a slider or binding to change it"
	}
	drawText(screen, elide(feedback, 72), float64(l.Panel.x+24), float64(l.Panel.y+l.Panel.height-20), .64*s, p.muted)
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
		"lock_heading": "LOCK HEADING", "mine": "MINING", "world_map": "MAP",
		"cancel_autopilot": "CANCEL ROUTE", "station": "STATION", "diagnostics": "DIAGNOSTICS",
		"settings": "SETTINGS", "controls": "HELP",
	}[action]
}

func drawSettingsColumn(screen *ebiten.Image, r rectangle, title, subtitle string, p uiPalette, scale float64) {
	fill := p.panel
	fill.A = 160
	drawQuietPanel(screen, r, fill, p.cyanSoft)
	drawText(screen, title, float64(r.x+10), float64(r.y+10), .74*scale, p.cyan)
	drawText(screen, subtitle, float64(r.x+10), float64(r.y+28), .54*scale, p.muted)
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
		row.Value = "press key"
	}
	drawUISettingRow(screen, row)
}

func (g *game) drawControls(screen *ebiten.Image, r rectangle, p uiPalette) {
	drawUIModalBackdrop(screen, float32(g.width), float32(g.height))
	fill := p.panel
	fill.A = 248
	drawQuietPanel(screen, r, fill, p.cyanSoft)
	drawText(screen, "Controls", float64(r.x+24), float64(r.y+18), 1.15*g.settings.TextScale, p.text)
	button(screen, controlsCloseRect(r), "Close", true, p, g.settings.TextScale)
	lines := controlReference(g.settings)
	viewport := controlsViewport(r)
	const rowHeight = float32(38)
	g.controlsScroll.Set(float32(len(lines))*rowHeight, viewport.height)
	drawUIViewport(screen, viewport, g.controlsScroll, newUIViewportStyle(p))
	for i, line := range lines {
		y := viewport.y + 8 + float32(i)*rowHeight - g.controlsScroll.Offset()
		if y < viewport.y+4 || y+28 > viewport.y+viewport.height-4 {
			continue
		}
		drawText(screen, elide(line.Input, 22), float64(viewport.x+10), float64(y), .86*g.settings.TextScale, p.cyan)
		drawText(screen, elide(line.Action, 60), float64(viewport.x+viewport.width*.34), float64(y), .86*g.settings.TextScale, p.text)
	}
}

func controlsViewport(r rectangle) rectangle {
	return rectangle{x: r.x + 20, y: r.y + 56, width: r.width - 40, height: max(40, r.height-100)}
}

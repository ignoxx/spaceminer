package ebitenapp

import (
	"fmt"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/presentation"
	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

func (g *game) drawInterface(screen *ebiten.Image, p uiPalette, now time.Time, position movement.Point, biome session.BiomeDefinition) {
	l := layoutFor(g.width, g.height, g.settings.UIScale)
	if !g.hasFocusedUI() {
		g.drawAdaptiveFlightHUD(screen, l, p, now, position)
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
	fill := color.RGBA{R: 7, G: 24, B: 31, A: 250}
	drawAdaptiveSurface(screen, r, fill, color.RGBA{R: 27, G: 76, B: 87, A: 230}, 12, true)
	s := responsiveTextScale(g.settings.TextScale, r.width, 1440)
	drawText(screen, "PERSONAL MAP", float64(r.x+24), float64(r.y+18), 1.2*s, p.text)
	drawText(screen, "Fog clears permanently as you explore", float64(r.x+24), float64(r.y+45), .72*s, p.muted)
	mx, my := ebiten.CursorPosition()
	pressed := ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
	hover := func(bounds rectangle) bool { return bounds.contains(float32(mx), float32(my)) }
	drawAdaptiveIconButton(screen, l.Close, adaptiveIconClose, false, hover(l.Close), hover(l.Close) && pressed, p)
	drawAdaptiveButton(screen, l.SaveLocation, "SAVE POSITION", adaptiveActionQuiet, !g.mapMarkerTyping, false, hover(l.SaveLocation), hover(l.SaveLocation) && pressed, p, s)
	_, _, hasSelection := g.selectedMapCoordinate()
	if hasSelection {
		drawAdaptiveButton(screen, l.Rename, "RENAME", adaptiveActionQuiet, !g.mapMarkerTyping, false, hover(l.Rename), hover(l.Rename) && pressed, p, .82*s)
		drawAdaptiveButton(screen, l.Delete, "DELETE", adaptiveActionWarning, !g.mapMarkerTyping, false, hover(l.Delete), hover(l.Delete) && pressed, p, .82*s)
	}
	if g.mapMarkerTyping {
		g.drawMapMarkerInput(screen, l, p, s)
	}
	g.ensureWorldMapView()
	center, radius := g.mapViewCenter, g.mapViewRadius
	mapArea := l.MapArea
	drawAdaptiveSurface(screen, mapArea, color.RGBA{R: 2, G: 12, B: 18, A: 255}, color.RGBA{R: 18, G: 56, B: 66, A: 230}, 8, false)
	tileSize := g.explorationTileSize()
	mapTileFill := color.RGBA{R: 8, G: 37, B: 48, A: 255}
	mapTileStroke := color.RGBA{R: 16, G: 58, B: 68, A: 220}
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
	drawAdaptiveButton(screen, l.ZoomIn, "+", adaptiveActionQuiet, true, false, hover(l.ZoomIn), hover(l.ZoomIn) && pressed, p, 1.1*s)
	drawAdaptiveButton(screen, l.ZoomOut, "−", adaptiveActionQuiet, true, false, hover(l.ZoomOut), hover(l.ZoomOut) && pressed, p, 1.1*s)
	drawAdaptiveButton(screen, l.ResetView, "FIT", adaptiveActionQuiet, true, false, hover(l.ResetView), hover(l.ResetView) && pressed, p, .76*s)

	drawText(screen, "SAVED DESTINATIONS", float64(l.Destinations.x+4), float64(l.Destinations.y-23), .72*s, p.muted)
	destinations := sortedCoordinates(g.personalMap.Destinations)
	for i, destination := range destinations[:min(len(destinations), max(0, int((l.Destinations.height+8)/60)))] {
		row := worldMapRowRect(l.Destinations, i, 52, 8)
		distance := math.Hypot(destination.Point.X-player.X, destination.Point.Y-player.Y)
		g.drawConnectedMapRow(screen, row, adaptiveIconPin, destination.Label, fmt.Sprintf("%.0f GU", distance), destination.ID == g.mapSelectedID, p, s)
	}

	drawText(screen, "BIOMES", float64(l.Biomes.x+4), float64(l.Biomes.y-22), .72*s, p.muted)
	biomeY := l.Biomes.y
	biomeRows := 0
	for _, biome := range g.content.biomes {
		if _, known := g.personalMap.Biomes[biome.ID]; known && biomeRows < max(1, int(l.Biomes.height/42)) {
			row := rectangle{x: l.Biomes.x, y: biomeY, width: l.Biomes.width, height: 36}
			drawAdaptiveSurface(screen, row, color.RGBA{R: 8, G: 27, B: 35, A: 235}, color.RGBA{R: 19, G: 54, B: 63, A: 210}, 6, false)
			vector.FillCircle(screen, row.x+14, row.y+row.height/2, 4, biomeColor(biome.ID, p), true)
			drawAdaptiveTextInRect(screen, elide(biome.Name, 25), rectangle{x: row.x + 28, y: row.y, width: row.width - 40, height: row.height}, .72*s, p.text, uiAlignStart)
			biomeY += 42
			biomeRows++
		}
	}

	drawText(screen, "PERSONAL MARKERS", float64(l.Markers.x+4), float64(l.Markers.y-22), .72*s, p.muted)
	markers := sortedCoordinates(g.personalMap.Markers)
	for i, marker := range markers[:min(len(markers), max(0, int((l.Markers.height+6)/50)))] {
		row := worldMapRowRect(l.Markers, i, 44, 6)
		g.drawConnectedMapRow(screen, row, adaptiveIconTarget, marker.Label, "", marker.ID == g.mapSelectedID, p, s)
	}

	legendX := l.Legend.x
	if hasSelection {
		legendX = l.Delete.x + l.Delete.width + 16
	}
	drawAdaptiveTextInRect(screen, fmt.Sprintf("%d sectors charted · %d biomes discovered", len(g.personalMap.Tiles), len(g.personalMap.Biomes)), rectangle{x: legendX, y: l.Legend.y, width: max(float32(0), l.Legend.x+l.Legend.width-legendX), height: l.Legend.height}, .7*s, p.muted, uiAlignStart)
	docked := g.station != nil && g.station.Docked
	drawAdaptiveButton(screen, l.RouteStation, "ROUTE TO STATION", adaptiveActionPrimary, !docked, false, hover(l.RouteStation), hover(l.RouteStation) && pressed, p, s)
}

func worldMapRowRect(area rectangle, index int, height, gap float32) rectangle {
	return rectangle{x: area.x, y: area.y + float32(index)*(height+gap), width: area.width, height: height}
}

func (g *game) drawConnectedMapRow(screen *ebiten.Image, row rectangle, icon adaptiveIcon, title, detail string, selected bool, p uiPalette, textScale float64) {
	fill := color.RGBA{R: 10, G: 31, B: 39, A: 244}
	border := color.RGBA{R: 23, G: 61, B: 71, A: 220}
	if selected {
		fill, border = adaptiveMix(fill, p.cyanSoft, .42), p.cyan
	}
	drawAdaptiveSurface(screen, row, fill, border, 7, false)
	iconSize := min(float32(24), row.height-16)
	drawAdaptiveIcon(screen, rectangle{x: row.x + 10, y: row.y + (row.height-iconSize)/2, width: iconSize, height: iconSize}, icon, chooseMapRowColor(selected, p))
	textX := row.x + 44
	textWidth := max(float32(0), row.x+row.width-12-textX)
	if detail == "" {
		drawAdaptiveTextInRect(screen, elide(title, 28), rectangle{x: textX, y: row.y, width: textWidth, height: row.height}, .76*textScale, p.text, uiAlignStart)
		return
	}
	drawAdaptiveTextInRect(screen, elide(title, 28), rectangle{x: textX, y: row.y + 4, width: textWidth, height: 23}, .78*textScale, p.text, uiAlignStart)
	drawAdaptiveTextInRect(screen, detail, rectangle{x: textX, y: row.y + 27, width: textWidth, height: 19}, .68*textScale, p.muted, uiAlignStart)
}

func chooseMapRowColor(selected bool, p uiPalette) color.RGBA {
	if selected {
		return p.cyan
	}
	return p.amber
}

func biomeColor(id string, p uiPalette) color.RGBA {
	value := uint32(2166136261)
	for _, char := range id {
		value = (value ^ uint32(char)) * 16777619
	}
	colors := []color.RGBA{p.cyan, p.amber, p.magenta, color.RGBA{R: 111, G: 185, B: 145, A: 255}}
	return colors[int(value%uint32(len(colors)))]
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

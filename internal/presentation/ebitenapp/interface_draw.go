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
		vector.FillRect(screen, x-size, y-size, size*2, size*2, galleryTheme.TextMuted, false)
		vector.StrokeLine(screen, x-size, y-size, x+size, y+size, 1, galleryTheme.CanvasRaised, true)
		vector.StrokeLine(screen, x+size, y-size, x-size, y+size, 1, galleryTheme.CanvasRaised, true)
	default:
		vector.StrokeRect(screen, x-size, y-size, size*2, size*2, 2, galleryTheme.Warning, true)
	}
}

func (g *game) drawRecoveryOverlay(screen *ebiten.Image, p uiPalette) {
	g.drawConnectedGalleryRecovery(screen)
}

func (g *game) drawWorldMap(screen *ebiten.Image, r rectangle, p uiPalette, player movement.Point) {
	drawGalleryDim(screen, float32(g.width), float32(g.height))
	g.drawWorldMapBase(screen, r, p, player)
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
	s := min(r.width/1020, r.height/650)
	textScale := g.settings.TextScale * float64(s)
	drawGallerySurface(screen, r, galleryPanelSurface())
	galleryText(screen, "PERSONAL MAP", r.x+24*s, r.y+18*s, galleryTitle, textScale, galleryTheme.Text)
	galleryText(screen, "Fog clears permanently as you explore", r.x+24*s, r.y+46*s, galleryCaption, textScale, galleryTheme.TextMuted)
	drawGalleryIconButton(screen, l.Close, adaptiveIconClose, false, true)
	g.ensureWorldMapView()
	center, radius := g.mapViewCenter, g.mapViewRadius
	mapArea := l.MapArea
	drawGallerySurface(screen, mapArea, gallerySurfaceStyle{fill: galleryTheme.CanvasRaised, border: galleryTheme.BorderQuiet, radius: 9})
	tileSize := g.explorationTileSize()
	mapTileFill := color.RGBA{R: 11, G: 42, B: 52, A: 255}
	mapTileStroke := galleryTheme.BorderQuiet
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
		vector.StrokeRect(screen, x-7*s, y-7*s, 14*s, 14*s, 2*s, galleryTheme.Accent, true)
	}
	for _, v := range g.personalMap.Destinations {
		if x, y, ok := projectMapPoint(v.Point, center, radius, mapArea); ok {
			drawWaypointIcon(screen, presentation.Point{X: x, Y: y}, 8*s, galleryTheme.Warning, g.mapSelectedID == v.ID)
		}
	}
	for _, v := range g.personalMap.Markers {
		if x, y, ok := projectMapPoint(v.Point, center, radius, mapArea); ok {
			accent := galleryTheme.Text
			if strings.HasPrefix(v.ID, "death-") {
				accent = galleryTheme.Danger
			}
			drawSavedLocationIcon(screen, x, y, 7, accent, g.mapSelectedID == v.ID)
		}
	}
	if x, y, ok := projectMapPoint(player, center, radius, mapArea); ok {
		vector.FillCircle(screen, x, y, 7*s, galleryTheme.Text, true)
		vector.StrokeCircle(screen, x, y, 11*s, 1, galleryTheme.Accent, true)
	}

	galleryText(screen, "SAVED DESTINATIONS", l.Destinations.x, l.Destinations.y-26*s, galleryCaption, textScale, galleryTheme.TextMuted)
	destinations := sortedCoordinates(g.personalMap.Destinations)
	for i, destination := range destinations[:min(len(destinations), max(0, int((l.Destinations.height+8*s)/(52*s))))] {
		row := worldMapRowRect(l.Destinations, i, 44*s, 8*s)
		distance := math.Hypot(destination.Point.X-player.X, destination.Point.Y-player.Y)
		g.drawConnectedMapRow(screen, row, adaptiveIconPin, destination.Label, fmt.Sprintf("%.0f GU", distance), destination.ID == g.mapSelectedID, p, textScale)
	}

	galleryText(screen, "BIOMES", l.Biomes.x, l.Biomes.y-24*s, galleryCaption, textScale, galleryTheme.TextMuted)
	biomeY := l.Biomes.y
	biomeRows := 0
	for _, biome := range g.content.biomes {
		if _, known := g.personalMap.Biomes[biome.ID]; known && biomeRows < max(1, int((l.Biomes.height+6*s)/(38*s))) {
			row := rectangle{x: l.Biomes.x, y: biomeY, width: l.Biomes.width, height: 32 * s}
			drawGallerySurface(screen, row, gallerySurfaceStyle{fill: galleryTheme.CanvasRaised, border: galleryTheme.BorderQuiet, radius: 4})
			vector.FillCircle(screen, row.x+14*s, row.y+row.height/2, 4*s, biomeColor(biome.ID, p), true)
			galleryTextVCenter(screen, galleryFitText(biome.Name, row.width-40*s, galleryCaption, textScale), rectangle{x: row.x + 28*s, y: row.y, width: row.width - 40*s, height: row.height}, galleryCaption, textScale, galleryTheme.Text)
			biomeY += 38 * s
			biomeRows++
		}
	}

	galleryText(screen, "PERSONAL MARKERS", l.Markers.x, l.Markers.y-24*s, galleryCaption, textScale, galleryTheme.TextMuted)
	markers := sortedCoordinates(g.personalMap.Markers)
	for i, marker := range markers[:min(len(markers), max(0, int((l.Markers.height+6*s)/(38*s))))] {
		row := worldMapRowRect(l.Markers, i, 32*s, 6*s)
		g.drawConnectedMapRow(screen, row, adaptiveIconTarget, marker.Label, "", marker.ID == g.mapSelectedID, p, textScale)
	}

	galleryTextVCenter(screen, galleryFitText(fmt.Sprintf("%d sectors charted · %d biomes discovered", len(g.personalMap.Tiles), len(g.personalMap.Biomes)), l.Legend.width, galleryCaption, textScale), l.Legend, galleryCaption, textScale, galleryTheme.TextMuted)
	docked := g.station != nil && g.station.Docked
	drawGalleryButton(screen, l.RouteStation, "ROUTE TO STATION", galleryButtonPrimary, !docked, false, textScale)
}

func worldMapRowRect(area rectangle, index int, height, gap float32) rectangle {
	return rectangle{x: area.x, y: area.y + float32(index)*(height+gap), width: area.width, height: height}
}

func (g *game) drawConnectedMapRow(screen *ebiten.Image, row rectangle, icon adaptiveIcon, title, detail string, selected bool, p uiPalette, textScale float64) {
	fill := galleryTheme.CanvasRaised
	border := galleryTheme.BorderQuiet
	if selected {
		fill, border = adaptiveMix(galleryTheme.SurfaceInteractive, galleryTheme.AccentSoft, .48), galleryTheme.Border
	}
	drawGallerySurface(screen, row, gallerySurfaceStyle{fill: fill, border: border, radius: 4})
	iconSize := min(float32(24), row.height-16)
	drawAdaptiveIcon(screen, rectangle{x: row.x + 10, y: row.y + (row.height-iconSize)/2, width: iconSize, height: iconSize}, icon, chooseMapRowColor(selected, p))
	textX := row.x + 44
	textWidth := max(float32(0), row.x+row.width-12-textX)
	if detail == "" {
		galleryTextVCenter(screen, galleryFitText(title, textWidth, galleryCaption, textScale), rectangle{x: textX, y: row.y, width: textWidth, height: row.height}, galleryCaption, textScale, galleryTheme.Text)
		return
	}
	galleryTextVCenter(screen, galleryFitText(title, textWidth, galleryLabel, textScale), rectangle{x: textX, y: row.y + 2, width: textWidth, height: row.height * .56}, galleryLabel, textScale, galleryTheme.Text)
	galleryTextVCenter(screen, detail, rectangle{x: textX, y: row.y + row.height*.5, width: textWidth, height: row.height * .45}, galleryCaption, textScale, galleryTheme.TextMuted)
}

func chooseMapRowColor(selected bool, p uiPalette) color.RGBA {
	if selected {
		return galleryTheme.Accent
	}
	return galleryTheme.Warning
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
	tone := galleryTheme.Warning
	if kind == notificationDiscovery || kind == notificationCollection {
		tone = galleryTheme.Accent
	}
	drawGallerySurface(screen, r, gallerySurfaceStyle{fill: galleryTheme.SurfaceRaised, border: galleryTheme.BorderQuiet, radius: 4, shadow: true})
	drawAdaptivePill(screen, rectangle{r.x + 5, r.y + 5, 3, r.height - 10}, tone)
	value := string(kind) + " · " + message
	galleryTextVCenter(screen, galleryFitText(value, r.width-28, galleryCaption, scale), rectangle{r.x + 16, r.y, r.width - 24, r.height}, galleryCaption, scale, galleryTheme.Text)
}

func notificationAccent(kind notificationKind, p uiPalette) color.RGBA {
	if kind == notificationDiscovery || kind == notificationCollection {
		return p.cyan
	}
	return p.amber
}

func (g *game) drawSettings(screen *ebiten.Image, r rectangle, p uiPalette) {
	g.drawConnectedGallerySettings(screen, r)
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
	g.drawConnectedGalleryControls(screen, r)
}

func controlsViewport(r rectangle) rectangle {
	return rectangle{x: r.x + 20, y: r.y + 56, width: r.width - 40, height: max(40, r.height-100)}
}

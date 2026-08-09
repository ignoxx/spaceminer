package ebitenapp

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/movement"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

type flightConsoleLayout struct {
	Bounds, Minimap rectangle
}

type interfaceLayout struct {
	Scale                                    float32
	FlightConsole                            flightConsoleLayout
	Chat, Map, Diagnostics, Station, Profile rectangle
	Controls, Notifications                  rectangle
	ChatToggle, MapButton, SettingsButton    rectangle
	DiagnosticsButton                        rectangle
}

type worldMapLayout struct {
	Panel, Close, SaveLocation, MapArea, Biomes, Destinations, Legend rectangle
	Rename, Delete, ZoomIn, ZoomOut, ResetView                        rectangle
}

type settingsLayout struct {
	Panel, Close                 rectangle
	Display, Interface, Controls rectangle
	Rows                         map[string]rectangle
}

func settingsPanelLayout(panel rectangle) settingsLayout {
	width := min(1040, panel.width*.82)
	height := min(680, panel.height*.82)
	r := rectangle{x: panel.x + (panel.width-width)/2, y: panel.y + (panel.height-height)/2, width: width, height: height}
	gap := float32(18)
	inset := float32(26)
	columnWidth := (r.width - inset*2 - gap*2) / 3
	columns := [3]rectangle{
		{x: r.x + inset, y: r.y + 104, width: columnWidth, height: r.height - 132},
		{x: r.x + inset + columnWidth + gap, y: r.y + 104, width: columnWidth, height: r.height - 132},
		{x: r.x + inset + (columnWidth+gap)*2, y: r.y + 104, width: columnWidth, height: r.height - 132},
	}
	rows := map[string]rectangle{}
	addRows := func(column rectangle, names []string) {
		rowBounds := uiRowStack{
			Bounds:      rectangle{x: column.x + 12, y: column.y, width: column.width - 24, height: column.height},
			Count:       len(names),
			TopInset:    48,
			BottomInset: 6,
			Gap:         12,
			MaxHeight:   36,
		}.Rects()
		for i, name := range names {
			if i < len(rowBounds) {
				rows[name] = rowBounds[i]
			}
		}
	}
	addRows(columns[0], []string{"vsync", "volume", "background", "quality", "reduced"})
	addRows(columns[1], []string{"ui_scale", "text_scale", "indicators", "own_label", "chat"})
	addRows(columns[2], []string{"lock_heading", "mine", "world_map", "cancel_autopilot", "station", "diagnostics", "settings", "controls"})
	return settingsLayout{
		Panel: r, Close: rectangle{x: r.x + r.width - 126, y: r.y + 24, width: 94, height: 34},
		Display: columns[0], Interface: columns[1], Controls: columns[2], Rows: rows,
	}
}

const (
	profileReferenceWidth  = float32(600)
	profileReferenceHeight = float32(460)
	profileContentInset    = float32(22)
	profileCloseWidth      = float32(120)
)

func worldMapPanelLayout(panel rectangle) worldMapLayout {
	padding := float32(30)
	headerHeight := float32(80)
	footerHeight := float32(42)
	sidebarX := panel.x + panel.width*.735
	sidebarWidth := panel.x + panel.width - padding - sidebarX
	return worldMapLayout{
		Panel:        panel,
		Close:        rectangle{x: panel.x + panel.width - 150, y: panel.y + 20, width: 120, height: 34},
		SaveLocation: rectangle{x: panel.x + panel.width - 330, y: panel.y + 20, width: 160, height: 34},
		MapArea:      rectangle{x: panel.x + padding, y: panel.y + headerHeight, width: panel.width * .685, height: panel.height - headerHeight - footerHeight},
		Biomes:       rectangle{x: sidebarX, y: panel.y + headerHeight, width: sidebarWidth, height: 112},
		Destinations: rectangle{x: sidebarX, y: panel.y + 294, width: sidebarWidth, height: panel.height - 336},
		Legend:       rectangle{x: panel.x + padding, y: panel.y + panel.height - 30, width: panel.width - 2*padding, height: 20},
		Rename:       rectangle{x: sidebarX, y: panel.y + 246, width: (sidebarWidth - 8) / 2, height: 30},
		Delete:       rectangle{x: sidebarX + (sidebarWidth-8)/2 + 8, y: panel.y + 246, width: (sidebarWidth - 8) / 2, height: 30},
		ZoomIn:       rectangle{x: panel.x + padding + 10, y: panel.y + headerHeight + 10, width: 34, height: 34},
		ZoomOut:      rectangle{x: panel.x + padding + 50, y: panel.y + headerHeight + 10, width: 34, height: 34},
		ResetView:    rectangle{x: panel.x + padding + 90, y: panel.y + headerHeight + 10, width: 82, height: 34},
	}
}

func routeWorldMap(open, toggle, escape, available bool) (nextOpen, consumed bool) {
	if open {
		return !(toggle || escape), true
	}
	if toggle {
		return available, true
	}
	return false, false
}

func responsiveTextScale(userScale float64, panelWidth, referenceWidth float32) float64 {
	return userScale * float64(min(1, panelWidth/referenceWidth))
}

const (
	hudControlSize = float32(44)
	hudControlGap  = float32(8)
)

// hudControlRects places the persistent HUD actions on the right edge,
// vertically centered so they stay reachable at every viewport height.
func hudControlRects(width, height int, margin float32) (chat, worldMap, settings, diagnostics rectangle) {
	size := hudControlSize
	x := float32(width) - margin - size
	totalHeight := 4*size + 3*hudControlGap
	y := max(margin, (float32(height)-totalHeight)/2)
	at := func(index int) rectangle {
		return rectangle{x: x, y: y + float32(index)*(size+hudControlGap), width: size, height: size}
	}
	return at(0), at(1), at(2), at(3)
}

func panelExpanded(settings Settings, panel string) bool {
	expanded, ok := settings.Panels[panel]
	if ok {
		return expanded
	}
	return DefaultSettings().Panels[panel]
}

func setPanelExpanded(settings *Settings, panel string, expanded bool) {
	if settings.Panels == nil {
		settings.Panels = map[string]bool{}
	}
	settings.Panels[panel] = expanded
}

func togglePanelExpanded(settings *Settings, panel string) bool {
	next := !panelExpanded(*settings, panel)
	setPanelExpanded(settings, panel, next)
	return next
}

func controlsCloseRect(controls rectangle) rectangle {
	return rectangle{x: controls.x + controls.width - 150, y: controls.y + 20, width: 120, height: 34}
}

func profileCloseRect(profile rectangle) rectangle {
	scale := profile.width / profileReferenceWidth
	return rectangle{
		x:      profile.x + (profileReferenceWidth-profileContentInset-profileCloseWidth)*scale,
		y:      profile.y + 14*scale,
		width:  profileCloseWidth * scale,
		height: 34 * scale,
	}
}

func layoutFor(width, height int, userScale float64) interfaceLayout {
	// User scale expresses preference inside viewport caps. It is not multiplied
	// by an automatic viewport scale, which would compound into oversized UI.
	s := float32(math.Max(.75, math.Min(1.5, userScale)))
	w, h := float32(width), float32(height)
	margin := min(float32(48), max(float32(20), min(w, h)*.04))
	consoleScale := min(s, (w-2*margin)/760, (h*.45-margin)/300)
	if w <= 1280 {
		consoleScale = min(consoleScale, 1)
	}
	consoleWidth := 700 * consoleScale
	minimapSize := min(268*consoleScale, consoleWidth*.44)
	consoleHeight := max(250*consoleScale, minimapSize+16*consoleScale)
	consoleX := w/2 - consoleWidth/2
	consoleY := h - margin - consoleHeight
	consoleBounds := rectangle{x: consoleX, y: consoleY, width: consoleWidth, height: consoleHeight}
	minimap := rectangle{x: w/2 - minimapSize/2, y: consoleY + 8*consoleScale, width: minimapSize, height: minimapSize}

	chatToggle, mapButton, settingsButton, diagnosticsButton := hudControlRects(width, height, margin)

	chatWidth := min(340*s, w*.3)
	chatHeight := min(110*s, max(72, consoleY-margin-12))
	chatY := consoleY - chatHeight - 10

	diagnosticsWidth := min(380*s, w*.28)
	diagnosticsHeight := min(200*s, h*.26)
	mapWidth := min(1320*s, w-2*margin)
	mapHeight := min(920*s, h-2*margin)
	stationScale := min(s, (w-2*margin)/1120, (h-2*margin)/780)
	stationWidth := 1120 * stationScale
	stationHeight := 780 * stationScale
	if stationHeight > h-2*margin {
		stationHeight = h - 2*margin
		stationWidth = stationHeight * 1120 / 780
	}
	stationX := w/2 - stationWidth/2
	stationY := h - margin - stationHeight
	profileScale := min(s, (w-2*margin)/profileReferenceWidth, (h-2*margin)/profileReferenceHeight)
	profileWidth := profileReferenceWidth * profileScale
	profileHeight := profileReferenceHeight * profileScale
	controlsWidth := min(880*s, w-2*margin)
	controlsHeight := min(640*s, h-2*margin)

	notificationWidth := min(340, w*.34)
	return interfaceLayout{
		Scale:   s,
		FlightConsole: flightConsoleLayout{Bounds: consoleBounds, Minimap: minimap},
		Chat:    rectangle{x: margin, y: chatY, width: chatWidth, height: chatHeight},
		Map:     rectangle{x: w/2 - mapWidth/2, y: h/2 - mapHeight/2, width: mapWidth, height: mapHeight},
		Diagnostics: rectangle{x: w - margin - diagnosticsWidth, y: margin, width: diagnosticsWidth, height: diagnosticsHeight},
		Station: rectangle{x: stationX, y: stationY, width: stationWidth, height: stationHeight},
		Profile: rectangle{x: w - margin - profileWidth, y: h/2 - profileHeight/2, width: profileWidth, height: profileHeight},
		Controls: rectangle{x: w/2 - controlsWidth/2, y: h/2 - controlsHeight/2, width: controlsWidth, height: controlsHeight},
		Notifications: rectangle{
			x: w/2 - notificationWidth/2, y: margin,
			width: notificationWidth, height: min(150, consoleY-margin-8),
		},
		ChatToggle:        chatToggle,
		MapButton:         mapButton,
		SettingsButton:    settingsButton,
		DiagnosticsButton: diagnosticsButton,
	}
}

func notificationRects(area rectangle, count int) []rectangle {
	const (
		cardHeight = float32(40)
		gap        = float32(6)
		maxVisible = 3
	)
	capacity := max(0, int((area.height+gap)/(cardHeight+gap)))
	count = min(count, min(capacity, maxVisible))
	result := make([]rectangle, count)
	y := area.y
	for i := range result {
		result[i] = rectangle{x: area.x, y: y + float32(i)*(cardHeight+gap), width: area.width, height: cardHeight}
	}
	return result
}

type controlReferenceLine struct {
	Input, Action string
}

func controlReference(settings Settings) []controlReferenceLine {
	return []controlReferenceLine{
		{Input: settings.Bindings["controls"], Action: "Open / close this control reference"},
		{Input: "LMB empty space / hold", Action: "Travel / retarget destination"},
		{Input: "LMB asteroid", Action: "Select asteroid target"},
		{Input: settings.Bindings["mine"], Action: "Start / stop mining selected asteroid"},
		{Input: settings.Bindings["station"], Action: "Return to station / open or close while docked"},
		{Input: settings.Bindings["world_map"], Action: "Open / close world map outside station"},
		{Input: "LMB saved map destination", Action: "Start autopilot"},
		{Input: settings.Bindings["cancel_autopilot"], Action: "Cancel active autopilot"},
		{Input: settings.Bindings["lock_heading"], Action: "Lock the held flight heading"},
		{Input: "Enter", Action: "Open chat / send message"},
		{Input: "LMB player or chat identity", Action: "Open player profile"},
		{Input: settings.Bindings["settings"], Action: "Open / close local settings"},
		{Input: settings.Bindings["diagnostics"], Action: "Toggle development diagnostics"},
		{Input: "Escape", Action: "Close controls, station, or profile"},
		{Input: "Tab in station", Action: "Open next station tab"},
	}
}

type notificationKind string

const (
	notificationDiscovery   notificationKind = "DISCOVERY"
	notificationAchievement notificationKind = "ACHIEVEMENT"
	notificationTitle       notificationKind = "TITLE"
	notificationShip        notificationKind = "SHIP UNLOCK"
	notificationCollection  notificationKind = "COLLECTION"
	notificationCargo       notificationKind = "CARGO FULL"
)

type notification struct {
	ID      string
	Kind    notificationKind
	Message string
	At      time.Time
}

func notificationFromWire(value *spaceminerpb.ProgressNotification, at time.Time) (notification, bool) {
	if value == nil || value.Id == "" || value.Label == "" {
		return notification{}, false
	}
	kinds := map[spaceminerpb.ProgressNotificationKind]notificationKind{spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_DISCOVERY: notificationDiscovery, spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_ACHIEVEMENT: notificationAchievement, spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_TITLE: notificationTitle, spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_SHIP_UNLOCK: notificationShip, spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_COLLECTION_MILESTONE: notificationCollection}
	kind, ok := kinds[value.Kind]
	if !ok {
		return notification{}, false
	}
	return notification{ID: value.Id, Kind: kind, Message: value.Label, At: at}, true
}

func notificationLifetime(reduced bool) time.Duration {
	if reduced {
		return 4 * time.Second
	}
	return 6 * time.Second
}

func visibleNotifications(values []notification, now time.Time, reduced bool) []notification {
	cutoff := now.Add(-notificationLifetime(reduced))
	result := values[:0]
	for _, value := range values {
		if !value.At.Before(cutoff) {
			result = append(result, value)
		}
	}
	return result
}

func mapBounds(personal exploration.Map, station movement.Point) (movement.Point, float64) {
	points := []movement.Point{station}
	for _, v := range personal.Destinations {
		points = append(points, v.Point)
	}
	for _, v := range personal.Markers {
		points = append(points, v.Point)
	}
	center := movement.Point{}
	for _, p := range points {
		center.X += p.X
		center.Y += p.Y
	}
	center.X /= float64(len(points))
	center.Y /= float64(len(points))
	radius := 500.0
	for _, p := range points {
		radius = math.Max(radius, math.Hypot(p.X-center.X, p.Y-center.Y)*1.2)
	}
	return center, radius
}

func sortedCoordinates(values map[string]exploration.SavedCoordinate) []exploration.SavedCoordinate {
	result := make([]exploration.SavedCoordinate, 0, len(values))
	for _, value := range values {
		result = append(result, value)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Label != result[j].Label {
			return result[i].Label < result[j].Label
		}
		return result[i].ID < result[j].ID
	})
	return result
}

type frameStats struct {
	Last         time.Time
	Update, Draw time.Duration
	Frames       uint64
	FPS          float64
}

type renderFrameStats struct {
	World, Effects, UI                 time.Duration
	TotalObjects, DrawnObjects         int
	TotalPlayerShips, DrawnPlayerShips int
	ActiveEffects                      int
}

func (s *frameStats) finish(now time.Time) {
	if !s.Last.IsZero() {
		delta := now.Sub(s.Last)
		if delta > 0 {
			s.FPS = 1 / delta.Seconds()
		}
	}
	s.Last = now
	s.Frames++
}

func diagnosticLines(fps float64, update, draw, ping time.Duration, inboundMessages, inboundBytes uint64, subscribed int, content, correction string) []string {
	return []string{
		fmt.Sprintf("FPS %.0f  FRAME %.2f ms", fps, durationMillis(update+draw)),
		fmt.Sprintf("UPDATE %.2f ms  DRAW %.2f ms", durationMillis(update), durationMillis(draw)),
		fmt.Sprintf("PING %.0f ms", durationMillis(ping)),
		fmt.Sprintf("TRAFFIC IN %d msg / %d B  OUT unavailable", inboundMessages, inboundBytes), fmt.Sprintf("ENTITIES %d subscribed  VISIBLE/DRAWN unavailable", subscribed),
		"INTEREST server-filtered  GRID unavailable", "CONTENT " + content,
		"CORRECTION " + correction,
	}
}

func diagnosticLineStep(height float32, count int) float32 {
	if count <= 1 {
		return 0
	}
	// Reserve enough bottom room for the font's descent even when the panel is
	// height-capped on short windows.
	return min(28, max(16, (height-34)/float32(count-1)))
}
func durationMillis(v time.Duration) float64 { return float64(v) / float64(time.Millisecond) }

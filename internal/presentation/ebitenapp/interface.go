package ebitenapp

import (
	"math"
	"sort"
	"time"

	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/movement"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

type adaptiveFlightLayout struct {
	Dock, Risk                  rectangle
	ChatCollapsed, ChatExpanded rectangle
	MapButton, SettingsButton   rectangle
	DebugRadar, ReturnChip      rectangle
}

type interfaceLayout struct {
	Scale                   float32
	Flight                  adaptiveFlightLayout
	Map, Station, Profile   rectangle
	Controls, Notifications rectangle
}

type worldMapLayout struct {
	Panel, Close, SaveLocation, MapArea, Biomes, Destinations, Markers, Legend rectangle
	Rename, Delete, RouteStation, ZoomIn, ZoomOut, ResetView                   rectangle
}

type settingsLayout struct {
	Panel, Close                        rectangle
	World, Audio, Presence, KeyBindings rectangle
	Rows                                map[string]rectangle
}

func settingsPanelLayout(panel rectangle) settingsLayout {
	width := min(1080, panel.width*.94)
	height := min(650, panel.height*.94)
	r := rectangle{x: panel.x + (panel.width-width)/2, y: panel.y + (panel.height-height)/2, width: width, height: height}
	inset, gap := float32(24), float32(16)
	content := rectangle{x: r.x + inset, y: r.y + 88, width: r.width - inset*2, height: r.height - 112}
	bindingsHeight := min(float32(196), content.height*.38)
	topHeight := content.height - bindingsHeight - gap
	worldWidth := content.width * .61
	world := rectangle{x: content.x, y: content.y, width: worldWidth, height: topHeight}
	rightWidth := content.width - worldWidth - gap
	audioHeight := min(float32(116), topHeight*.4)
	audio := rectangle{x: world.x + world.width + gap, y: content.y, width: rightWidth, height: audioHeight}
	presence := rectangle{x: audio.x, y: audio.y + audio.height + gap, width: rightWidth, height: topHeight - audioHeight - gap}
	keyBindings := rectangle{x: content.x, y: content.y + topHeight + gap, width: content.width, height: bindingsHeight}
	rows := map[string]rectangle{}
	worldGap := float32(10)
	worldRowY := world.y + 66
	worldRowHeight := max(float32(54), (world.height-76-worldGap)/2)
	worldColumnWidth := (world.width - 28 - worldGap) / 2
	for i, name := range []string{"vsync", "background", "reduced", "quality"} {
		col, row := i%2, i/2
		rows[name] = rectangle{
			x:     world.x + 14 + float32(col)*(worldColumnWidth+worldGap),
			y:     worldRowY + float32(row)*(worldRowHeight+worldGap),
			width: worldColumnWidth, height: worldRowHeight,
		}
	}
	rows["volume"] = rectangle{x: audio.x + 14, y: audio.y + 58, width: audio.width - 28, height: audio.height - 70}
	presenceRows := uiRowStack{Bounds: rectangle{x: presence.x + 14, y: presence.y + 58, width: presence.width - 28, height: presence.height - 68}, Count: 3, Gap: 5, MaxHeight: 34}.Rects()
	for i, name := range []string{"indicators", "own_label", "chat"} {
		if i < len(presenceRows) {
			rows[name] = presenceRows[i]
		}
	}
	keyActions := []string{"lock_heading", "mine", "world_map", "cancel_autopilot", "station", "settings", "controls"}
	keyGap := float32(10)
	keyWidth := (keyBindings.width - 28 - keyGap*3) / 4
	keyStart := min(float32(56), max(float32(42), keyBindings.height*.3))
	keyHeight := max(float32(28), (keyBindings.height-keyStart-12-keyGap)/2)
	for i, name := range keyActions {
		col, row := i%4, i/4
		rows[name] = rectangle{x: keyBindings.x + 14 + float32(col)*(keyWidth+keyGap), y: keyBindings.y + keyStart + float32(row)*(keyHeight+keyGap), width: keyWidth, height: keyHeight}
	}
	return settingsLayout{
		Panel: r, Close: rectangle{x: r.x + r.width - 58, y: r.y + 16, width: 42, height: 42},
		World: world, Audio: audio, Presence: presence, KeyBindings: keyBindings, Rows: rows,
	}
}

const (
	profileReferenceWidth  = float32(940)
	profileReferenceHeight = float32(590)
	profileContentInset    = float32(16)
	profileCloseWidth      = float32(42)
)

func worldMapPanelLayout(panel rectangle) worldMapLayout {
	s := min(panel.width/1020, panel.height/650)
	padding := float32(20) * s
	headerHeight := float32(74) * s
	railWidth := min(float32(288)*s, panel.width*.36)
	mapWidth := panel.width - railWidth - 48*s
	contentHeight := panel.height - headerHeight - 88*s
	sidebarX := panel.x + padding + mapWidth + 20*s
	return worldMapLayout{
		Panel:        panel,
		Close:        rectangle{x: panel.x + panel.width - 56*s, y: panel.y + 16*s, width: 42 * s, height: 42 * s},
		MapArea:      rectangle{x: panel.x + padding, y: panel.y + headerHeight, width: mapWidth, height: contentHeight},
		Destinations: rectangle{x: sidebarX, y: panel.y + headerHeight + 26*s, width: railWidth, height: 178 * s},
		Biomes:       rectangle{x: sidebarX, y: panel.y + headerHeight + 238*s, width: railWidth, height: 112 * s},
		Markers:      rectangle{x: sidebarX, y: panel.y + headerHeight + 384*s, width: railWidth, height: max(float32(0), contentHeight-384*s)},
		Legend:       rectangle{x: panel.x + padding, y: panel.y + panel.height - 66*s, width: panel.width - 290*s, height: 46 * s},
		RouteStation: rectangle{x: panel.x + panel.width - 254*s, y: panel.y + panel.height - 66*s, width: 234 * s, height: 46 * s},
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
	u := min(controls.width/880, controls.height/640)
	return rectangle{x: controls.x + controls.width - 58*u, y: controls.y + 16*u, width: 42 * u, height: 42 * u}
}

func profileCloseRect(profile rectangle) rectangle {
	u := min(profile.width/940, profile.height/590)
	return rectangle{x: profile.x + profile.width - 58*u, y: profile.y + 16*u, width: 42 * u, height: 42 * u}
}

func layoutFor(width, height int, userScale float64) interfaceLayout {
	// User scale expresses preference inside viewport caps. It is not multiplied
	// by an automatic viewport scale, which would compound into oversized UI.
	s := float32(math.Max(.75, math.Min(1.5, userScale)))
	w, h := float32(width), float32(height)
	margin := min(float32(48), max(float32(20), min(w, h)*.04))
	flightScale := min(s, max(float32(.75), (w-2*margin)/1240), max(float32(.75), (h-2*margin)/680))
	bottom := h - 24*flightScale
	dockWidth := min(620*flightScale, max(360*flightScale, w-2*(margin+278*flightScale+18*flightScale)))
	dock := rectangle{x: (w - dockWidth) / 2, y: bottom - 58*flightScale, width: dockWidth, height: 58 * flightScale}
	risk := rectangle{x: dock.x, y: dock.y - 66*flightScale, width: dock.width, height: 56 * flightScale}
	chatWidth := min(374*flightScale, max(260*flightScale, (w-dockWidth)/2-margin-18*flightScale))
	chatCollapsed := rectangle{x: margin, y: bottom - 82*flightScale, width: chatWidth, height: 82 * flightScale}
	chatExpanded := rectangle{x: margin, y: bottom - 254*flightScale, width: min(404*flightScale, w-2*margin), height: 254 * flightScale}
	buttonSize := 48 * flightScale
	settingsButton := rectangle{x: w - margin - buttonSize, y: bottom - buttonSize, width: buttonSize, height: buttonSize}
	mapButton := rectangle{x: settingsButton.x - buttonSize - 10*flightScale, y: settingsButton.y, width: buttonSize, height: buttonSize}
	radarSize := min(248*flightScale, h*.34)
	debugRadar := rectangle{x: w - margin - radarSize, y: settingsButton.y - 16*flightScale - radarSize, width: radarSize, height: radarSize}
	returnChip := rectangle{x: (w - 390*flightScale) / 2, y: margin, width: 390 * flightScale, height: 46 * flightScale}

	mapWidth := min(1020*s, w-72)
	mapHeight := min(650*s, h-72)
	stationScale := min(s, (w-64)/1080, (h-64)/690)
	stationWidth := 1080 * stationScale
	stationHeight := 690 * stationScale
	if stationHeight > h-2*margin {
		stationHeight = h - 2*margin
		stationWidth = stationHeight * 1080 / 690
	}
	stationX := w/2 - stationWidth/2
	stationY := h/2 - stationHeight/2
	profileScale := min(s, (w-64)/profileReferenceWidth, (h-64)/profileReferenceHeight)
	profileWidth := profileReferenceWidth * profileScale
	profileHeight := profileReferenceHeight * profileScale
	controlsWidth := min(880*s, w-2*margin)
	controlsHeight := min(640*s, h-2*margin)

	notificationWidth := min(340, w*.34)
	return interfaceLayout{
		Scale: s,
		Flight: adaptiveFlightLayout{
			Dock: dock, Risk: risk, ChatCollapsed: chatCollapsed, ChatExpanded: chatExpanded,
			MapButton: mapButton, SettingsButton: settingsButton, DebugRadar: debugRadar, ReturnChip: returnChip,
		},
		Map:      rectangle{x: w/2 - mapWidth/2, y: h/2 - mapHeight/2, width: mapWidth, height: mapHeight},
		Station:  rectangle{x: stationX, y: stationY, width: stationWidth, height: stationHeight},
		Profile:  rectangle{x: w/2 - profileWidth/2, y: h/2 - profileHeight/2, width: profileWidth, height: profileHeight},
		Controls: rectangle{x: w/2 - controlsWidth/2, y: h/2 - controlsHeight/2, width: controlsWidth, height: controlsHeight},
		Notifications: rectangle{
			x: w/2 - notificationWidth/2, y: margin,
			width: notificationWidth, height: min(150, dock.y-margin-8),
		},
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
		{Input: settings.Bindings["controls"], Action: "Control reference"},
		{Input: "LMB", Action: "Select asteroid target"},
		{Input: settings.Bindings["mine"], Action: "Mining beam"},
		{Input: settings.Bindings["station"], Action: "Station"},
		{Input: settings.Bindings["world_map"], Action: "Personal map"},
		{Input: "LMB", Action: "Start autopilot"},
		{Input: settings.Bindings["cancel_autopilot"], Action: "Cancel autopilot"},
		{Input: settings.Bindings["lock_heading"], Action: "Heading lock"},
		{Input: "Enter", Action: "Global chat"},
		{Input: "LMB", Action: "Public profile"},
		{Input: settings.Bindings["settings"], Action: "Settings"},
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

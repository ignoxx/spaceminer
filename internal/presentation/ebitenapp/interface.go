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
	padding := float32(20)
	headerHeight := float32(74)
	footerHeight := float32(70)
	railWidth := min(float32(300), panel.width*.30)
	mapWidth := panel.width - railWidth - 3*padding
	sidebarX := panel.x + 2*padding + mapWidth
	sidebarWidth := railWidth
	contentHeight := panel.height - headerHeight - footerHeight
	destinationHeight := min(float32(210), contentHeight*.36)
	biomeHeight := min(float32(168), contentHeight*.30)
	markersY := panel.y + headerHeight + destinationHeight + biomeHeight + 44
	return worldMapLayout{
		Panel:        panel,
		Close:        rectangle{x: panel.x + panel.width - 56, y: panel.y + 16, width: 42, height: 42},
		SaveLocation: rectangle{x: panel.x + panel.width - 224, y: panel.y + 18, width: 152, height: 38},
		MapArea:      rectangle{x: panel.x + padding, y: panel.y + headerHeight, width: mapWidth, height: contentHeight},
		Destinations: rectangle{x: sidebarX, y: panel.y + headerHeight + 24, width: sidebarWidth, height: destinationHeight - 24},
		Biomes:       rectangle{x: sidebarX, y: panel.y + headerHeight + destinationHeight + 22, width: sidebarWidth, height: biomeHeight - 22},
		Markers:      rectangle{x: sidebarX, y: markersY + 22, width: sidebarWidth, height: max(float32(0), panel.y+panel.height-footerHeight-markersY-22)},
		Legend:       rectangle{x: panel.x + padding, y: panel.y + panel.height - 56, width: mapWidth, height: 42},
		Rename:       rectangle{x: panel.x + padding, y: panel.y + panel.height - 54, width: 104, height: 38},
		Delete:       rectangle{x: panel.x + padding + 112, y: panel.y + panel.height - 54, width: 104, height: 38},
		RouteStation: rectangle{x: sidebarX, y: panel.y + panel.height - 54, width: sidebarWidth, height: 38},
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
		Scale: s,
		Flight: adaptiveFlightLayout{
			Dock: dock, Risk: risk, ChatCollapsed: chatCollapsed, ChatExpanded: chatExpanded,
			MapButton: mapButton, SettingsButton: settingsButton, DebugRadar: debugRadar, ReturnChip: returnChip,
		},
		Map:      rectangle{x: w/2 - mapWidth/2, y: h/2 - mapHeight/2, width: mapWidth, height: mapHeight},
		Station:  rectangle{x: stationX, y: stationY, width: stationWidth, height: stationHeight},
		Profile:  rectangle{x: w - margin - profileWidth, y: h/2 - profileHeight/2, width: profileWidth, height: profileHeight},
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

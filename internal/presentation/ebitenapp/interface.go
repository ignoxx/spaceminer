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

type interfaceLayout struct {
	Scale                                                     float32
	Status, Chat, Minimap, Map, Diagnostics, Station, Profile rectangle
	Controls                                                  rectangle
}

func stationAccessRect(status rectangle) rectangle {
	return rectangle{x: status.x + 24, y: status.y + status.height - 38, width: (status.width - 60) * .62, height: 28}
}

func controlsAccessRect(status rectangle) rectangle {
	station := stationAccessRect(status)
	x := station.x + station.width + 12
	return rectangle{x: x, y: station.y, width: status.x + status.width - 24 - x, height: station.height}
}

func controlsCloseRect(controls rectangle) rectangle {
	return rectangle{x: controls.x + controls.width - 150, y: controls.y + 20, width: 120, height: 34}
}

func layoutFor(width, height int, userScale float64) interfaceLayout {
	// Logical coordinates stay on the reference canvas; user scaling changes
	// panel footprints while edge anchors remain stable on ultrawide displays.
	s := float32(math.Max(.75, math.Min(1.5, userScale)))
	margin := float32(48)
	mapWidth := min(1440*s, float32(width)-2*margin)
	mapHeight := min(1000*s, float32(height)-2*margin)
	controlsWidth := min(1000*s, float32(width)-2*margin)
	controlsHeight := min(760*s, float32(height)-2*margin)
	return interfaceLayout{
		Scale:       s,
		Status:      rectangle{x: margin, y: margin, width: min(650*s, float32(width)-2*margin), height: 300 * s},
		Chat:        rectangle{x: margin, y: float32(height) - margin - 310*s, width: 680 * s, height: 310 * s},
		Minimap:     rectangle{x: float32(width) - margin - 360*s, y: margin, width: 360 * s, height: 360 * s},
		Map:         rectangle{x: float32(width)/2 - mapWidth/2, y: float32(height)/2 - mapHeight/2, width: mapWidth, height: mapHeight},
		Diagnostics: rectangle{x: float32(width) - margin - 430*s, y: float32(height) - margin - 250*s, width: 430 * s, height: 250 * s},
		Station:     rectangle{x: float32(width)/2 - 560*s, y: float32(height)/2 - 390*s, width: 1120 * s, height: 780 * s},
		Profile:     rectangle{x: float32(width) - margin - 600*s, y: 430 * s, width: 600 * s, height: 460 * s},
		Controls:    rectangle{x: float32(width)/2 - controlsWidth/2, y: float32(height)/2 - controlsHeight/2, width: controlsWidth, height: controlsHeight},
	}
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
		{Input: settings.Bindings["station"], Action: "Open / close station while docked"},
		{Input: settings.Bindings["world_map"], Action: "Open / close world map outside station"},
		{Input: "LMB saved map destination", Action: "Start autopilot"},
		{Input: settings.Bindings["cancel_autopilot"], Action: "Cancel active autopilot"},
		{Input: settings.Bindings["settings"] + " → Minimap panel", Action: "Show / hide nearby minimap context"},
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
	return notification{Kind: kind, Message: value.Label, At: at}, true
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
	sort.Slice(result, func(i, j int) bool { return result[i].Label < result[j].Label })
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
func durationMillis(v time.Duration) float64 { return float64(v) / float64(time.Millisecond) }

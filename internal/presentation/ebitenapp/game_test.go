package ebitenapp

import (
	"fmt"
	"testing"
	"time"

	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

func TestAsteroidHitTestingUsesWorldCoordinates(t *testing.T) {
	now := time.Unix(10, 0)
	asteroids := map[string]asteroidView{
		"authoritative": {
			state: &spaceminerpb.AsteroidState{
				AsteroidId: "authoritative",
				Position:   &spaceminerpb.QuantizedPoint{X: 10000, Y: -4000},
			},
			receivedAt: now,
		},
	}
	if id, hit := asteroidAt(movement.Point{X: 1002, Y: -399}, asteroids, now, 28); !hit || id != "authoritative" {
		t.Fatalf("hit = %q, %v", id, hit)
	}
	if _, hit := asteroidAt(movement.Point{X: 0, Y: 0}, asteroids, now, 28); hit {
		t.Fatal("hit asteroid outside world-space radius")
	}
}

func TestShipHitTestingExcludesOwnShipAndCapturesOtherEntity(t *testing.T) {
	now := time.Unix(1, 0)
	flights := map[string]*gameclient.Flight{"me": {State: movement.State{Position: movement.Point{X: 0}, UpdatedAt: now}}, "other": {State: movement.State{Position: movement.Point{X: 100}, UpdatedAt: now}}}
	if !shipAt(movement.Point{X: 101}, flights, "me", now, 28) {
		t.Fatal("other ship not interactive")
	}
	if id, hit := shipIDAt(movement.Point{X: 101}, flights, "me", now, 28); !hit || id != "other" {
		t.Fatalf("profile ship hit=%q, %v", id, hit)
	}
	if shipAt(movement.Point{}, flights, "me", now, 28) {
		t.Fatal("own ship captured movement")
	}
}

func TestStationWorkspaceOwnsInputAndUsesProgressiveTabs(t *testing.T) {
	g := &game{settings: DefaultSettings(), stationOpen: true, station: &spaceminerpb.StationState{Docked: true, OwnedShips: []*spaceminerpb.OwnedShip{{ShipId: "starter", Usable: true}}}}
	layout := layoutFor(2560, 1440, 1)
	if !g.uiAt(layout.Station.x+10, layout.Station.y+10, layout) {
		t.Fatal("station workspace leaked input to world")
	}
	if len(stationTabs) != 6 || stationTabs[0] != "CARGO" || stationTabs[5] != "PROFILE" {
		t.Fatalf("station tabs=%v", stationTabs)
	}
	if g.ownedShip("starter") == nil || g.ownedShip("hidden") != nil {
		t.Fatal("hangar ownership projection is not authoritative")
	}
}

func TestUIOwnsPanelAndModalInput(t *testing.T) {
	g := &game{settings: DefaultSettings()}
	layout := layoutFor(2560, 1440, 1)
	if !g.uiAt(layout.Status.x+1, layout.Status.y+1, layout) {
		t.Fatal("status click leaked to world")
	}
	if g.uiAt(1200, 700, layout) {
		t.Fatal("uncovered world point treated as UI")
	}
	g.worldMapOpen = true
	if !g.uiAt(10, 10, layout) {
		t.Fatal("world-map modal allowed world movement")
	}
}

func TestWorldMapSavedRowsSelectAuthoritativePersonalDestination(t *testing.T) {
	g := &game{personalMap: exploration.NewMap()}
	g.personalMap.Destinations["alpha"] = exploration.SavedCoordinate{ID: "alpha", Label: "Alpha", Point: movement.Point{X: 10}}
	layout := layoutFor(2560, 1440, 1)
	id, ok := g.worldMapDestinationAt(layout.Map.x+layout.Map.width*.75, layout.Map.y+215, layout)
	if !ok || id != "alpha" {
		t.Fatalf("destination = %q, %v", id, ok)
	}
}

func TestFrameStatsUseElapsedTimeAtHighRefresh(t *testing.T) {
	stats := frameStats{Last: time.Unix(10, 0)}
	stats.finish(stats.Last.Add(time.Second / 144))
	if stats.FPS < 143 || stats.FPS > 145 {
		t.Fatalf("FPS = %v", stats.FPS)
	}
}

func TestRecoveryReplacesStaleTravelForAutopilotOrdinaryAndMissingPlayer(t *testing.T) {
	auto := recoveredTravel([]*spaceminerpb.MovementUpdate{{ShipId: "me", Moving: true, TravelMode: spaceminerpb.TravelMode_TRAVEL_MODE_AUTOPILOT, Destination: &spaceminerpb.QuantizedPoint{X: 100}}}, "me")
	if auto.ActiveAutopilot == nil || auto.OrdinaryDestination != nil {
		t.Fatalf("auto=%+v", auto)
	}
	ordinary := recoveredTravel([]*spaceminerpb.MovementUpdate{{ShipId: "me", Moving: true, Destination: &spaceminerpb.QuantizedPoint{X: 200}}}, "me")
	if ordinary.ActiveAutopilot != nil || ordinary.OrdinaryDestination == nil {
		t.Fatalf("ordinary=%+v", ordinary)
	}
	cleared := recoveredTravel(nil, "me")
	if cleared.ActiveAutopilot != nil || cleared.OrdinaryDestination != nil || cleared.SelectedSaved != nil {
		t.Fatalf("cleared=%+v", cleared)
	}
}

func TestRevealedTileCoverageHasArea(t *testing.T) {
	r, ok := revealedTileRect(exploration.Tile{X: 0, Y: 0}, 250, movement.Point{}, 1000, rectangle{x: 0, y: 0, width: 800, height: 800})
	if !ok || r.width < 90 || r.height < 90 {
		t.Fatalf("coverage=%+v ok=%v", r, ok)
	}
}

func TestDiscoveredBiomeFilterNeverIncludesHiddenContent(t *testing.T) {
	g := game{personalMap: exploration.NewMap(), content: sessionContent{biomes: []session.BiomeDefinition{{ID: "known", Name: "Known"}, {ID: "hidden", Name: "Hidden"}}}}
	g.personalMap.Biomes["known"] = struct{}{}
	var names []string
	for _, b := range g.content.biomes {
		if _, ok := g.personalMap.Biomes[b.ID]; ok {
			names = append(names, b.Name)
		}
	}
	if len(names) != 1 || names[0] != "Known" {
		t.Fatalf("names=%v", names)
	}
}

func TestAllAuthoritativeProgressNotificationsMapToDistinctNonblockingKinds(t *testing.T) {
	kinds := []spaceminerpb.ProgressNotificationKind{spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_DISCOVERY, spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_ACHIEVEMENT, spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_TITLE, spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_SHIP_UNLOCK, spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_COLLECTION_MILESTONE}
	seen := map[notificationKind]bool{}
	for i, kind := range kinds {
		n, ok := notificationFromWire(&spaceminerpb.ProgressNotification{Id: fmt.Sprint(i), Kind: kind, Label: "event"}, time.Now())
		if !ok {
			t.Fatalf("kind %v rejected", kind)
		}
		seen[n.Kind] = true
	}
	if len(seen) != 5 {
		t.Fatalf("mapped kinds=%v", seen)
	}
}

func TestBiomeAtUsesStableDirectionalBoundaries(t *testing.T) {
	world := session.WorldDefinition{SafeZoneRadius: 100}
	biomes := []session.BiomeDefinition{
		{ID: "safe", Name: "Safe", MinDistance: 0, MaxDistance: 100, ArcDegrees: 360},
		{ID: "east", Name: "East", MinDistance: 100, MaxDistance: 1000, DirectionDegrees: 0, ArcDegrees: 180},
		{ID: "west", Name: "West", MinDistance: 100, MaxDistance: 1000, DirectionDegrees: 180, ArcDegrees: 180},
	}
	if got := biomeAt(movement.Point{X: 99}, world, biomes).ID; got != "safe" {
		t.Fatalf("safe biome = %q", got)
	}
	if got := biomeAt(movement.Point{X: -100}, world, biomes).ID; got != "west" {
		t.Fatalf("west biome = %q", got)
	}
}

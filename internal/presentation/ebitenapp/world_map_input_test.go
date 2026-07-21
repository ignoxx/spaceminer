package ebitenapp

import (
	"context"
	"testing"
	"time"

	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/session"
)

func TestWorldMapCoordinateButtonsStartTheCorrectTextInput(t *testing.T) {
	g := &game{
		session:      &gameclient.GameSession{Initial: session.InitialState{World: session.WorldSnapshot{PlayerShipID: "me"}}},
		playerShipID: "me", width: 1280, height: 720, settings: DefaultSettings(), worldMapOpen: true,
		personalMap: exploration.NewMap(), content: sessionContent{world: session.WorldDefinition{}},
	}
	mapLayout := worldMapPanelLayout(layoutFor(g.width, g.height, g.settings.UIScale).Map)
	if err := g.handleWorldMapClick(int(mapLayout.AddMarker.x+2), int(mapLayout.AddMarker.y+2)); err != nil {
		t.Fatal(err)
	}
	if !g.mapMarkerTyping || g.mapMarkerKind != mapCoordinateMarker {
		t.Fatalf("marker action state typing=%v kind=%v", g.mapMarkerTyping, g.mapMarkerKind)
	}
	g.cancelMapMarkerInput()
	if err := g.handleWorldMapClick(int(mapLayout.AddDestination.x+2), int(mapLayout.AddDestination.y+2)); err != nil {
		t.Fatal(err)
	}
	if !g.mapMarkerTyping || g.mapMarkerKind != mapCoordinateDestination {
		t.Fatalf("destination action state typing=%v kind=%v", g.mapMarkerTyping, g.mapMarkerKind)
	}
}

type fakeMapSaver struct {
	markers      []exploration.SavedCoordinate
	destinations []exploration.SavedCoordinate
}

func (f *fakeMapSaver) SaveMarker(_ context.Context, value exploration.SavedCoordinate) error {
	f.markers = append(f.markers, value)
	return nil
}

func (f *fakeMapSaver) SaveDestination(_ context.Context, value exploration.SavedCoordinate) error {
	f.destinations = append(f.destinations, value)
	return nil
}

func TestWorldMapCoordinateInputSavesOneKindAtCurrentPosition(t *testing.T) {
	fake := &fakeMapSaver{}
	now := time.Unix(100, 0)
	g := &game{
		saver: fake, playerShipID: "me", width: 1280, height: 720, settings: DefaultSettings(), worldMapOpen: true,
		mapMarkerTyping: true, mapMarkerInput: "  camp  ", mapMarkerKind: mapCoordinateMarker,
		flights: map[string]*gameclient.Flight{"me": {State: movement.State{
			Position: movement.Point{X: 100, Y: 200}, Destination: movement.Point{X: 200, Y: 200}, Speed: 10, UpdatedAt: now.Add(-time.Second),
		}}},
		personalMap: exploration.NewMap(), content: sessionContent{world: session.WorldDefinition{}},
	}
	if err := g.submitMapMarkerInputAt(now); err != nil {
		t.Fatal(err)
	}
	if len(fake.markers) != 1 || len(fake.destinations) != 0 {
		t.Fatalf("marker action saved markers=%d destinations=%d", len(fake.markers), len(fake.destinations))
	}
	marker := fake.markers[0]
	if marker.Label != "camp" || marker.ID == "" || marker.Point != (movement.Point{X: 110, Y: 200}) {
		t.Fatalf("saved marker = %+v", marker)
	}

	g.mapMarkerTyping, g.mapMarkerInput, g.mapMarkerKind = true, "home", mapCoordinateDestination
	if err := g.submitMapMarkerInputAt(now); err != nil {
		t.Fatal(err)
	}
	if len(fake.markers) != 1 || len(fake.destinations) != 1 {
		t.Fatalf("separate actions saved markers=%d destinations=%d", len(fake.markers), len(fake.destinations))
	}

	g.mapMarkerTyping, g.mapMarkerInput = true, "   "
	fake.markers, fake.destinations = nil, nil
	if err := g.submitMapMarkerInputAt(now); err != nil || len(fake.markers) != 0 || len(fake.destinations) != 0 {
		t.Fatalf("empty label saved coordinates or failed: markers=%d destinations=%d err=%v", len(fake.markers), len(fake.destinations), err)
	}
	g.mapMarkerTyping, g.mapMarkerInput, g.saver = true, "camp", nil
	if err := g.submitMapMarkerInputAt(now); err != nil {
		t.Fatalf("nil saver: %v", err)
	}
	g.mapMarkerTyping, g.mapMarkerInput = true, "camp"
	g.cancelMapMarkerInput()
	if g.mapMarkerTyping || g.mapMarkerInput != "" {
		t.Fatalf("cancel state typing=%v input=%q", g.mapMarkerTyping, g.mapMarkerInput)
	}
}

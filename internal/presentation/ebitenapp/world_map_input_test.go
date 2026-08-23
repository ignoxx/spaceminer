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

func TestWorldMapDoesNotExposeLegacyEditingChrome(t *testing.T) {
	g := &game{
		session:      &gameclient.GameSession{Initial: session.InitialState{World: session.WorldSnapshot{PlayerShipID: "me"}}},
		playerShipID: "me", width: 1280, height: 720, settings: DefaultSettings(), worldMapOpen: true,
		personalMap: exploration.NewMap(), content: sessionContent{world: session.WorldDefinition{}},
	}
	mapLayout := worldMapPanelLayout(layoutFor(g.width, g.height, g.settings.UIScale).Map)
	for name, bounds := range map[string]rectangle{"save": mapLayout.SaveLocation, "rename": mapLayout.Rename, "delete": mapLayout.Delete, "zoom in": mapLayout.ZoomIn, "zoom out": mapLayout.ZoomOut, "reset": mapLayout.ResetView} {
		if bounds.width != 0 || bounds.height != 0 {
			t.Fatalf("legacy %s action remains visible: %+v", name, bounds)
		}
	}
}

type fakeMapSaver struct {
	markers                           []exploration.SavedCoordinate
	destinations                      []exploration.SavedCoordinate
	deletedMarker, deletedDestination string
}

func (f *fakeMapSaver) SaveMarker(_ context.Context, value exploration.SavedCoordinate) error {
	f.markers = append(f.markers, value)
	return nil
}

func (f *fakeMapSaver) SaveDestination(_ context.Context, value exploration.SavedCoordinate) error {
	f.destinations = append(f.destinations, value)
	return nil
}

func (f *fakeMapSaver) DeleteMarker(_ context.Context, id string) error {
	f.deletedMarker = id
	return nil
}

func (f *fakeMapSaver) DeleteDestination(_ context.Context, id string) error {
	f.deletedDestination = id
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

func TestWorldMapRenamePreservesIdentityAndDeleteUsesCoordinateKind(t *testing.T) {
	fake := &fakeMapSaver{}
	point := movement.Point{X: 71, Y: -22}
	g := &game{
		saver: fake,
		personalMap: exploration.Map{
			Markers:      map[string]exploration.SavedCoordinate{},
			Destinations: map[string]exploration.SavedCoordinate{"forge": {ID: "forge", Label: "Old", Point: point}},
		},
		mapSelectedID: "forge", mapEditingID: "forge", mapMarkerTyping: true,
		mapMarkerInput: "Ember Forge", mapMarkerKind: mapCoordinateDestination,
	}
	if err := g.submitMapMarkerInputAt(time.Unix(200, 0)); err != nil {
		t.Fatal(err)
	}
	if len(fake.destinations) != 1 || fake.destinations[0] != (exploration.SavedCoordinate{ID: "forge", Label: "Ember Forge", Point: point}) {
		t.Fatalf("rename created or moved coordinate: %+v", fake.destinations)
	}
	if err := g.deleteSelectedMapCoordinate(); err != nil {
		t.Fatal(err)
	}
	if fake.deletedDestination != "forge" || fake.deletedMarker != "" {
		t.Fatalf("typed deletion destination=%q marker=%q", fake.deletedDestination, fake.deletedMarker)
	}
}

func TestSortedCoordinatesUseStableIdentityTieBreak(t *testing.T) {
	values := map[string]exploration.SavedCoordinate{
		"z": {ID: "z", Label: "Same"},
		"a": {ID: "a", Label: "Same"},
	}
	got := sortedCoordinates(values)
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "z" {
		t.Fatalf("unstable duplicate-label ordering: %+v", got)
	}
}

func TestWorldMapIconHitAndResetView(t *testing.T) {
	point := movement.Point{X: 400, Y: -200}
	g := &game{
		width: 1280, height: 720, settings: DefaultSettings(),
		personalMap: exploration.Map{
			Markers:      map[string]exploration.SavedCoordinate{"camp": {ID: "camp", Label: "Camp", Point: point}},
			Destinations: map[string]exploration.SavedCoordinate{},
		},
		content: sessionContent{world: session.WorldDefinition{}},
	}
	panel := worldMapPanelLayout(layoutFor(g.width, g.height, 1).Map)
	g.resetWorldMapView()
	x, y, visible := projectMapPoint(point, g.mapViewCenter, g.mapViewRadius, panel.MapArea)
	if !visible {
		t.Fatal("saved location not visible in reset fit")
	}
	if id, hit := g.worldMapCoordinateIconAt(x, y, panel); !hit || id != "camp" {
		t.Fatalf("icon hit = %q, %v", id, hit)
	}
	g.mapViewRadius = 999999
	g.resetWorldMapView()
	if g.mapViewRadius >= 999999 {
		t.Fatal("fit reset did not restore explored bounds")
	}
}

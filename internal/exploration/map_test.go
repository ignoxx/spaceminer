package exploration

import (
	"testing"

	"github.com/ignoxx/spaceminer/internal/movement"
)

func TestTileAtAdjacentAndNegativeCoordinates(t *testing.T) {
	tests := []struct {
		point movement.Point
		want  Tile
	}{
		{movement.Point{X: 99.9, Y: 0}, Tile{0, 0}},
		{movement.Point{X: 100, Y: 0}, Tile{1, 0}},
		{movement.Point{X: -0.1, Y: -100}, Tile{-1, -1}},
	}
	for _, test := range tests {
		if got := TileAt(test.point, 100); got != test.want {
			t.Errorf("TileAt(%+v) = %+v, want %+v", test.point, got, test.want)
		}
	}
}

func TestSavedCoordinatesRequireKnownTileAndIdentity(t *testing.T) {
	value := SavedCoordinate{ID: "mine", Label: "Mine", Point: movement.Point{X: 10, Y: 10}}
	if err := ValidateSaved(value, false); err == nil {
		t.Fatal("unknown coordinate was accepted")
	}
	if err := ValidateSaved(value, true); err != nil {
		t.Fatalf("known coordinate rejected: %v", err)
	}
	value.ID = ""
	if err := ValidateSaved(value, true); err == nil {
		t.Fatal("empty identity was accepted")
	}
}

func TestSavedCoordinatesMergeMarkersAndDestinations(t *testing.T) {
	personalMap := NewMap()
	personalMap.Markers["ore"] = SavedCoordinate{ID: "ore", Label: "Ore marker", Point: movement.Point{X: 10}}
	personalMap.Markers["shared"] = SavedCoordinate{ID: "shared", Label: "Old marker", Point: movement.Point{X: 20}}
	personalMap.Destinations["home"] = SavedCoordinate{ID: "home", Label: "Home", Point: movement.Point{X: 30}}
	personalMap.Destinations["shared"] = SavedCoordinate{ID: "shared", Label: "Named destination", Point: movement.Point{X: 40}}

	saved := personalMap.SavedCoordinates()
	if len(saved) != 3 || saved["ore"].Point.X != 10 || saved["home"].Point.X != 30 {
		t.Fatalf("merged saved coordinates = %+v", saved)
	}
	if got := saved["shared"]; got.Label != "Named destination" || got.Point.X != 40 {
		t.Fatalf("destination did not win duplicate identity: %+v", got)
	}
}

func TestCloneDoesNotAliasMutableMapState(t *testing.T) {
	original := NewMap()
	original.Tiles[Tile{X: 1}] = struct{}{}
	original.Biomes["safe"] = struct{}{}
	original.Destinations["home"] = SavedCoordinate{ID: "home"}
	original.Markers["ore"] = SavedCoordinate{ID: "ore"}

	snapshot := original.Clone()
	delete(original.Tiles, Tile{X: 1})
	delete(original.Biomes, "safe")
	delete(original.Destinations, "home")
	delete(original.Markers, "ore")

	if len(snapshot.Tiles) != 1 || len(snapshot.Biomes) != 1 || len(snapshot.Destinations) != 1 || len(snapshot.Markers) != 1 {
		t.Fatalf("snapshot changed with source: %+v", snapshot)
	}
}

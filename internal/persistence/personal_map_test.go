package persistence

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/movement"
)

func TestPersonalMapIsIdempotentAccountOwnedAndSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "map.db")
	ctx := context.Background()
	repository, err := OpenSQLite(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	update := ExplorationUpdate{AccountID: "one", Tile: exploration.Tile{X: -1, Y: 2}, BiomeID: "crystal"}
	if err := repository.SaveExploration(ctx, update); err != nil {
		t.Fatal(err)
	}
	if err := repository.SaveExploration(ctx, update); err != nil {
		t.Fatal(err)
	}
	destination := exploration.SavedCoordinate{ID: "home", Label: "Home", Point: movement.Point{X: -25, Y: 250}}
	marker := exploration.SavedCoordinate{ID: "ore", Label: "Ore", Point: movement.Point{X: -10, Y: 210}}
	if err := repository.SaveCoordinate(ctx, "one", Destination, destination); err != nil {
		t.Fatal(err)
	}
	if err := repository.SaveCoordinate(ctx, "one", Marker, marker); err != nil {
		t.Fatal(err)
	}
	renamed := marker
	renamed.Label = "Rich Ore"
	if err := repository.SaveCoordinate(ctx, "one", Marker, renamed); err != nil {
		t.Fatal(err)
	}
	if err := repository.DeleteCoordinate(ctx, "one", Destination, destination.ID); err != nil {
		t.Fatal(err)
	}
	if err := repository.Close(); err != nil {
		t.Fatal(err)
	}
	repository, err = OpenSQLite(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer repository.Close()
	one, err := repository.LoadAccount(ctx, "one")
	if err != nil {
		t.Fatal(err)
	}
	if len(one.PersonalMap.Tiles) != 1 || len(one.PersonalMap.Biomes) != 1 || len(one.PersonalMap.Destinations) != 0 || one.PersonalMap.Markers["ore"] != renamed {
		t.Fatalf("restored map = %+v", one.PersonalMap)
	}
	two, err := repository.LoadAccount(ctx, "two")
	if err != nil {
		t.Fatal(err)
	}
	if len(two.PersonalMap.Tiles) != 0 || len(two.PersonalMap.Biomes) != 0 {
		t.Fatalf("manual coordinate sharing leaked exploration: %+v", two.PersonalMap)
	}
}

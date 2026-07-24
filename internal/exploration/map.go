// Package exploration defines account-owned personal map state.
package exploration

import (
	"fmt"
	"math"

	"github.com/ignoxx/spaceminer/internal/movement"
)

type Tile struct{ X, Y int64 }

func TileAt(point movement.Point, size float64) Tile {
	return Tile{X: int64(math.Floor(point.X / size)), Y: int64(math.Floor(point.Y / size))}
}

type SavedCoordinate struct {
	ID, Label string
	Point     movement.Point
}

type Map struct {
	Tiles        map[Tile]struct{}
	Biomes       map[string]struct{}
	Destinations map[string]SavedCoordinate
	Markers      map[string]SavedCoordinate
}

func NewMap() Map {
	return Map{Tiles: map[Tile]struct{}{}, Biomes: map[string]struct{}{}, Destinations: map[string]SavedCoordinate{}, Markers: map[string]SavedCoordinate{}}
}

// Clone returns a snapshot whose mutable maps do not alias the source.
func (m Map) Clone() Map {
	clone := NewMap()
	for tile := range m.Tiles {
		clone.Tiles[tile] = struct{}{}
	}
	for biome := range m.Biomes {
		clone.Biomes[biome] = struct{}{}
	}
	for id, value := range m.Destinations {
		clone.Destinations[id] = value
	}
	for id, value := range m.Markers {
		clone.Markers[id] = value
	}
	return clone
}

// SavedCoordinates returns every player-authored location that can be used as
// an autopilot target. Destinations win only if legacy data contains the same
// ID in both collections.
func (m Map) SavedCoordinates() map[string]SavedCoordinate {
	result := make(map[string]SavedCoordinate, len(m.Markers)+len(m.Destinations))
	for id, value := range m.Markers {
		result[id] = value
	}
	for id, value := range m.Destinations {
		result[id] = value
	}
	return result
}

func (m Map) Knows(point movement.Point, tileSize float64) bool {
	_, ok := m.Tiles[TileAt(point, tileSize)]
	return ok
}

func ValidateSaved(value SavedCoordinate, known bool) error {
	if value.ID == "" || value.Label == "" {
		return fmt.Errorf("saved coordinate ID and label are required")
	}
	if !known {
		return fmt.Errorf("coordinate is not known on this personal map")
	}
	return nil
}

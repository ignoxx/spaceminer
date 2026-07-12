// Package persistence owns durable account progression storage.
package persistence

import (
	"context"
	"errors"
	"github.com/ignoxx/spaceminer/internal/exploration"
	"maps"
)

var ErrOperationConflict = errors.New("operation ID belongs to a different sale")

type Account struct {
	AccountID      string
	Credits        uint64
	LifetimeScore  uint64
	PersonalMap    exploration.Map
	SelectedShipID string
	Ships          map[string]Ship
	Discoveries    map[string]struct{}
	Statistics     Statistics
}

type Ship struct {
	Usable                                                 bool
	Distance                                               float64
	DurationMillis, Expeditions, CargoUnits, CreditsEarned uint64
	Discoveries                                            map[string]struct{}
}
type Statistics struct {
	Expeditions, DurationMillis, CargoUnits, CreditsEarned uint64
	Distance, FurthestPoint                                float64
}

func (a Account) Clone() Account {
	a.PersonalMap = a.PersonalMap.Clone()
	ships := make(map[string]Ship, len(a.Ships))
	for id, ship := range a.Ships {
		ship.Discoveries = maps.Clone(ship.Discoveries)
		ships[id] = ship
	}
	a.Ships = ships
	a.Discoveries = maps.Clone(a.Discoveries)
	return a
}

type Sale struct {
	OperationID   string
	AccountID     string
	CreditsEarned uint64
}

type SaleResult struct {
	OperationID   string
	AccountID     string
	CreditsEarned uint64
	Credits       uint64
	LifetimeScore uint64
}

// Repository keeps game logic independent from the concrete durable store.
type Repository interface {
	LoadAccount(context.Context, string) (Account, error)
	ApplySale(context.Context, Sale) (SaleResult, error)
	SaveExploration(context.Context, ExplorationUpdate) error
	SaveCoordinate(context.Context, string, CoordinateKind, exploration.SavedCoordinate) error
	SaveAccountFacts(context.Context, Account) error
}

type ExplorationUpdate struct {
	AccountID string
	Tile      exploration.Tile
	BiomeID   string
}

type CoordinateKind uint8

const (
	Destination CoordinateKind = iota + 1
	Marker
)

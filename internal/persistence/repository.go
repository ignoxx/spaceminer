// Package persistence owns durable account progression storage.
package persistence

import (
	"context"
	"errors"
	"github.com/ignoxx/spaceminer/internal/exploration"
	"maps"
	"time"
)

var ErrOperationConflict = errors.New("operation ID belongs to a different operation")
var ErrInsufficientCredits = errors.New("insufficient credits")

type Account struct {
	AccountID           string
	DisplayName         string
	Credits             uint64
	LifetimeScore       uint64
	PersonalMap         exploration.Map
	SelectedShipID      string
	Ships               map[string]Ship
	Discoveries         map[string]struct{}
	Statistics          Statistics
	Achievements        map[string]struct{}
	Titles              map[string]struct{}
	SelectedTitle       string
	LatestAchievementID string
}

type Ship struct {
	Usable                                                 bool
	Insured                                                bool
	Distance                                               float64
	DurationMillis, Expeditions, CargoUnits, CreditsEarned uint64
	LargestCargoHaul                                       uint64
	Discoveries                                            map[string]struct{}
}
type Statistics struct {
	Expeditions, DurationMillis, CargoUnits, CreditsEarned uint64
	LargestCargoHaul                                       uint64
	Deaths                                                 uint64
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
	a.Achievements = maps.Clone(a.Achievements)
	a.Titles = maps.Clone(a.Titles)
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

type Purchase struct {
	OperationID, AccountID, ShipID string
	Cost                           uint64
	InsuranceIncluded              bool
}
type PurchaseResult struct {
	OperationID, AccountID, ShipID string
	Cost, Credits                  uint64
}

type InsurancePurchase struct {
	OperationID, AccountID, ShipID string
	Cost                           uint64
	// WorldApplied marks the server-authoritative path. The world has already
	// deducted the cost and set the ship's insured bit in memory; persistence
	// reconciles that transition atomically without charging twice.
	WorldApplied bool
	CreditsAfter uint64
}

type InsurancePurchaseResult struct {
	OperationID, AccountID, ShipID string
	Cost, Credits                  uint64
}

// Repository keeps game logic independent from the concrete durable store.
type Repository interface {
	LoadAccount(context.Context, string) (Account, error)
	ListAccounts(context.Context) ([]Account, error)
	ApplySale(context.Context, Sale) (SaleResult, error)
	ApplyPurchase(context.Context, Purchase) (PurchaseResult, error)
	ApplyInsurance(context.Context, InsurancePurchase) (InsurancePurchaseResult, error)
	SaveExploration(context.Context, ExplorationUpdate) error
	SaveCoordinate(context.Context, string, CoordinateKind, exploration.SavedCoordinate) error
	DeleteCoordinate(context.Context, string, CoordinateKind, string) error
	SaveAccountFacts(context.Context, Account) error
	ListActiveMutes(context.Context, time.Time) ([]Mute, error)
	UpsertMute(context.Context, Mute) error
	DeleteMute(context.Context, string) error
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

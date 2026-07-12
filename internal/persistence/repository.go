// Package persistence owns durable account progression storage.
package persistence

import (
	"context"
	"errors"
	"github.com/ignoxx/spaceminer/internal/exploration"
)

var ErrOperationConflict = errors.New("operation ID belongs to a different sale")

type Account struct {
	AccountID     string
	Credits       uint64
	LifetimeScore uint64
	PersonalMap   exploration.Map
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

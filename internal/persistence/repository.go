// Package persistence owns durable account progression storage.
package persistence

import (
	"context"
	"errors"
)

var ErrOperationConflict = errors.New("operation ID belongs to a different sale")

type Account struct {
	AccountID     string
	Credits       uint64
	LifetimeScore uint64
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
}

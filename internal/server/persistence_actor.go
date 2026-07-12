package server

import (
	"context"
	"log/slog"
	"time"

	"github.com/anthdm/hollywood/actor"
	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/persistence"
)

const (
	persistenceRetryInterval = 20 * time.Millisecond
	persistenceRetryBatch    = 16
	persistencePendingLimit  = 1024
)

type loadAccount struct {
	accountID string
	replyTo   *actor.PID
	request   pendingUniverseEntry
}

type accountLoaded struct {
	request pendingUniverseEntry
	account persistence.Account
	err     error
}

type persistSale struct{ sale persistence.Sale }
type persistExploration struct{ update persistence.ExplorationUpdate }
type persistCoordinate struct {
	accountID string
	kind      persistence.CoordinateKind
	value     exploration.SavedCoordinate
}
type retryPersistence struct{}

type persistenceActor struct {
	repository         persistence.Repository
	logger             *slog.Logger
	pending            []persistence.Sale
	pendingExploration []persistence.ExplorationUpdate
	pendingCoordinates []persistCoordinate
	retry              actor.SendRepeater
}

func newPersistenceActor(repository persistence.Repository, logger *slog.Logger) actor.Producer {
	return func() actor.Receiver { return &persistenceActor{repository: repository, logger: logger} }
}

func (a *persistenceActor) Receive(ctx *actor.Context) {
	switch message := ctx.Message().(type) {
	case actor.Started:
		a.retry = ctx.SendRepeat(ctx.PID(), retryPersistence{}, persistenceRetryInterval)
	case actor.Stopped:
		a.retry.Stop()
	case loadAccount:
		account, err := a.repository.LoadAccount(context.Background(), message.accountID)
		ctx.Send(message.replyTo, accountLoaded{request: message.request, account: account, err: err})
	case persistSale:
		if _, err := a.repository.ApplySale(context.Background(), message.sale); err != nil {
			a.logger.Error("persist sale failed; retrying asynchronously", "operation_id", message.sale.OperationID, "account_id", message.sale.AccountID, "err", err)
			a.enqueuePending(message.sale)
		}
	case persistExploration:
		if err := a.repository.SaveExploration(context.Background(), message.update); err != nil {
			a.logger.Error("persist exploration failed", "account_id", message.update.AccountID, "err", err)
			a.enqueueExploration(message.update)
		}
	case persistCoordinate:
		if err := a.repository.SaveCoordinate(context.Background(), message.accountID, message.kind, message.value); err != nil {
			a.logger.Error("persist coordinate failed", "account_id", message.accountID, "err", err)
			a.enqueueCoordinate(message)
		}
	case retryPersistence:
		a.retryPending()
	}
}

func (a *persistenceActor) enqueueExploration(update persistence.ExplorationUpdate) {
	for i := range a.pendingExploration {
		pending := &a.pendingExploration[i]
		if pending.AccountID == update.AccountID && pending.Tile == update.Tile {
			if pending.BiomeID == "" {
				pending.BiomeID = update.BiomeID
			}
			return
		}
	}
	if len(a.pendingExploration) == persistencePendingLimit {
		dropped := a.pendingExploration[0]
		a.pendingExploration = a.pendingExploration[1:]
		a.logger.Error("exploration retry queue full; shedding oldest update", "account_id", dropped.AccountID, "tile_x", dropped.Tile.X, "tile_y", dropped.Tile.Y, "pending_limit", persistencePendingLimit)
	}
	a.pendingExploration = append(a.pendingExploration, update)
}

func (a *persistenceActor) enqueueCoordinate(update persistCoordinate) {
	for i := range a.pendingCoordinates {
		pending := &a.pendingCoordinates[i]
		if pending.accountID == update.accountID && pending.kind == update.kind && pending.value.ID == update.value.ID {
			*pending = update
			return
		}
	}
	if len(a.pendingCoordinates) == persistencePendingLimit {
		dropped := a.pendingCoordinates[0]
		a.pendingCoordinates = a.pendingCoordinates[1:]
		a.logger.Error("coordinate retry queue full; shedding oldest update", "account_id", dropped.accountID, "coordinate_id", dropped.value.ID, "pending_limit", persistencePendingLimit)
	}
	a.pendingCoordinates = append(a.pendingCoordinates, update)
}

func (a *persistenceActor) enqueuePending(sale persistence.Sale) {
	if len(a.pending) == persistencePendingLimit {
		dropped := a.pending[0]
		copy(a.pending, a.pending[1:])
		a.pending = a.pending[:len(a.pending)-1]
		a.logger.Error("persistence retry queue full; shedding oldest sale", "operation_id", dropped.OperationID, "account_id", dropped.AccountID, "pending_limit", persistencePendingLimit)
	}
	a.pending = append(a.pending, sale)
}

func (a *persistenceActor) retryPending() {
	attempts := min(persistenceRetryBatch, len(a.pending))
	for range attempts {
		sale := a.pending[0]
		a.pending = a.pending[1:]
		if _, err := a.repository.ApplySale(context.Background(), sale); err != nil {
			a.logger.Debug("persist sale retry failed", "operation_id", sale.OperationID, "account_id", sale.AccountID, "err", err)
			a.pending = append(a.pending, sale)
		}
	}
	explorationAttempts := min(persistenceRetryBatch, len(a.pendingExploration))
	for range explorationAttempts {
		update := a.pendingExploration[0]
		a.pendingExploration = a.pendingExploration[1:]
		if err := a.repository.SaveExploration(context.Background(), update); err != nil {
			a.enqueueExploration(update)
		}
	}
	coordinateAttempts := min(persistenceRetryBatch, len(a.pendingCoordinates))
	for range coordinateAttempts {
		update := a.pendingCoordinates[0]
		a.pendingCoordinates = a.pendingCoordinates[1:]
		if err := a.repository.SaveCoordinate(context.Background(), update.accountID, update.kind, update.value); err != nil {
			a.enqueueCoordinate(update)
		}
	}
}

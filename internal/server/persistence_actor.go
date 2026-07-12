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

type coordinateRetryKey struct {
	kind persistence.CoordinateKind
	id   string
}

type pendingMapPersistence struct {
	exploration map[exploration.Tile]persistence.ExplorationUpdate
	coordinates map[coordinateRetryKey]persistCoordinate
}

type persistenceActor struct {
	repository  persistence.Repository
	logger      *slog.Logger
	pending     []persistence.Sale
	pendingMaps map[string]*pendingMapPersistence
	retry       actor.SendRepeater
}

func newPersistenceActor(repository persistence.Repository, logger *slog.Logger) actor.Producer {
	return func() actor.Receiver {
		return &persistenceActor{repository: repository, logger: logger, pendingMaps: make(map[string]*pendingMapPersistence)}
	}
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
		a.enqueueExploration(message.update)
		if err := a.flushMap(message.update.AccountID); err != nil {
			a.logger.Error("persist exploration failed", "account_id", message.update.AccountID, "err", err)
		}
	case persistCoordinate:
		a.enqueueCoordinate(message)
		if err := a.flushMap(message.accountID); err != nil {
			a.logger.Error("persist coordinate failed", "account_id", message.accountID, "err", err)
		}
	case retryPersistence:
		a.retryPending()
	}
}

func (a *persistenceActor) enqueueExploration(update persistence.ExplorationUpdate) {
	pending := a.pendingMap(update.AccountID)
	if previous, exists := pending.exploration[update.Tile]; exists && update.BiomeID == "" {
		update.BiomeID = previous.BiomeID
	}
	pending.exploration[update.Tile] = update
}

func (a *persistenceActor) enqueueCoordinate(update persistCoordinate) {
	pending := a.pendingMap(update.accountID)
	pending.coordinates[coordinateRetryKey{kind: update.kind, id: update.value.ID}] = update
}

func (a *persistenceActor) pendingMap(accountID string) *pendingMapPersistence {
	if a.pendingMaps == nil {
		a.pendingMaps = make(map[string]*pendingMapPersistence)
	}
	pending := a.pendingMaps[accountID]
	if pending == nil {
		pending = &pendingMapPersistence{exploration: make(map[exploration.Tile]persistence.ExplorationUpdate), coordinates: make(map[coordinateRetryKey]persistCoordinate)}
		a.pendingMaps[accountID] = pending
	}
	return pending
}

func (a *persistenceActor) flushMap(accountID string) error {
	pending := a.pendingMaps[accountID]
	if pending == nil {
		return nil
	}
	for _, update := range pending.exploration {
		if err := a.repository.SaveExploration(context.Background(), update); err != nil {
			return err
		}
	}
	for _, update := range pending.coordinates {
		if err := a.repository.SaveCoordinate(context.Background(), update.accountID, update.kind, update.value); err != nil {
			return err
		}
	}
	delete(a.pendingMaps, accountID)
	return nil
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
	mapAttempts := persistenceRetryBatch
	for accountID := range a.pendingMaps {
		if mapAttempts == 0 {
			break
		}
		mapAttempts--
		if err := a.flushMap(accountID); err != nil {
			a.logger.Debug("persist personal map retry failed", "account_id", accountID, "err", err)
		}
	}
}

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
	accountID    string
	replyTo      *actor.PID
	request      pendingUniverseEntry
	worldMetrics *serverMetrics
}

type accountLoaded struct {
	request pendingUniverseEntry
	account persistence.Account
	err     error
}

type persistSale struct {
	sale    persistence.Sale
	account persistence.Account
}
type persistPurchase struct{ purchase persistence.Purchase }
type reservePurchase struct {
	purchase     persistence.Purchase
	replyTo      *actor.PID
	request      purchaseShip
	worldMetrics *serverMetrics
}
type purchaseReserved struct {
	purchase persistence.Purchase
	request  purchaseShip
	accepted bool
}
type cancelPurchaseReservation struct{}
type loadSocialProgression struct {
	replyTo      *actor.PID
	request      socialQuery
	worldMetrics *serverMetrics
}
type socialProgressionLoaded struct {
	request  socialQuery
	accounts []persistence.Account
	err      error
}
type persistAccountFacts struct{ account persistence.Account }
type persistExploration struct{ update persistence.ExplorationUpdate }
type persistCoordinate struct {
	accountID string
	kind      persistence.CoordinateKind
	value     exploration.SavedCoordinate
	remove    bool
}
type retryPersistence struct{}
type drainPersistence struct {
	ctx  context.Context
	done chan<- struct{}
}
type loadChatMutes struct{ replyTo *actor.PID }
type chatMutesLoaded struct {
	mutes []persistence.Mute
	err   error
}
type storeChatMute struct {
	mute    persistence.Mute
	replyTo *actor.PID
}
type chatMuteStored struct {
	mute persistence.Mute
	err  error
}
type removeChatMute struct {
	accountID string
	replyTo   *actor.PID
}
type chatMuteRemoved struct {
	accountID string
	err       error
}

type coordinateRetryKey struct {
	kind persistence.CoordinateKind
	id   string
}

type pendingMapPersistence struct {
	tiles       map[exploration.Tile]persistence.ExplorationUpdate
	biomes      map[string]persistence.ExplorationUpdate
	coordinates map[coordinateRetryKey]persistCoordinate
}

type persistenceActor struct {
	repository          persistence.Repository
	logger              *slog.Logger
	pending             []persistence.Sale
	pendingSaleAccounts map[string]persistence.Account
	pendingPurchases    map[string]persistence.Purchase
	reservedPurchases   int
	pendingMaps         map[string]*pendingMapPersistence
	pendingFacts        map[string]persistence.Account
	retry               actor.SendRepeater
	recovery            *actor.PID
	durableSequence     uint64
}

func newPersistenceActor(repository persistence.Repository, logger *slog.Logger, recovery ...*actor.PID) actor.Producer {
	var recoveryActor *actor.PID
	if len(recovery) > 0 {
		recoveryActor = recovery[0]
	}
	return func() actor.Receiver {
		return &persistenceActor{repository: repository, logger: logger, recovery: recoveryActor, pendingMaps: make(map[string]*pendingMapPersistence), pendingFacts: make(map[string]persistence.Account), pendingPurchases: make(map[string]persistence.Purchase), pendingSaleAccounts: make(map[string]persistence.Account)}
	}
}

func (a *persistenceActor) Receive(ctx *actor.Context) {
	switch message := ctx.Message().(type) {
	case actor.Started:
		a.retry = ctx.SendRepeat(ctx.PID(), retryPersistence{}, persistenceRetryInterval)
	case actor.Stopped:
		a.retry.Stop()
	case drainPersistence:
		for a.hasPending() && message.ctx.Err() == nil {
			a.retryPending(message.ctx, ctx)
			if a.hasPending() {
				select {
				case <-message.ctx.Done():
					break
				case <-time.After(persistenceRetryInterval):
				}
			}
		}
		close(message.done)
	case loadAccount:
		account, err := a.repository.LoadAccount(context.Background(), message.accountID)
		sendWorld(ctx, message.replyTo, message.worldMetrics, accountLoaded{request: message.request, account: account, err: err})
	case persistSale:
		if _, err := a.repository.ApplySale(context.Background(), message.sale); err != nil {
			a.logger.Error("persist sale failed; retrying asynchronously", "operation_id", message.sale.OperationID, "account_id", message.sale.AccountID, "err", err)
			a.enqueuePending(message.sale)
			if a.pendingSaleAccounts == nil {
				a.pendingSaleAccounts = make(map[string]persistence.Account)
			}
			a.pendingSaleAccounts[message.sale.OperationID] = message.account.Clone()
		} else {
			a.publishDurabilityPatch(ctx, message.account)
		}
	case persistPurchase:
		if a.reservedPurchases > 0 {
			a.reservedPurchases--
		}
		if _, err := a.repository.ApplyPurchase(context.Background(), message.purchase); err != nil {
			a.logger.Error("persist purchase failed; retrying asynchronously", "operation_id", message.purchase.OperationID, "account_id", message.purchase.AccountID, "err", err)
			a.enqueuePurchase(message.purchase)
		}
	case reservePurchase:
		accepted := a.reservePurchaseSlot()
		sendWorld(ctx, message.replyTo, message.worldMetrics, purchaseReserved{purchase: message.purchase, request: message.request, accepted: accepted})
	case cancelPurchaseReservation:
		if a.reservedPurchases > 0 {
			a.reservedPurchases--
		}
	case loadSocialProgression:
		accounts, err := a.repository.ListAccounts(context.Background())
		sendWorld(ctx, message.replyTo, message.worldMetrics, socialProgressionLoaded{request: message.request, accounts: accounts, err: err})
	case persistAccountFacts:
		a.pendingFacts[message.account.AccountID] = message.account
		if err := a.repository.SaveAccountFacts(context.Background(), message.account); err != nil {
			a.logger.Error("persist expedition facts failed", "account_id", message.account.AccountID, "err", err)
		} else {
			delete(a.pendingFacts, message.account.AccountID)
			a.publishDurabilityPatch(ctx, message.account)
		}
	case persistExploration:
		a.enqueueExploration(message.update)
		if _, err := a.flushMap(message.update.AccountID, persistenceRetryBatch); err != nil {
			a.logger.Error("persist exploration failed", "account_id", message.update.AccountID, "err", err)
		}
	case persistCoordinate:
		a.enqueueCoordinate(message)
		if _, err := a.flushMap(message.accountID, persistenceRetryBatch); err != nil {
			a.logger.Error("persist coordinate failed", "account_id", message.accountID, "err", err)
		}
	case retryPersistence:
		a.retryPending(ctx)
	case loadChatMutes:
		mutes, err := a.repository.ListActiveMutes(context.Background(), time.Now())
		ctx.Send(message.replyTo, chatMutesLoaded{mutes: mutes, err: err})
	case storeChatMute:
		err := a.repository.UpsertMute(context.Background(), message.mute)
		ctx.Send(message.replyTo, chatMuteStored{mute: message.mute, err: err})
	case removeChatMute:
		err := a.repository.DeleteMute(context.Background(), message.accountID)
		ctx.Send(message.replyTo, chatMuteRemoved{accountID: message.accountID, err: err})
	}
}

func (a *persistenceActor) publishDurabilityPatch(ctx *actor.Context, account persistence.Account) {
	if a.recovery == nil {
		return
	}
	a.durableSequence++
	ctx.Send(a.recovery, durabilityPatch{sequence: a.durableSequence, account: account.Clone()})
}

func (a *persistenceActor) hasPending() bool {
	return len(a.pending) > 0 || len(a.pendingPurchases) > 0 || len(a.pendingMaps) > 0 || len(a.pendingFacts) > 0
}

func (a *persistenceActor) reservePurchaseSlot() bool {
	if len(a.pendingPurchases)+a.reservedPurchases >= persistencePendingLimit {
		return false
	}
	a.reservedPurchases++
	return true
}

func (a *persistenceActor) enqueueExploration(update persistence.ExplorationUpdate) {
	pending := a.pendingMap(update.AccountID)
	pending.tiles[update.Tile] = persistence.ExplorationUpdate{AccountID: update.AccountID, Tile: update.Tile}
	if update.BiomeID != "" {
		pending.biomes[update.BiomeID] = update
	}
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
		pending = &pendingMapPersistence{tiles: make(map[exploration.Tile]persistence.ExplorationUpdate), biomes: make(map[string]persistence.ExplorationUpdate), coordinates: make(map[coordinateRetryKey]persistCoordinate)}
		a.pendingMaps[accountID] = pending
	}
	return pending
}

func (a *persistenceActor) flushMap(accountID string, limit int) (int, error) {
	return a.flushMapContext(context.Background(), accountID, limit)
}
func (a *persistenceActor) flushMapContext(ctx context.Context, accountID string, limit int) (int, error) {
	pending := a.pendingMaps[accountID]
	if pending == nil {
		return 0, nil
	}
	attempted := 0
	for tile, update := range pending.tiles {
		if attempted == limit {
			return attempted, nil
		}
		attempted++
		if err := a.repository.SaveExploration(ctx, update); err != nil {
			return attempted, err
		}
		delete(pending.tiles, tile)
	}
	for biomeID, update := range pending.biomes {
		if attempted == limit {
			return attempted, nil
		}
		attempted++
		if err := a.repository.SaveExploration(ctx, update); err != nil {
			return attempted, err
		}
		delete(pending.biomes, biomeID)
	}
	for key, update := range pending.coordinates {
		if attempted == limit {
			return attempted, nil
		}
		attempted++
		var err error
		if update.remove {
			err = a.repository.DeleteCoordinate(ctx, update.accountID, update.kind, update.value.ID)
		} else {
			err = a.repository.SaveCoordinate(ctx, update.accountID, update.kind, update.value)
		}
		if err != nil {
			return attempted, err
		}
		delete(pending.coordinates, key)
	}
	delete(a.pendingMaps, accountID)
	return attempted, nil
}

func (a *persistenceActor) enqueuePending(sale persistence.Sale) {
	if len(a.pending) == persistencePendingLimit {
		dropped := a.pending[0]
		copy(a.pending, a.pending[1:])
		a.pending = a.pending[:len(a.pending)-1]
		delete(a.pendingSaleAccounts, dropped.OperationID)
		a.logger.Error("persistence retry queue full; shedding oldest sale", "operation_id", dropped.OperationID, "account_id", dropped.AccountID, "pending_limit", persistencePendingLimit)
	}
	a.pending = append(a.pending, sale)
}

func (a *persistenceActor) enqueuePurchase(p persistence.Purchase) {
	a.pendingPurchases[p.OperationID] = p
}

func (a *persistenceActor) retryPending(args ...any) {
	opCtx := context.Background()
	var ctx *actor.Context
	for _, arg := range args {
		if v, ok := arg.(context.Context); ok {
			opCtx = v
		}
		if v, ok := arg.(*actor.Context); ok {
			ctx = v
		}
	}
	attempts := min(persistenceRetryBatch, len(a.pending))
	for range attempts {
		sale := a.pending[0]
		a.pending = a.pending[1:]
		if _, err := a.repository.ApplySale(opCtx, sale); err != nil {
			a.logger.Debug("persist sale retry failed", "operation_id", sale.OperationID, "account_id", sale.AccountID, "err", err)
			a.pending = append(a.pending, sale)
		} else if ctx != nil {
			if account, ok := a.pendingSaleAccounts[sale.OperationID]; ok {
				a.publishDurabilityPatch(ctx, account)
				delete(a.pendingSaleAccounts, sale.OperationID)
			}
		}
	}
	purchaseAttempts := 0
	for id, p := range a.pendingPurchases {
		if purchaseAttempts == persistenceRetryBatch {
			break
		}
		purchaseAttempts++
		if _, err := a.repository.ApplyPurchase(opCtx, p); err != nil {
			continue
		}
		delete(a.pendingPurchases, id)
	}
	mapAttempts := persistenceRetryBatch
	for accountID := range a.pendingMaps {
		if mapAttempts == 0 {
			break
		}
		attempted, err := a.flushMapContext(opCtx, accountID, mapAttempts)
		mapAttempts -= attempted
		if err != nil {
			a.logger.Debug("persist personal map retry failed", "account_id", accountID, "err", err)
		}
	}
	for accountID, account := range a.pendingFacts {
		if err := a.repository.SaveAccountFacts(opCtx, account); err != nil {
			continue
		}
		delete(a.pendingFacts, accountID)
		if ctx != nil {
			a.publishDurabilityPatch(ctx, account)
		}
	}
}

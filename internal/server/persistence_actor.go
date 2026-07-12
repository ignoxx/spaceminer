package server

import (
	"context"
	"log/slog"
	"time"

	"github.com/anthdm/hollywood/actor"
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
type retryPersistence struct{}

type persistenceActor struct {
	repository persistence.Repository
	logger     *slog.Logger
	pending    []persistence.Sale
	retry      actor.SendRepeater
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
	case retryPersistence:
		a.retryPending()
	}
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
}

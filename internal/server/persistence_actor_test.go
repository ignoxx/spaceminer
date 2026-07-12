package server

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"testing"

	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/persistence"
)

func TestPersistenceRetryDoesNotBlockLaterSales(t *testing.T) {
	repository := &selectiveFailureRepository{attempts: make(map[string]int)}
	actor := persistenceActor{
		repository: repository,
		logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		pending: []persistence.Sale{
			{OperationID: "always-fails", AccountID: "first"},
			{OperationID: "succeeds", AccountID: "second"},
		},
	}
	actor.retryPending()
	if repository.attempts["always-fails"] != 1 || repository.attempts["succeeds"] != 1 {
		t.Fatalf("retry attempts = %+v", repository.attempts)
	}
	if len(actor.pending) != 1 || actor.pending[0].OperationID != "always-fails" {
		t.Fatalf("pending after fair retry = %+v", actor.pending)
	}
}

func TestPersistencePendingQueueIsBounded(t *testing.T) {
	actor := persistenceActor{logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for i := 0; i <= persistencePendingLimit; i++ {
		actor.enqueuePending(persistence.Sale{OperationID: fmt.Sprintf("operation-%d", i)})
	}
	if len(actor.pending) != persistencePendingLimit {
		t.Fatalf("pending sales = %d, want %d", len(actor.pending), persistencePendingLimit)
	}
	if actor.pending[0].OperationID != "operation-1" {
		t.Fatalf("oldest retained operation = %q, want operation-1", actor.pending[0].OperationID)
	}
}

type selectiveFailureRepository struct{ attempts map[string]int }

func (r *selectiveFailureRepository) LoadAccount(_ context.Context, accountID string) (persistence.Account, error) {
	return persistence.Account{AccountID: accountID}, nil
}

func (r *selectiveFailureRepository) ApplySale(_ context.Context, sale persistence.Sale) (persistence.SaleResult, error) {
	r.attempts[sale.OperationID]++
	if sale.OperationID == "always-fails" {
		return persistence.SaleResult{}, fmt.Errorf("persistent failure")
	}
	return persistence.SaleResult{OperationID: sale.OperationID}, nil
}

func (r *selectiveFailureRepository) SaveExploration(context.Context, persistence.ExplorationUpdate) error {
	return nil
}
func (r *selectiveFailureRepository) SaveCoordinate(context.Context, string, persistence.CoordinateKind, exploration.SavedCoordinate) error {
	return nil
}

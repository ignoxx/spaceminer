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

func TestMapPersistenceRetriesCoalesceAndRemainBounded(t *testing.T) {
	actor := persistenceActor{logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	actor.enqueueExploration(persistence.ExplorationUpdate{AccountID: "account", Tile: exploration.Tile{X: 1}})
	actor.enqueueExploration(persistence.ExplorationUpdate{AccountID: "account", Tile: exploration.Tile{X: 1}, BiomeID: "biome"})
	actor.enqueueCoordinate(persistCoordinate{accountID: "account", kind: persistence.Marker, value: exploration.SavedCoordinate{ID: "marker", Label: "old"}})
	actor.enqueueCoordinate(persistCoordinate{accountID: "account", kind: persistence.Marker, value: exploration.SavedCoordinate{ID: "marker", Label: "new"}})
	if len(actor.pendingExploration) != 1 || actor.pendingExploration[0].BiomeID != "biome" {
		t.Fatalf("exploration retries were not coalesced: %+v", actor.pendingExploration)
	}
	if len(actor.pendingCoordinates) != 1 || actor.pendingCoordinates[0].value.Label != "new" {
		t.Fatalf("coordinate retries were not coalesced: %+v", actor.pendingCoordinates)
	}
	for i := 0; i <= persistencePendingLimit; i++ {
		actor.enqueueExploration(persistence.ExplorationUpdate{AccountID: "account", Tile: exploration.Tile{X: int64(i + 2)}})
		actor.enqueueCoordinate(persistCoordinate{accountID: "account", kind: persistence.Destination, value: exploration.SavedCoordinate{ID: fmt.Sprintf("destination-%d", i)}})
	}
	if len(actor.pendingExploration) != persistencePendingLimit || len(actor.pendingCoordinates) != persistencePendingLimit {
		t.Fatalf("map retry sizes = %d/%d, want %d", len(actor.pendingExploration), len(actor.pendingCoordinates), persistencePendingLimit)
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

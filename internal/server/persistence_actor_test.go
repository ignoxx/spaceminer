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

func TestMapPersistenceOutageSaturationRecoversEveryAcceptedFact(t *testing.T) {
	repository := &recoveringMapRepository{MemoryRepository: persistence.NewMemoryRepository(), failing: true}
	actor := persistenceActor{repository: repository, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), pendingMaps: make(map[string]*pendingMapPersistence)}
	const accepted = persistencePendingLimit + 1
	for i := 0; i < accepted; i++ {
		actor.enqueueExploration(persistence.ExplorationUpdate{AccountID: "account", Tile: exploration.Tile{X: int64(i)}, BiomeID: "biome"})
		actor.enqueueCoordinate(persistCoordinate{accountID: "account", kind: persistence.Destination, value: exploration.SavedCoordinate{ID: fmt.Sprintf("destination-%d", i), Label: "saved"}})
	}
	if err := actor.flushMap("account"); err == nil {
		t.Fatal("outage unexpectedly persisted map")
	}
	pending := actor.pendingMaps["account"]
	if len(pending.exploration) != accepted || len(pending.coordinates) != accepted {
		t.Fatalf("accepted facts were shed at saturation: %d/%d", len(pending.exploration), len(pending.coordinates))
	}
	repository.failing = false
	actor.retryPending()
	account, err := repository.LoadAccount(context.Background(), "account")
	if err != nil {
		t.Fatal(err)
	}
	if len(account.PersonalMap.Tiles) != accepted || len(account.PersonalMap.Destinations) != accepted || len(actor.pendingMaps) != 0 {
		t.Fatalf("recovered/restarted map lost accepted facts: tiles=%d destinations=%d pending=%d", len(account.PersonalMap.Tiles), len(account.PersonalMap.Destinations), len(actor.pendingMaps))
	}
}

func TestMapPersistenceNewestCoordinateWinsAcrossRecovery(t *testing.T) {
	repository := &recoveringMapRepository{MemoryRepository: persistence.NewMemoryRepository(), failing: true}
	actor := persistenceActor{repository: repository, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), pendingMaps: make(map[string]*pendingMapPersistence)}
	old := persistCoordinate{accountID: "account", kind: persistence.Marker, value: exploration.SavedCoordinate{ID: "marker", Label: "old"}}
	latest := persistCoordinate{accountID: "account", kind: persistence.Marker, value: exploration.SavedCoordinate{ID: "marker", Label: "latest"}}
	actor.enqueueCoordinate(old)
	if err := actor.flushMap("account"); err == nil {
		t.Fatal("old coordinate unexpectedly persisted during outage")
	}
	repository.failing = false
	actor.enqueueCoordinate(latest)
	if err := actor.flushMap("account"); err != nil {
		t.Fatal(err)
	}
	actor.retryPending()
	account, err := repository.LoadAccount(context.Background(), "account")
	if err != nil {
		t.Fatal(err)
	}
	if got := account.PersonalMap.Markers["marker"].Label; got != "latest" {
		t.Fatalf("coordinate after recovery/restart = %q, want latest", got)
	}
}

type recoveringMapRepository struct {
	*persistence.MemoryRepository
	failing bool
}

func (r *recoveringMapRepository) SaveExploration(ctx context.Context, update persistence.ExplorationUpdate) error {
	if r.failing {
		return fmt.Errorf("persistence outage")
	}
	return r.MemoryRepository.SaveExploration(ctx, update)
}

func (r *recoveringMapRepository) SaveCoordinate(ctx context.Context, accountID string, kind persistence.CoordinateKind, value exploration.SavedCoordinate) error {
	if r.failing {
		return fmt.Errorf("persistence outage")
	}
	return r.MemoryRepository.SaveCoordinate(ctx, accountID, kind, value)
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

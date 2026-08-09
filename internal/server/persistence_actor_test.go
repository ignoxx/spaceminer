package server

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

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

func TestPersistencePendingSalesAreNeverShed(t *testing.T) {
	actor := persistenceActor{logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for i := 0; i <= persistencePendingLimit; i++ {
		actor.enqueuePending(persistence.Sale{OperationID: fmt.Sprintf("operation-%d", i)})
	}
	if len(actor.pending) != persistencePendingLimit+1 {
		t.Fatalf("pending sales = %d, want %d", len(actor.pending), persistencePendingLimit+1)
	}
	if actor.pending[0].OperationID != "operation-0" {
		t.Fatalf("oldest retained operation = %q, want operation-0", actor.pending[0].OperationID)
	}
}

func TestPurchasePersistenceAdmissionNeverShedsAcceptedOperation(t *testing.T) {
	repo := &selectiveFailureRepository{attempts: map[string]int{}, failPurchases: true}
	a := persistenceActor{repository: repo, pendingPurchases: map[string]persistence.Purchase{}, pendingMaps: map[string]*pendingMapPersistence{}, pendingFacts: map[string]persistence.Account{}}
	for i := 0; i < persistencePendingLimit; i++ {
		id := fmt.Sprintf("buy-%d", i)
		a.pendingPurchases[id] = persistence.Purchase{OperationID: id}
	}
	a.retryPending()
	if len(a.pendingPurchases) != persistencePendingLimit {
		t.Fatal("outage lost accepted purchase")
	}
	if a.reservePurchaseSlot() {
		t.Fatal("saturated persistence admitted another purchase")
	}
	if len(a.pendingPurchases) != persistencePendingLimit {
		t.Fatalf("accepted purchases were shed: %d", len(a.pendingPurchases))
	}
	delete(a.pendingPurchases, "buy-0")
	if !a.reservePurchaseSlot() {
		t.Fatal("released capacity did not admit retry")
	}
	a.reservedPurchases = 0
	repo.failPurchases = false
	for len(a.pendingPurchases) > 0 {
		a.retryPending()
	}
	if len(a.pendingPurchases) != 0 {
		t.Fatal("recovery did not persist every accepted purchase")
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
	if _, err := actor.flushMap("account", persistenceRetryBatch); err == nil {
		t.Fatal("outage unexpectedly persisted map")
	}
	pending := actor.pendingMaps["account"]
	if len(pending.tiles) != accepted || len(pending.coordinates) != accepted {
		t.Fatalf("accepted facts were shed at saturation: %d/%d", len(pending.tiles), len(pending.coordinates))
	}
	repository.failing = false
	for len(actor.pendingMaps) != 0 {
		actor.retryPending()
	}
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
	if _, err := actor.flushMap("account", persistenceRetryBatch); err == nil {
		t.Fatal("old coordinate unexpectedly persisted during outage")
	}
	repository.failing = false
	actor.enqueueCoordinate(latest)
	if _, err := actor.flushMap("account", persistenceRetryBatch); err != nil {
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

func TestMapPersistenceCoordinateSaveAndDeleteCoalesceInMailboxOrder(t *testing.T) {
	for _, test := range []struct {
		name       string
		mutations  []persistCoordinate
		wantExists bool
		wantLabel  string
	}{
		{
			name: "save then delete stays deleted",
			mutations: []persistCoordinate{
				{accountID: "account", kind: persistence.Marker, value: exploration.SavedCoordinate{ID: "marker", Label: "old"}},
				{accountID: "account", kind: persistence.Marker, value: exploration.SavedCoordinate{ID: "marker"}, remove: true},
			},
		},
		{
			name: "delete then save keeps newest rename",
			mutations: []persistCoordinate{
				{accountID: "account", kind: persistence.Marker, value: exploration.SavedCoordinate{ID: "marker"}, remove: true},
				{accountID: "account", kind: persistence.Marker, value: exploration.SavedCoordinate{ID: "marker", Label: "latest"}},
			},
			wantExists: true,
			wantLabel:  "latest",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := &recoveringMapRepository{MemoryRepository: persistence.NewMemoryRepository()}
			if err := repository.SaveCoordinate(context.Background(), "account", persistence.Marker, exploration.SavedCoordinate{ID: "marker", Label: "persisted"}); err != nil {
				t.Fatal(err)
			}
			actor := persistenceActor{repository: repository, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), pendingMaps: make(map[string]*pendingMapPersistence)}
			for _, mutation := range test.mutations {
				actor.enqueueCoordinate(mutation)
			}
			if _, err := actor.flushMap("account", persistenceRetryBatch); err != nil {
				t.Fatal(err)
			}
			account, err := repository.LoadAccount(context.Background(), "account")
			if err != nil {
				t.Fatal(err)
			}
			got, exists := account.PersonalMap.Markers["marker"]
			if exists != test.wantExists || got.Label != test.wantLabel {
				t.Fatalf("coordinate exists=%v value=%+v, want exists=%v label=%q", exists, got, test.wantExists, test.wantLabel)
			}
		})
	}
}

func TestMapPersistenceRetainsDistinctBiomesWithinOneTile(t *testing.T) {
	repository := &recoveringMapRepository{MemoryRepository: persistence.NewMemoryRepository(), failing: true}
	actor := persistenceActor{repository: repository, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), pendingMaps: make(map[string]*pendingMapPersistence)}
	tile := exploration.Tile{X: 7, Y: -3}
	actor.enqueueExploration(persistence.ExplorationUpdate{AccountID: "account", Tile: tile, BiomeID: "biome-a"})
	actor.enqueueExploration(persistence.ExplorationUpdate{AccountID: "account", Tile: tile, BiomeID: "biome-b"})
	if _, err := actor.flushMap("account", persistenceRetryBatch); err == nil {
		t.Fatal("boundary discoveries unexpectedly persisted during outage")
	}
	pending := actor.pendingMaps["account"]
	if len(pending.tiles) != 1 || len(pending.biomes) != 2 {
		t.Fatalf("boundary facts coalesced incorrectly: tiles=%d biomes=%d", len(pending.tiles), len(pending.biomes))
	}
	repository.failing = false
	for len(actor.pendingMaps) != 0 {
		actor.retryPending()
	}
	restored, err := repository.LoadAccount(context.Background(), "account")
	if err != nil {
		t.Fatal(err)
	}
	if len(restored.PersonalMap.Tiles) != 1 || len(restored.PersonalMap.Biomes) != 2 {
		t.Fatalf("boundary discoveries after recovery/restart = %+v", restored.PersonalMap)
	}
}

func TestMapPersistenceFlushIsChunkedFairAndProgressive(t *testing.T) {
	repository := &recoveringMapRepository{MemoryRepository: persistence.NewMemoryRepository(), failAt: 8}
	actor := persistenceActor{repository: repository, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), pendingMaps: make(map[string]*pendingMapPersistence)}
	for i := 0; i < persistencePendingLimit; i++ {
		actor.enqueueExploration(persistence.ExplorationUpdate{AccountID: "large", Tile: exploration.Tile{X: int64(i)}})
	}
	actor.enqueueExploration(persistence.ExplorationUpdate{AccountID: "other", Tile: exploration.Tile{X: 1}})
	actor.retryPending()
	if repository.calls > persistenceRetryBatch {
		t.Fatalf("one actor turn attempted %d map writes, limit %d", repository.calls, persistenceRetryBatch)
	}
	large := actor.pendingMaps["large"]
	if large != nil && len(large.tiles) >= persistencePendingLimit {
		t.Fatal("successful writes before late failure were not removed")
	}
	for len(actor.pendingMaps) != 0 {
		actor.retryPending()
	}
	other, err := repository.LoadAccount(context.Background(), "other")
	if err != nil || len(other.PersonalMap.Tiles) != 1 {
		t.Fatalf("other account made no progress: map=%+v err=%v", other.PersonalMap, err)
	}
}

type recoveringMapRepository struct {
	*persistence.MemoryRepository
	failing bool
	calls   int
	failAt  int
	failed  bool
}

func (r *recoveringMapRepository) shouldFail() bool {
	r.calls++
	if r.failing || (!r.failed && r.failAt > 0 && r.calls == r.failAt) {
		r.failed = true
		return true
	}
	return false
}

func (r *recoveringMapRepository) SaveExploration(ctx context.Context, update persistence.ExplorationUpdate) error {
	if r.shouldFail() {
		return fmt.Errorf("persistence outage")
	}
	return r.MemoryRepository.SaveExploration(ctx, update)
}

func (r *recoveringMapRepository) SaveCoordinate(ctx context.Context, accountID string, kind persistence.CoordinateKind, value exploration.SavedCoordinate) error {
	if r.shouldFail() {
		return fmt.Errorf("persistence outage")
	}
	return r.MemoryRepository.SaveCoordinate(ctx, accountID, kind, value)
}

func (r *recoveringMapRepository) DeleteCoordinate(ctx context.Context, accountID string, kind persistence.CoordinateKind, id string) error {
	if r.shouldFail() {
		return fmt.Errorf("persistence outage")
	}
	return r.MemoryRepository.DeleteCoordinate(ctx, accountID, kind, id)
}

type selectiveFailureRepository struct {
	attempts      map[string]int
	failPurchases bool
}

func (r *selectiveFailureRepository) LoadAccount(_ context.Context, accountID string) (persistence.Account, error) {
	return persistence.Account{AccountID: accountID}, nil
}
func (r *selectiveFailureRepository) ListAccounts(context.Context) ([]persistence.Account, error) {
	return nil, nil
}

func (r *selectiveFailureRepository) ApplySale(_ context.Context, sale persistence.Sale) (persistence.SaleResult, error) {
	r.attempts[sale.OperationID]++
	if sale.OperationID == "always-fails" {
		return persistence.SaleResult{}, fmt.Errorf("persistent failure")
	}
	return persistence.SaleResult{OperationID: sale.OperationID}, nil
}
func (r *selectiveFailureRepository) ApplyPurchase(context.Context, persistence.Purchase) (persistence.PurchaseResult, error) {
	if r.failPurchases {
		return persistence.PurchaseResult{}, fmt.Errorf("purchase outage")
	}
	return persistence.PurchaseResult{}, nil
}
func (r *selectiveFailureRepository) ApplyInsurance(context.Context, persistence.InsurancePurchase) (persistence.InsurancePurchaseResult, error) {
	return persistence.InsurancePurchaseResult{}, nil
}

func (r *selectiveFailureRepository) SaveExploration(context.Context, persistence.ExplorationUpdate) error {
	return nil
}
func (r *selectiveFailureRepository) SaveCoordinate(context.Context, string, persistence.CoordinateKind, exploration.SavedCoordinate) error {
	return nil
}
func (r *selectiveFailureRepository) DeleteCoordinate(context.Context, string, persistence.CoordinateKind, string) error {
	return nil
}
func (r *selectiveFailureRepository) SaveAccountFacts(context.Context, persistence.Account) error {
	return nil
}
func (r *selectiveFailureRepository) ListActiveMutes(context.Context, time.Time) ([]persistence.Mute, error) {
	return nil, nil
}
func (r *selectiveFailureRepository) UpsertMute(context.Context, persistence.Mute) error { return nil }
func (r *selectiveFailureRepository) DeleteMute(context.Context, string) error           { return nil }

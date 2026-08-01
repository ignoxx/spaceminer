package persistence

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestSQLiteSaleOperationIsIdempotent(t *testing.T) {
	repository := openTestSQLite(t, filepath.Join(t.TempDir(), "progression.db"))
	sale := Sale{OperationID: "sale-1", AccountID: "account-1", CreditsEarned: 25}
	first, err := repository.ApplySale(context.Background(), sale)
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := repository.ApplySale(context.Background(), sale)
	if err != nil {
		t.Fatal(err)
	}
	if duplicate != first || duplicate.Credits != 25 || duplicate.LifetimeScore != 25 {
		t.Fatalf("duplicate result = %+v, first = %+v", duplicate, first)
	}
	conflict := sale
	conflict.CreditsEarned++
	if _, err := repository.ApplySale(context.Background(), conflict); !errors.Is(err, ErrOperationConflict) {
		t.Fatalf("conflicting duplicate error = %v, want %v", err, ErrOperationConflict)
	}
}

func TestSQLitePurchaseIsAtomicAndIdempotent(t *testing.T) {
	r := openTestSQLite(t, filepath.Join(t.TempDir(), "purchase.db"))
	ctx := context.Background()
	if _, err := r.ApplySale(ctx, Sale{OperationID: "fund", AccountID: "captain", CreditsEarned: 100}); err != nil {
		t.Fatal(err)
	}
	p := Purchase{OperationID: "buy-1", AccountID: "captain", ShipID: "scout", Cost: 60, InsuranceIncluded: true}
	first, err := r.ApplyPurchase(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	again, err := r.ApplyPurchase(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	if first != again || again.Credits != 40 {
		t.Fatalf("results: first=%+v again=%+v", first, again)
	}
	a, err := r.LoadAccount(ctx, "captain")
	if err != nil {
		t.Fatal(err)
	}
	if !a.Ships["scout"].Usable || !a.Ships["scout"].Insured || a.Credits != 40 {
		t.Fatalf("account=%+v", a)
	}
	if _, err = r.ApplyPurchase(ctx, Purchase{OperationID: "buy-2", AccountID: "captain", ShipID: "whale", Cost: 50}); !errors.Is(err, ErrInsufficientCredits) {
		t.Fatalf("insufficient error=%v", err)
	}
}

func TestSQLiteProgressionSurvivesProcessRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "progression.db")
	first := openTestSQLite(t, path)
	if _, err := first.ApplySale(context.Background(), Sale{OperationID: "sale-restart", AccountID: "account-restart", CreditsEarned: 41}); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := OpenSQLite(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = second.Close() })
	account, err := second.LoadAccount(context.Background(), "account-restart")
	if err != nil {
		t.Fatal(err)
	}
	if account.Credits != 41 || account.LifetimeScore != 41 {
		t.Fatalf("restarted account = %+v", account)
	}
	var mode string
	if err := second.db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Fatalf("journal mode = %q, want wal", mode)
	}
	var migrations int
	if err := second.db.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&migrations); err != nil {
		t.Fatal(err)
	}
	if migrations != 9 {
		t.Fatalf("applied migrations = %d, want 9", migrations)
	}
}

func TestSQLiteExpeditionFactsAndShipSelectionSurviveRestart(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "facts.db")
	first, err := OpenSQLite(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	account := newAccount("captain")
	account.SelectedShipID = "starter"
	account.LatestAchievementID = "long-hauler"
	account.Statistics = Statistics{Expeditions: 2, DurationMillis: 3000, Distance: 450, FurthestPoint: 200, CargoUnits: 7, CreditsEarned: 90, LargestCargoHaul: 5}
	account.Discoveries["ferrite"] = struct{}{}
	account.Ships["starter"] = Ship{Usable: true, Insured: true, Distance: 450, DurationMillis: 3000, Expeditions: 2, CargoUnits: 7, CreditsEarned: 90, LargestCargoHaul: 5, Discoveries: map[string]struct{}{"ferrite": {}}}
	if err := first.SaveAccountFacts(ctx, account); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := OpenSQLite(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	got, err := second.LoadAccount(ctx, "captain")
	if err != nil {
		t.Fatal(err)
	}
	wantShip, gotShip := account.Ships["starter"], got.Ships["starter"]
	if got.SelectedShipID != "starter" || got.LatestAchievementID != account.LatestAchievementID || got.Statistics != account.Statistics || gotShip.Usable != wantShip.Usable || gotShip.Insured != wantShip.Insured || gotShip.Distance != wantShip.Distance || gotShip.DurationMillis != wantShip.DurationMillis || gotShip.Expeditions != wantShip.Expeditions || gotShip.CargoUnits != wantShip.CargoUnits || gotShip.CreditsEarned != wantShip.CreditsEarned || gotShip.LargestCargoHaul != wantShip.LargestCargoHaul {
		t.Fatalf("reloaded facts = %+v", got)
	}
	if _, ok := gotShip.Discoveries["ferrite"]; !ok {
		t.Fatal("ship discovery was not durable")
	}
	if _, ok := got.Discoveries["ferrite"]; !ok {
		t.Fatal("discovery was not durable")
	}
}

func TestSQLiteMigrationFailurePreventsRepositoryStartup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "corrupt.db")
	if err := os.WriteFile(path, []byte("not a sqlite database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if repository, err := OpenSQLite(context.Background(), path); err == nil {
		_ = repository.Close()
		t.Fatal("corrupt database unexpectedly opened")
	}
}

func TestSQLiteUnknownFutureMigrationPreventsRepositoryStartup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "future.db")
	repository, err := OpenSQLite(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repository.db.Exec("INSERT INTO schema_migrations(version, name) VALUES(99, '099_future.sql')"); err != nil {
		t.Fatal(err)
	}
	if err := repository.Close(); err != nil {
		t.Fatal(err)
	}
	if reopened, err := OpenSQLite(context.Background(), path); err == nil {
		_ = reopened.Close()
		t.Fatal("database with unknown future migration unexpectedly opened")
	}
}

func TestMigrationPlanSortsNumericVersions(t *testing.T) {
	entries, err := fstest.MapFS{
		"10_tenth.sql": &fstest.MapFile{},
		"2_second.sql": &fstest.MapFile{},
		"1_first.sql":  &fstest.MapFile{},
	}.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	planned, err := planMigrations(entries)
	if err != nil {
		t.Fatal(err)
	}
	want := []int{1, 2, 10}
	for i, migration := range planned {
		if migration.version != want[i] {
			t.Fatalf("migration %d version = %d, want %d", i, migration.version, want[i])
		}
	}
}

func openTestSQLite(t *testing.T, path string) *SQLiteRepository {
	t.Helper()
	repository, err := OpenSQLite(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repository.Close() })
	return repository
}

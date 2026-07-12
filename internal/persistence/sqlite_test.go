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
	if migrations != 1 {
		t.Fatalf("applied migrations = %d, want 1", migrations)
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

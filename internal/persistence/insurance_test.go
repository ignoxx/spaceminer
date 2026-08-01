package persistence

import (
	"context"
	"path/filepath"
	"testing"
)

func TestMemoryInsuranceIsAtomicAndIdempotent(t *testing.T) {
	runInsuranceRepositoryTest(t, NewMemoryRepository())
}

func TestSQLiteInsuranceIsAtomicAndIdempotent(t *testing.T) {
	r := openTestSQLite(t, filepath.Join(t.TempDir(), "insurance.db"))
	runInsuranceRepositoryTest(t, r)
}

func TestWorldAppliedInsuranceOnlyRecordsTheAlreadyAppliedTransition(t *testing.T) {
	for name, repository := range map[string]Repository{
		"memory": NewMemoryRepository(),
		"sqlite": openTestSQLite(t, filepath.Join(t.TempDir(), "world-applied.db")),
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			account := newAccount("world-applied")
			if _, err := repository.ApplySale(ctx, Sale{OperationID: name + "-fund", AccountID: account.AccountID, CreditsEarned: 60}); err != nil {
				t.Fatal(err)
			}
			account, err := repository.LoadAccount(ctx, account.AccountID)
			if err != nil {
				t.Fatal(err)
			}
			account.Ships["scout"] = Ship{Usable: true, Insured: true, Discoveries: map[string]struct{}{}}
			if err := repository.SaveAccountFacts(ctx, account); err != nil {
				t.Fatal(err)
			}
			purchase := InsurancePurchase{OperationID: name + "-record", AccountID: account.AccountID, ShipID: "scout", Cost: 40, WorldApplied: true, CreditsAfter: 60}
			first, err := repository.ApplyInsurance(ctx, purchase)
			if err != nil {
				t.Fatal(err)
			}
			again, err := repository.ApplyInsurance(ctx, purchase)
			if err != nil {
				t.Fatal(err)
			}
			if first != again || first.Credits != 60 {
				t.Fatalf("world-applied results: first=%+v again=%+v", first, again)
			}
			loaded, err := repository.LoadAccount(ctx, account.AccountID)
			if err != nil {
				t.Fatal(err)
			}
			if loaded.Credits != 60 || !loaded.Ships["scout"].Insured {
				t.Fatalf("world-applied account changed during record: %+v", loaded)
			}
		})
	}
}

func runInsuranceRepositoryTest(t *testing.T, repository Repository) {
	t.Helper()
	ctx := context.Background()
	account := newAccount("captain")
	if _, err := repository.ApplySale(ctx, Sale{OperationID: "insurance-fund", AccountID: account.AccountID, CreditsEarned: 100}); err != nil {
		t.Fatal(err)
	}
	account, err := repository.LoadAccount(ctx, account.AccountID)
	if err != nil {
		t.Fatal(err)
	}
	account.Ships["scout"] = Ship{Usable: true, Discoveries: map[string]struct{}{}}
	if err := repository.SaveAccountFacts(ctx, account); err != nil {
		t.Fatal(err)
	}

	purchase := InsurancePurchase{OperationID: "insurance-1", AccountID: account.AccountID, ShipID: "scout", Cost: 40}
	first, err := repository.ApplyInsurance(ctx, purchase)
	if err != nil {
		t.Fatal(err)
	}
	again, err := repository.ApplyInsurance(ctx, purchase)
	if err != nil {
		t.Fatal(err)
	}
	if first != again || first.Credits != 60 {
		t.Fatalf("results: first=%+v again=%+v", first, again)
	}

	conflict := purchase
	conflict.Cost++
	if _, err := repository.ApplyInsurance(ctx, conflict); err != ErrOperationConflict {
		t.Fatalf("conflicting duplicate error = %v, want %v", err, ErrOperationConflict)
	}

	loaded, err := repository.LoadAccount(ctx, account.AccountID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Credits != 60 || !loaded.Ships["scout"].Insured {
		t.Fatalf("account after insurance = %+v", loaded)
	}
}

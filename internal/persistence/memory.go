package persistence

import (
	"context"
	"errors"
	"sort"
	"time"
)

import "github.com/ignoxx/spaceminer/internal/exploration"

// MemoryRepository is the non-durable repository used by isolated application tests.
type MemoryRepository struct {
	accounts   map[string]Account
	operations map[string]SaleResult
	purchases  map[string]PurchaseResult
	insurance  map[string]InsurancePurchaseResult
	mutes      map[string]Mute
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{accounts: make(map[string]Account), operations: make(map[string]SaleResult), purchases: make(map[string]PurchaseResult), insurance: make(map[string]InsurancePurchaseResult), mutes: make(map[string]Mute)}
}

func (r *MemoryRepository) ListActiveMutes(_ context.Context, now time.Time) ([]Mute, error) {
	result := make([]Mute, 0, len(r.mutes))
	for id, mute := range r.mutes {
		if !mute.ExpiresAt.After(now) {
			delete(r.mutes, id)
			continue
		}
		result = append(result, mute)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].AccountID < result[j].AccountID })
	return result, nil
}
func (r *MemoryRepository) UpsertMute(_ context.Context, mute Mute) error {
	r.mutes[mute.AccountID] = mute
	return nil
}
func (r *MemoryRepository) DeleteMute(_ context.Context, accountID string) error {
	delete(r.mutes, accountID)
	return nil
}

func (r *MemoryRepository) LoadAccount(_ context.Context, accountID string) (Account, error) {
	account, exists := r.accounts[accountID]
	if !exists {
		account = newAccount(accountID)
	}
	if account.PersonalMap.Tiles == nil {
		account.PersonalMap = exploration.NewMap()
	}
	return account.Clone(), nil
}
func (r *MemoryRepository) ListAccounts(_ context.Context) ([]Account, error) {
	out := make([]Account, 0, len(r.accounts))
	for _, a := range r.accounts {
		out = append(out, a.Clone())
	}
	return out, nil
}

func newAccount(id string) Account {
	return Account{AccountID: id, PersonalMap: exploration.NewMap(), SelectedShipID: "starter", Ships: map[string]Ship{"starter": {Usable: true, Discoveries: make(map[string]struct{})}}, Discoveries: make(map[string]struct{}), Achievements: make(map[string]struct{}), Titles: make(map[string]struct{})}
}

func (r *MemoryRepository) ApplyPurchase(_ context.Context, p Purchase) (PurchaseResult, error) {
	if old, ok := r.purchases[p.OperationID]; ok {
		if old.AccountID != p.AccountID || old.ShipID != p.ShipID || old.Cost != p.Cost {
			return PurchaseResult{}, ErrOperationConflict
		}
		return old, nil
	}
	a, _ := r.LoadAccount(context.Background(), p.AccountID)
	if a.Credits < p.Cost {
		return PurchaseResult{}, ErrInsufficientCredits
	}
	a.Credits -= p.Cost
	s := a.Ships[p.ShipID]
	s.Usable = true
	if p.InsuranceIncluded {
		s.Insured = true
	}
	if s.Discoveries == nil {
		s.Discoveries = map[string]struct{}{}
	}
	a.Ships[p.ShipID] = s
	r.accounts[p.AccountID] = a
	result := PurchaseResult{OperationID: p.OperationID, AccountID: p.AccountID, ShipID: p.ShipID, Cost: p.Cost, Credits: a.Credits}
	r.purchases[p.OperationID] = result
	return result, nil
}

func (r *MemoryRepository) ApplyInsurance(_ context.Context, p InsurancePurchase) (InsurancePurchaseResult, error) {
	if old, ok := r.insurance[p.OperationID]; ok {
		if old.AccountID != p.AccountID || old.ShipID != p.ShipID || old.Cost != p.Cost {
			return InsurancePurchaseResult{}, ErrOperationConflict
		}
		return old, nil
	}
	a, _ := r.LoadAccount(context.Background(), p.AccountID)
	if p.WorldApplied {
		ship, ok := a.Ships[p.ShipID]
		if !ok || !ship.Usable {
			return InsurancePurchaseResult{}, errors.New("world-applied insurance is not reflected in account")
		}
		if a.Credits != p.CreditsAfter {
			if a.Credits < p.Cost {
				return InsurancePurchaseResult{}, ErrInsufficientCredits
			}
			a.Credits -= p.Cost
		}
		ship.Insured = true
		a.Ships[p.ShipID] = ship
		r.accounts[p.AccountID] = a
		result := InsurancePurchaseResult{OperationID: p.OperationID, AccountID: p.AccountID, ShipID: p.ShipID, Cost: p.Cost, Credits: a.Credits}
		r.insurance[p.OperationID] = result
		return result, nil
	}
	if a.Credits < p.Cost {
		return InsurancePurchaseResult{}, ErrInsufficientCredits
	}
	ship, ok := a.Ships[p.ShipID]
	if !ok || !ship.Usable {
		return InsurancePurchaseResult{}, errors.New("ship is not usable")
	}
	if ship.Insured {
		return InsurancePurchaseResult{}, errors.New("ship is already insured")
	}
	a.Credits -= p.Cost
	ship.Insured = true
	a.Ships[p.ShipID] = ship
	r.accounts[p.AccountID] = a
	result := InsurancePurchaseResult{OperationID: p.OperationID, AccountID: p.AccountID, ShipID: p.ShipID, Cost: p.Cost, Credits: a.Credits}
	r.insurance[p.OperationID] = result
	return result, nil
}

func (r *MemoryRepository) SaveAccountFacts(_ context.Context, account Account) error {
	r.accounts[account.AccountID] = account.Clone()
	return nil
}

func (r *MemoryRepository) SaveExploration(_ context.Context, update ExplorationUpdate) error {
	account, _ := r.LoadAccount(context.Background(), update.AccountID)
	account.PersonalMap.Tiles[update.Tile] = struct{}{}
	if update.BiomeID != "" {
		account.PersonalMap.Biomes[update.BiomeID] = struct{}{}
	}
	r.accounts[update.AccountID] = account
	return nil
}

func (r *MemoryRepository) SaveCoordinate(_ context.Context, accountID string, kind CoordinateKind, value exploration.SavedCoordinate) error {
	account, _ := r.LoadAccount(context.Background(), accountID)
	if kind == Destination {
		account.PersonalMap.Destinations[value.ID] = value
	} else {
		account.PersonalMap.Markers[value.ID] = value
	}
	r.accounts[accountID] = account
	return nil
}

func (r *MemoryRepository) DeleteCoordinate(_ context.Context, accountID string, kind CoordinateKind, id string) error {
	account, _ := r.LoadAccount(context.Background(), accountID)
	if kind == Destination {
		delete(account.PersonalMap.Destinations, id)
	} else {
		delete(account.PersonalMap.Markers, id)
	}
	r.accounts[accountID] = account
	return nil
}

func (r *MemoryRepository) ApplySale(_ context.Context, sale Sale) (SaleResult, error) {
	if previous, exists := r.operations[sale.OperationID]; exists {
		if previous.AccountID != sale.AccountID || previous.CreditsEarned != sale.CreditsEarned {
			return SaleResult{}, ErrOperationConflict
		}
		return previous, nil
	}
	account := r.accounts[sale.AccountID]
	account.AccountID = sale.AccountID
	account.Credits += sale.CreditsEarned
	account.LifetimeScore += sale.CreditsEarned
	r.accounts[sale.AccountID] = account
	result := SaleResult{OperationID: sale.OperationID, AccountID: sale.AccountID, CreditsEarned: sale.CreditsEarned, Credits: account.Credits, LifetimeScore: account.LifetimeScore}
	r.operations[sale.OperationID] = result
	return result, nil
}

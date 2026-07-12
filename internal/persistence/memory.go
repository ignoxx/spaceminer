package persistence

import "context"

import "github.com/ignoxx/spaceminer/internal/exploration"

// MemoryRepository is the non-durable repository used by isolated application tests.
type MemoryRepository struct {
	accounts   map[string]Account
	operations map[string]SaleResult
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{accounts: make(map[string]Account), operations: make(map[string]SaleResult)}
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

func newAccount(id string) Account {
	return Account{AccountID: id, PersonalMap: exploration.NewMap(), SelectedShipID: "starter", Ships: map[string]Ship{"starter": {Usable: true, Discoveries: make(map[string]struct{})}}, Discoveries: make(map[string]struct{})}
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

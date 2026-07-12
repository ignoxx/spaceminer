package persistence

import "context"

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
		account = Account{AccountID: accountID}
	}
	return account, nil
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

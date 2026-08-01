package server

import (
	"context"
	"time"

	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/persistence"
)

// metricsRepository measures the real repository boundary, including retries,
// without moving persistence work onto the authoritative world actor.
type metricsRepository struct {
	next    persistence.Repository
	metrics *serverMetrics
}

func (r metricsRepository) observed(started time.Time) {
	r.metrics.observePersistence(time.Since(started))
}

func (r metricsRepository) LoadAccount(ctx context.Context, id string) (value persistence.Account, err error) {
	defer r.observed(time.Now())
	return r.next.LoadAccount(ctx, id)
}
func (r metricsRepository) ListAccounts(ctx context.Context) (value []persistence.Account, err error) {
	defer r.observed(time.Now())
	return r.next.ListAccounts(ctx)
}
func (r metricsRepository) ApplySale(ctx context.Context, value persistence.Sale) (result persistence.SaleResult, err error) {
	defer r.observed(time.Now())
	return r.next.ApplySale(ctx, value)
}
func (r metricsRepository) ApplyPurchase(ctx context.Context, value persistence.Purchase) (result persistence.PurchaseResult, err error) {
	defer r.observed(time.Now())
	return r.next.ApplyPurchase(ctx, value)
}
func (r metricsRepository) ApplyInsurance(ctx context.Context, value persistence.InsurancePurchase) (result persistence.InsurancePurchaseResult, err error) {
	defer r.observed(time.Now())
	return r.next.ApplyInsurance(ctx, value)
}
func (r metricsRepository) SaveExploration(ctx context.Context, value persistence.ExplorationUpdate) (err error) {
	defer r.observed(time.Now())
	return r.next.SaveExploration(ctx, value)
}
func (r metricsRepository) SaveCoordinate(ctx context.Context, id string, kind persistence.CoordinateKind, value exploration.SavedCoordinate) (err error) {
	defer r.observed(time.Now())
	return r.next.SaveCoordinate(ctx, id, kind, value)
}

func (r metricsRepository) DeleteCoordinate(ctx context.Context, accountID string, kind persistence.CoordinateKind, id string) (err error) {
	defer r.observed(time.Now())
	return r.next.DeleteCoordinate(ctx, accountID, kind, id)
}
func (r metricsRepository) SaveAccountFacts(ctx context.Context, value persistence.Account) (err error) {
	defer r.observed(time.Now())
	return r.next.SaveAccountFacts(ctx, value)
}
func (r metricsRepository) ListActiveMutes(ctx context.Context, at time.Time) (value []persistence.Mute, err error) {
	defer r.observed(time.Now())
	return r.next.ListActiveMutes(ctx, at)
}
func (r metricsRepository) UpsertMute(ctx context.Context, value persistence.Mute) (err error) {
	defer r.observed(time.Now())
	return r.next.UpsertMute(ctx, value)
}
func (r metricsRepository) DeleteMute(ctx context.Context, id string) (err error) {
	defer r.observed(time.Now())
	return r.next.DeleteMute(ctx, id)
}

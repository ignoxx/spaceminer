package persistence

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ignoxx/spaceminer/internal/exploration"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

type SQLiteRepository struct{ db *sql.DB }

// OpenSQLite opens the single-host progression store, enables WAL, and applies
// all forward-only numbered migrations before returning it to the server.
func OpenSQLite(ctx context.Context, path string) (*SQLiteRepository, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("database path must not be empty")
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open SQLite: %w", err)
	}
	db.SetMaxOpenConns(1)
	fail := func(err error) (*SQLiteRepository, error) { _ = db.Close(); return nil, err }
	if _, err = db.ExecContext(ctx, "PRAGMA journal_mode=WAL"); err != nil {
		return fail(fmt.Errorf("enable SQLite WAL: %w", err))
	}
	if _, err = db.ExecContext(ctx, "PRAGMA foreign_keys=ON"); err != nil {
		return fail(fmt.Errorf("enable SQLite foreign keys: %w", err))
	}
	if err = migrate(ctx, db); err != nil {
		return fail(fmt.Errorf("apply SQLite migrations: %w", err))
	}
	return &SQLiteRepository{db: db}, nil
}

func (r *SQLiteRepository) Close() error { return r.db.Close() }

func (r *SQLiteRepository) ListActiveMutes(ctx context.Context, now time.Time) ([]Mute, error) {
	if _, err := r.db.ExecContext(ctx, "DELETE FROM chat_mutes WHERE expires_at_millis <= ?", now.UnixMilli()); err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, "SELECT account_id,display_name,muted_by,expires_at_millis FROM chat_mutes ORDER BY account_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Mute
	for rows.Next() {
		var m Mute
		var expires int64
		if err := rows.Scan(&m.AccountID, &m.DisplayName, &m.MutedBy, &expires); err != nil {
			return nil, err
		}
		m.ExpiresAt = time.UnixMilli(expires)
		result = append(result, m)
	}
	return result, rows.Err()
}
func (r *SQLiteRepository) UpsertMute(ctx context.Context, m Mute) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO chat_mutes(account_id,display_name,muted_by,expires_at_millis) VALUES(?,?,?,?) ON CONFLICT(account_id) DO UPDATE SET display_name=excluded.display_name,muted_by=excluded.muted_by,expires_at_millis=excluded.expires_at_millis`, m.AccountID, m.DisplayName, m.MutedBy, m.ExpiresAt.UnixMilli())
	return err
}
func (r *SQLiteRepository) DeleteMute(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM chat_mutes WHERE account_id=?", id)
	return err
}

func migrate(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL)`); err != nil {
		return err
	}
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		return err
	}
	migrations, err := planMigrations(entries)
	if err != nil {
		return err
	}
	for _, migration := range migrations {
		name, version := migration.name, migration.version
		var appliedName string
		err = db.QueryRowContext(ctx, "SELECT name FROM schema_migrations WHERE version = ?", version).Scan(&appliedName)
		if err == nil {
			if appliedName != name {
				return fmt.Errorf("migration %d was applied as %q, not %q", version, appliedName, name)
			}
			continue
		}
		if err != sql.ErrNoRows {
			return err
		}
		body, err := migrationFiles.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, string(body)); err == nil {
			_, err = tx.ExecContext(ctx, "INSERT INTO schema_migrations(version, name) VALUES (?, ?)", version, name)
		}
		if err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %s: %w", name, err)
		}
		if err = tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %s: %w", name, err)
		}
	}
	rows, err := db.QueryContext(ctx, "SELECT version, name FROM schema_migrations ORDER BY version")
	if err != nil {
		return err
	}
	applied := make([]plannedMigration, 0, len(migrations))
	for rows.Next() {
		var migration plannedMigration
		if err := rows.Scan(&migration.version, &migration.name); err != nil {
			rows.Close()
			return err
		}
		applied = append(applied, migration)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if len(applied) != len(migrations) {
		return fmt.Errorf("database schema has %d migrations; this server knows %d", len(applied), len(migrations))
	}
	for i := range migrations {
		if applied[i] != migrations[i] {
			return fmt.Errorf("database migration %d is %q; expected %d %q", applied[i].version, applied[i].name, migrations[i].version, migrations[i].name)
		}
	}
	var integrity string
	if err := db.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&integrity); err != nil {
		return fmt.Errorf("check SQLite integrity: %w", err)
	}
	if integrity != "ok" {
		return fmt.Errorf("SQLite integrity check failed: %s", integrity)
	}
	return nil
}

type plannedMigration struct {
	name    string
	version int
}

func planMigrations(entries []fs.DirEntry) ([]plannedMigration, error) {
	planned := make([]plannedMigration, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		prefix, _, ok := strings.Cut(name, "_")
		if entry.IsDir() || !ok || !strings.HasSuffix(name, ".sql") {
			return nil, fmt.Errorf("invalid migration filename %q", name)
		}
		version, err := strconv.Atoi(prefix)
		if err != nil || version <= 0 {
			return nil, fmt.Errorf("invalid migration version in %q", name)
		}
		planned = append(planned, plannedMigration{name: name, version: version})
	}
	sort.Slice(planned, func(i, j int) bool { return planned[i].version < planned[j].version })
	for i := 1; i < len(planned); i++ {
		if planned[i-1].version == planned[i].version {
			return nil, fmt.Errorf("duplicate migration version %d in %q and %q", planned[i].version, planned[i-1].name, planned[i].name)
		}
	}
	return planned, nil
}

func (r *SQLiteRepository) LoadAccount(ctx context.Context, accountID string) (Account, error) {
	account := newAccount(accountID)
	err := r.db.QueryRowContext(ctx, "SELECT display_name, credits, lifetime_score, selected_ship_id, selected_title, latest_achievement_id, expeditions, expedition_duration_ms, expedition_distance, furthest_point, cargo_units, expedition_credits, deaths, largest_cargo_haul FROM accounts WHERE account_id = ?", accountID).Scan(&account.DisplayName, &account.Credits, &account.LifetimeScore, &account.SelectedShipID, &account.SelectedTitle, &account.LatestAchievementID, &account.Statistics.Expeditions, &account.Statistics.DurationMillis, &account.Statistics.Distance, &account.Statistics.FurthestPoint, &account.Statistics.CargoUnits, &account.Statistics.CreditsEarned, &account.Statistics.Deaths, &account.Statistics.LargestCargoHaul)
	if err == sql.ErrNoRows {
		return account, nil
	}
	if err != nil {
		return Account{}, fmt.Errorf("load account %q: %w", accountID, err)
	}
	rows, err := r.db.QueryContext(ctx, "SELECT ship_id, usable, insured, distance, duration_ms, expeditions, cargo_units, credits_earned, largest_cargo_haul FROM account_ships WHERE account_id = ?", accountID)
	if err != nil {
		return Account{}, err
	}
	account.Ships = make(map[string]Ship)
	for rows.Next() {
		var id string
		var ship Ship
		ship.Discoveries = make(map[string]struct{})
		if err := rows.Scan(&id, &ship.Usable, &ship.Insured, &ship.Distance, &ship.DurationMillis, &ship.Expeditions, &ship.CargoUnits, &ship.CreditsEarned, &ship.LargestCargoHaul); err != nil {
			rows.Close()
			return Account{}, err
		}
		account.Ships[id] = ship
	}
	if err := rows.Close(); err != nil {
		return Account{}, err
	}
	for query, target := range map[string]map[string]struct{}{"SELECT achievement_id FROM account_achievements WHERE account_id = ?": account.Achievements, "SELECT title FROM account_titles WHERE account_id = ?": account.Titles} {
		rows, err = r.db.QueryContext(ctx, query, accountID)
		if err != nil {
			return Account{}, err
		}
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return Account{}, err
			}
			target[id] = struct{}{}
		}
		if err = rows.Close(); err != nil {
			return Account{}, err
		}
	}
	rows, err = r.db.QueryContext(ctx, "SELECT ship_id, resource_id FROM account_ship_discoveries WHERE account_id = ?", accountID)
	if err != nil {
		return Account{}, err
	}
	for rows.Next() {
		var shipID, resourceID string
		if err := rows.Scan(&shipID, &resourceID); err != nil {
			rows.Close()
			return Account{}, err
		}
		ship := account.Ships[shipID]
		if ship.Discoveries == nil {
			ship.Discoveries = make(map[string]struct{})
		}
		ship.Discoveries[resourceID] = struct{}{}
		account.Ships[shipID] = ship
	}
	if err := rows.Close(); err != nil {
		return Account{}, err
	}
	rows, err = r.db.QueryContext(ctx, "SELECT resource_id FROM account_discoveries WHERE account_id = ?", accountID)
	if err != nil {
		return Account{}, err
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return Account{}, err
		}
		account.Discoveries[id] = struct{}{}
	}
	if err := rows.Close(); err != nil {
		return Account{}, err
	}
	rows, err = r.db.QueryContext(ctx, "SELECT tile_x, tile_y FROM exploration_tiles WHERE account_id = ?", accountID)
	if err != nil {
		return Account{}, err
	}
	for rows.Next() {
		var tile exploration.Tile
		if err := rows.Scan(&tile.X, &tile.Y); err != nil {
			rows.Close()
			return Account{}, err
		}
		account.PersonalMap.Tiles[tile] = struct{}{}
	}
	if err := rows.Close(); err != nil {
		return Account{}, err
	}
	rows, err = r.db.QueryContext(ctx, "SELECT biome_id FROM discovered_biomes WHERE account_id = ?", accountID)
	if err != nil {
		return Account{}, err
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return Account{}, err
		}
		account.PersonalMap.Biomes[id] = struct{}{}
	}
	if err := rows.Close(); err != nil {
		return Account{}, err
	}
	rows, err = r.db.QueryContext(ctx, "SELECT kind, coordinate_id, label, x, y FROM saved_coordinates WHERE account_id = ?", accountID)
	if err != nil {
		return Account{}, err
	}
	for rows.Next() {
		var kind CoordinateKind
		var v exploration.SavedCoordinate
		if err := rows.Scan(&kind, &v.ID, &v.Label, &v.Point.X, &v.Point.Y); err != nil {
			rows.Close()
			return Account{}, err
		}
		if kind == Destination {
			account.PersonalMap.Destinations[v.ID] = v
		} else {
			account.PersonalMap.Markers[v.ID] = v
		}
	}
	if err := rows.Close(); err != nil {
		return Account{}, err
	}
	return account, rows.Err()
}
func (r *SQLiteRepository) ListAccounts(ctx context.Context) ([]Account, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT account_id FROM accounts ORDER BY account_id`)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	out := make([]Account, 0, len(ids))
	for _, id := range ids {
		a, err := r.LoadAccount(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

func (r *SQLiteRepository) SaveAccountFacts(ctx context.Context, account Account) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO accounts(account_id,display_name,selected_ship_id,selected_title,latest_achievement_id,expeditions,expedition_duration_ms,expedition_distance,furthest_point,cargo_units,expedition_credits,deaths,largest_cargo_haul) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(account_id) DO UPDATE SET display_name=excluded.display_name,selected_ship_id=excluded.selected_ship_id,selected_title=excluded.selected_title,latest_achievement_id=excluded.latest_achievement_id,expeditions=excluded.expeditions,expedition_duration_ms=excluded.expedition_duration_ms,expedition_distance=excluded.expedition_distance,furthest_point=excluded.furthest_point,cargo_units=excluded.cargo_units,expedition_credits=excluded.expedition_credits,deaths=excluded.deaths,largest_cargo_haul=excluded.largest_cargo_haul`, account.AccountID, account.DisplayName, account.SelectedShipID, account.SelectedTitle, account.LatestAchievementID, account.Statistics.Expeditions, account.Statistics.DurationMillis, account.Statistics.Distance, account.Statistics.FurthestPoint, account.Statistics.CargoUnits, account.Statistics.CreditsEarned, account.Statistics.Deaths, account.Statistics.LargestCargoHaul)
	if err != nil {
		return err
	}
	for id, s := range account.Ships {
		_, err = tx.ExecContext(ctx, `INSERT INTO account_ships(account_id,ship_id,usable,insured,distance,duration_ms,expeditions,cargo_units,credits_earned,largest_cargo_haul) VALUES(?,?,?,?,?,?,?,?,?,?) ON CONFLICT(account_id,ship_id) DO UPDATE SET usable=excluded.usable,insured=excluded.insured,distance=excluded.distance,duration_ms=excluded.duration_ms,expeditions=excluded.expeditions,cargo_units=excluded.cargo_units,credits_earned=excluded.credits_earned,largest_cargo_haul=excluded.largest_cargo_haul`, account.AccountID, id, s.Usable, s.Insured, s.Distance, s.DurationMillis, s.Expeditions, s.CargoUnits, s.CreditsEarned, s.LargestCargoHaul)
		if err != nil {
			return err
		}
		for resourceID := range s.Discoveries {
			if _, err = tx.ExecContext(ctx, `INSERT INTO account_ship_discoveries(account_id,ship_id,resource_id) VALUES(?,?,?) ON CONFLICT DO NOTHING`, account.AccountID, id, resourceID); err != nil {
				return err
			}
		}
	}
	for id := range account.Discoveries {
		if _, err = tx.ExecContext(ctx, `INSERT INTO account_discoveries(account_id,resource_id) VALUES(?,?) ON CONFLICT DO NOTHING`, account.AccountID, id); err != nil {
			return err
		}
	}
	for id := range account.Achievements {
		if _, err = tx.ExecContext(ctx, `INSERT INTO account_achievements(account_id,achievement_id) VALUES(?,?) ON CONFLICT DO NOTHING`, account.AccountID, id); err != nil {
			return err
		}
	}
	for title := range account.Titles {
		if _, err = tx.ExecContext(ctx, `INSERT INTO account_titles(account_id,title) VALUES(?,?) ON CONFLICT DO NOTHING`, account.AccountID, title); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *SQLiteRepository) ApplyPurchase(ctx context.Context, p Purchase) (PurchaseResult, error) {
	if p.Cost > math.MaxInt64 {
		return PurchaseResult{}, fmt.Errorf("purchase cost exceeds SQLite integer range")
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return PurchaseResult{}, err
	}
	defer tx.Rollback()
	var old PurchaseResult
	err = tx.QueryRowContext(ctx, `SELECT operation_id,account_id,ship_id,cost,credits_result FROM purchase_operations WHERE operation_id=?`, p.OperationID).Scan(&old.OperationID, &old.AccountID, &old.ShipID, &old.Cost, &old.Credits)
	if err == nil {
		if old.AccountID != p.AccountID || old.ShipID != p.ShipID || old.Cost != p.Cost {
			return PurchaseResult{}, ErrOperationConflict
		}
		return old, nil
	}
	if err != sql.ErrNoRows {
		return PurchaseResult{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO accounts(account_id) VALUES(?) ON CONFLICT DO NOTHING`, p.AccountID); err != nil {
		return PurchaseResult{}, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE accounts SET credits=credits-? WHERE account_id=? AND credits>=?`, p.Cost, p.AccountID, p.Cost)
	if err != nil {
		return PurchaseResult{}, err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return PurchaseResult{}, ErrInsufficientCredits
	}
	insured := 0
	if p.InsuranceIncluded {
		insured = 1
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO account_ships(account_id,ship_id,usable,insured) VALUES(?,?,1,?) ON CONFLICT(account_id,ship_id) DO UPDATE SET usable=1,insured=CASE WHEN ?=1 THEN 1 ELSE account_ships.insured END`, p.AccountID, p.ShipID, insured, insured); err != nil {
		return PurchaseResult{}, err
	}
	result := PurchaseResult{OperationID: p.OperationID, AccountID: p.AccountID, ShipID: p.ShipID, Cost: p.Cost}
	if err = tx.QueryRowContext(ctx, `SELECT credits FROM accounts WHERE account_id=?`, p.AccountID).Scan(&result.Credits); err != nil {
		return PurchaseResult{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO purchase_operations(operation_id,account_id,ship_id,cost,credits_result) VALUES(?,?,?,?,?)`, result.OperationID, result.AccountID, result.ShipID, result.Cost, result.Credits); err != nil {
		return PurchaseResult{}, err
	}
	if err = tx.Commit(); err != nil {
		return PurchaseResult{}, err
	}
	return result, nil
}

func (r *SQLiteRepository) ApplyInsurance(ctx context.Context, p InsurancePurchase) (InsurancePurchaseResult, error) {
	if p.Cost > math.MaxInt64 {
		return InsurancePurchaseResult{}, fmt.Errorf("insurance cost exceeds SQLite integer range")
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return InsurancePurchaseResult{}, err
	}
	defer tx.Rollback()
	var old InsurancePurchaseResult
	err = tx.QueryRowContext(ctx, `SELECT operation_id,account_id,ship_id,cost,credits_result FROM insurance_operations WHERE operation_id=?`, p.OperationID).Scan(&old.OperationID, &old.AccountID, &old.ShipID, &old.Cost, &old.Credits)
	if err == nil {
		if old.AccountID != p.AccountID || old.ShipID != p.ShipID || old.Cost != p.Cost {
			return InsurancePurchaseResult{}, ErrOperationConflict
		}
		return old, nil
	}
	if err != sql.ErrNoRows {
		return InsurancePurchaseResult{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO accounts(account_id) VALUES(?) ON CONFLICT DO NOTHING`, p.AccountID); err != nil {
		return InsurancePurchaseResult{}, err
	}
	if p.WorldApplied {
		var credits uint64
		var insured int
		var usable int
		err = tx.QueryRowContext(ctx, `SELECT accounts.credits, account_ships.insured, account_ships.usable FROM accounts JOIN account_ships ON account_ships.account_id=accounts.account_id AND account_ships.ship_id=? WHERE accounts.account_id=?`, p.ShipID, p.AccountID).Scan(&credits, &insured, &usable)
		if errors.Is(err, sql.ErrNoRows) {
			return InsurancePurchaseResult{}, fmt.Errorf("world-applied insurance is not reflected in account")
		}
		if err != nil {
			return InsurancePurchaseResult{}, err
		}
		if usable == 0 {
			return InsurancePurchaseResult{}, fmt.Errorf("world-applied insurance is not reflected in account")
		}
		if credits != p.CreditsAfter {
			res, err := tx.ExecContext(ctx, `UPDATE accounts SET credits=credits-? WHERE account_id=? AND credits>=?`, p.Cost, p.AccountID, p.Cost)
			if err != nil {
				return InsurancePurchaseResult{}, err
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return InsurancePurchaseResult{}, ErrInsufficientCredits
			}
			if err = tx.QueryRowContext(ctx, `SELECT credits FROM accounts WHERE account_id=?`, p.AccountID).Scan(&credits); err != nil {
				return InsurancePurchaseResult{}, err
			}
		}
		if insured == 0 {
			if _, err = tx.ExecContext(ctx, `UPDATE account_ships SET insured=1 WHERE account_id=? AND ship_id=? AND usable=1`, p.AccountID, p.ShipID); err != nil {
				return InsurancePurchaseResult{}, err
			}
		}
		result := InsurancePurchaseResult{OperationID: p.OperationID, AccountID: p.AccountID, ShipID: p.ShipID, Cost: p.Cost, Credits: credits}
		if _, err = tx.ExecContext(ctx, `INSERT INTO insurance_operations(operation_id,account_id,ship_id,cost,credits_result) VALUES(?,?,?,?,?)`, result.OperationID, result.AccountID, result.ShipID, result.Cost, result.Credits); err != nil {
			return InsurancePurchaseResult{}, err
		}
		if err = tx.Commit(); err != nil {
			return InsurancePurchaseResult{}, err
		}
		return result, nil
	}
	res, err := tx.ExecContext(ctx, `UPDATE accounts SET credits=credits-? WHERE account_id=? AND credits>=?`, p.Cost, p.AccountID, p.Cost)
	if err != nil {
		return InsurancePurchaseResult{}, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return InsurancePurchaseResult{}, ErrInsufficientCredits
	}
	res, err = tx.ExecContext(ctx, `UPDATE account_ships SET insured=1 WHERE account_id=? AND ship_id=? AND usable=1 AND insured=0`, p.AccountID, p.ShipID)
	if err != nil {
		return InsurancePurchaseResult{}, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return InsurancePurchaseResult{}, fmt.Errorf("ship is unavailable for insurance")
	}
	result := InsurancePurchaseResult{OperationID: p.OperationID, AccountID: p.AccountID, ShipID: p.ShipID, Cost: p.Cost}
	if err = tx.QueryRowContext(ctx, `SELECT credits FROM accounts WHERE account_id=?`, p.AccountID).Scan(&result.Credits); err != nil {
		return InsurancePurchaseResult{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO insurance_operations(operation_id,account_id,ship_id,cost,credits_result) VALUES(?,?,?,?,?)`, result.OperationID, result.AccountID, result.ShipID, result.Cost, result.Credits); err != nil {
		return InsurancePurchaseResult{}, err
	}
	if err = tx.Commit(); err != nil {
		return InsurancePurchaseResult{}, err
	}
	return result, nil
}

func (r *SQLiteRepository) SaveExploration(ctx context.Context, update ExplorationUpdate) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "INSERT INTO accounts(account_id) VALUES (?) ON CONFLICT(account_id) DO NOTHING", update.AccountID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO exploration_tiles(account_id,tile_x,tile_y) VALUES (?,?,?) ON CONFLICT DO NOTHING", update.AccountID, update.Tile.X, update.Tile.Y); err != nil {
		return err
	}
	if update.BiomeID != "" {
		if _, err = tx.ExecContext(ctx, "INSERT INTO discovered_biomes(account_id,biome_id) VALUES (?,?) ON CONFLICT DO NOTHING", update.AccountID, update.BiomeID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *SQLiteRepository) SaveCoordinate(ctx context.Context, accountID string, kind CoordinateKind, value exploration.SavedCoordinate) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO saved_coordinates(account_id,kind,coordinate_id,label,x,y) VALUES (?,?,?,?,?,?) ON CONFLICT(account_id,kind,coordinate_id) DO UPDATE SET label=excluded.label,x=excluded.x,y=excluded.y`, accountID, kind, value.ID, value.Label, value.Point.X, value.Point.Y)
	return err
}

func (r *SQLiteRepository) DeleteCoordinate(ctx context.Context, accountID string, kind CoordinateKind, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM saved_coordinates WHERE account_id=? AND kind=? AND coordinate_id=?`, accountID, kind, id)
	return err
}

func (r *SQLiteRepository) ApplySale(ctx context.Context, sale Sale) (SaleResult, error) {
	if sale.CreditsEarned > math.MaxInt64 {
		return SaleResult{}, fmt.Errorf("credits earned exceed SQLite integer range")
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return SaleResult{}, err
	}
	defer tx.Rollback()
	var previous SaleResult
	err = tx.QueryRowContext(ctx, `SELECT operation_id, account_id, credits_earned, credits_result, lifetime_score_result FROM sale_operations WHERE operation_id = ?`, sale.OperationID).
		Scan(&previous.OperationID, &previous.AccountID, &previous.CreditsEarned, &previous.Credits, &previous.LifetimeScore)
	if err == nil {
		if previous.AccountID != sale.AccountID || previous.CreditsEarned != sale.CreditsEarned {
			return SaleResult{}, ErrOperationConflict
		}
		return previous, nil
	}
	if err != sql.ErrNoRows {
		return SaleResult{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO accounts(account_id) VALUES (?) ON CONFLICT(account_id) DO NOTHING`, sale.AccountID); err != nil {
		return SaleResult{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE accounts SET credits = credits + ?, lifetime_score = lifetime_score + ? WHERE account_id = ?`, sale.CreditsEarned, sale.CreditsEarned, sale.AccountID); err != nil {
		return SaleResult{}, err
	}
	result := SaleResult{OperationID: sale.OperationID, AccountID: sale.AccountID, CreditsEarned: sale.CreditsEarned}
	if err = tx.QueryRowContext(ctx, `SELECT credits, lifetime_score FROM accounts WHERE account_id = ?`, sale.AccountID).Scan(&result.Credits, &result.LifetimeScore); err != nil {
		return SaleResult{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO sale_operations(operation_id, account_id, credits_earned, credits_result, lifetime_score_result) VALUES (?, ?, ?, ?, ?)`, result.OperationID, result.AccountID, result.CreditsEarned, result.Credits, result.LifetimeScore); err != nil {
		return SaleResult{}, err
	}
	if err = tx.Commit(); err != nil {
		return SaleResult{}, err
	}
	return result, nil
}

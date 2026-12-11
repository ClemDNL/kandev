package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
)

const (
	// ExactCancelEnforcementLevel is the highest marker level this backend can enforce.
	ExactCancelEnforcementLevel = 0

	exactCancelRequiredLevelKey = "exact_cancel_required_level"
	exactCancelStoreEpochKey    = "exact_cancel_store_epoch"
	exactCancelEpochCausePrefix = "exact_cancel_epoch_cause."
	exactCancelForfeitPrefix    = "exact_cancel_forfeit."
	acceptDowngradeCause        = "accept_downgrade"

	// PostgreSQL advisory lock identities, scoped to the database, not the schema.
	exactCancelPresenceLock int64 = 0x4b44455643414e01
	exactCancelMarkerLock   int64 = 0x4b44455643414e02
)

type exactCancelMetaReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	Rebind(string) string
}

// CheckExactCancelCompatibility refuses a store requiring a newer cancellation
// enforcement level. A legacy store without kandev_meta is unmarked.
func CheckExactCancelCompatibility(ctx context.Context, store *sqlx.DB) error {
	return checkExactCancelCompatibility(ctx, store, ExactCancelEnforcementLevel)
}

func checkExactCancelCompatibility(ctx context.Context, store *sqlx.DB, supported uint64) error {
	level, err := readExactCancelNumber(ctx, store, exactCancelRequiredLevelKey, "enforcement level")
	if db.IsMissingTableError(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if level > supported {
		return fmt.Errorf("database requires exact cancellation enforcement level %d (this binary supports %d); use a compatible Kandev version to stop agents and drain delivery, or explicitly forfeit unfinished state with kandev maintenance accept-downgrade", level, supported)
	}
	return nil
}

func readExactCancelNumber(ctx context.Context, store exactCancelMetaReader, key, label string) (uint64, error) {
	var value string
	err := store.QueryRowContext(ctx, store.Rebind(`SELECT value FROM kandev_meta WHERE key = ?`), key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read exact cancellation %s: %w", label, err)
	}
	number, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid exact cancellation %s: %w", label, err)
	}
	return number, nil
}

// LockExactCancelMarker serializes PostgreSQL marker and epoch transactions.
// SQLite callers already hold the writer reservation from BEGIN IMMEDIATE.
func LockExactCancelMarker(ctx context.Context, tx *sqlx.Tx) error {
	if !dialect.IsPostgres(tx.DriverName()) {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, exactCancelMarkerLock); err != nil {
		return fmt.Errorf("lock exact cancellation marker: %w", err)
	}
	return nil
}

// AdvanceExactCancelStoreEpoch records the next store epoch and its cause.
// Callers hold the marker transaction lock before reading or advancing the epoch.
func AdvanceExactCancelStoreEpoch(ctx context.Context, tx *sqlx.Tx, cause string) (uint64, error) {
	epoch, err := readExactCancelNumber(ctx, tx, exactCancelStoreEpochKey, "store epoch")
	if err != nil {
		return 0, err
	}
	if epoch == math.MaxUint64 {
		return 0, errors.New("exact cancellation store epoch exhausted")
	}
	epoch++
	key := strconv.FormatUint(epoch, 10)
	if err := writeExactCancelMeta(ctx, tx, exactCancelStoreEpochKey, key); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO kandev_meta (key, value) VALUES (?, ?)`), exactCancelEpochCausePrefix+key, cause); err != nil {
		return 0, fmt.Errorf("record exact cancellation epoch cause: %w", err)
	}
	return epoch, nil
}

func writeExactCancelMeta(ctx context.Context, tx *sqlx.Tx, key, value string) error {
	if _, err := tx.ExecContext(ctx, tx.Rebind(metaKeyUpsert), key, value); err != nil {
		return fmt.Errorf("write exact cancellation metadata %q: %w", key, err)
	}
	return nil
}

func clearExactCancelMarker(ctx context.Context, tx *sqlx.Tx) error {
	if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM kandev_meta WHERE key = ?`), exactCancelRequiredLevelKey); err != nil {
		return fmt.Errorf("clear exact cancellation marker: %w", err)
	}
	return nil
}

// RefreshExactCancelMarker derives the marker from the store-wide predicate in
// the same writer transaction as the underlying state change.
func RefreshExactCancelMarker(ctx context.Context, tx *sqlx.Tx, level uint64, active func(context.Context, *sqlx.Tx) (bool, error)) error {
	if err := LockExactCancelMarker(ctx, tx); err != nil {
		return err
	}
	needed, err := active(ctx, tx)
	if err != nil {
		return err
	}
	if needed {
		return writeExactCancelMeta(ctx, tx, exactCancelRequiredLevelKey, strconv.FormatUint(level, 10))
	}
	return clearExactCancelMarker(ctx, tx)
}

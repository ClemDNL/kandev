package persistence

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db/dialect"
)

// ErrExactCancelBackendPresent means a backend still owns this PostgreSQL database.
var ErrExactCancelBackendPresent = errors.New("cannot accept downgrade with a running backend on this PostgreSQL database")

// ForfeitExactCancel clears the marker and advances the epoch in a single
// transaction. SQLite callers must already hold the offline ownership lock.
func ForfeitExactCancel(ctx context.Context, store *sqlx.DB) (string, error) {
	tx, err := store.BeginTxx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin exact cancellation forfeit: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if dialect.IsPostgres(store.DriverName()) {
		// Use a transaction-level lock on the same key as the backend's
		// session-level lock. Losing this connection also aborts the forfeit.
		var exclusive bool
		if err := tx.GetContext(ctx, &exclusive, `SELECT pg_try_advisory_xact_lock($1)`, exactCancelPresenceLock); err != nil {
			return "", fmt.Errorf("check PostgreSQL backend presence: %w", err)
		}
		if !exclusive {
			return "", ErrExactCancelBackendPresent
		}
	}
	if err := LockExactCancelMarker(ctx, tx); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, metaTableDDL); err != nil {
		return "", fmt.Errorf("ensure exact cancellation metadata: %w", err)
	}
	level, err := readExactCancelNumber(ctx, tx, exactCancelRequiredLevelKey, "enforcement level")
	if err != nil {
		return "", err
	}
	epoch, err := AdvanceExactCancelStoreEpoch(ctx, tx, acceptDowngradeCause)
	if err != nil {
		return "", err
	}
	summary := fmt.Sprintf("unfinished exact cancellations and protected streams (required level %d)", level)
	if err := writeExactCancelMeta(ctx, tx, exactCancelForfeitPrefix+strconv.FormatUint(epoch, 10), summary); err != nil {
		return "", err
	}
	if err := clearExactCancelMarker(ctx, tx); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit exact cancellation forfeit: %w", err)
	}
	return summary, nil
}

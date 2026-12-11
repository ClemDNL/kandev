package maintenance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/backendapp/ownershiplock"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/persistence"
)

// AcceptDowngrade forfeits an installation's unfinished exact cancellation
// state without running repository migrations or ordinary maintenance.
func AcceptDowngrade(ctx context.Context, home, path string, database config.DatabaseConfig, noRunningBackends bool) (string, error) {
	if database.Driver == "postgres" && !noRunningBackends {
		return "", errors.New("PostgreSQL requires --no-running-backends; stop every backend using this database first")
	}
	targets, err := ownershiplock.Targets(home, database.Driver, path)
	if err != nil {
		return "", fmt.Errorf("compute ownership lock targets: %w", err)
	}
	owner, err := ownershiplock.Acquire(targets)
	if err != nil {
		return "", fmt.Errorf("acquire exclusive database access: %w", err)
	}
	defer func() { _ = owner.Close() }()
	store, err := openDowngradeStore(path, database)
	if err != nil {
		return "", fmt.Errorf("open database for downgrade override: %w", err)
	}
	defer func() { _ = store.Close() }()
	return persistence.ForfeitExactCancel(ctx, store)
}

func openDowngradeStore(path string, database config.DatabaseConfig) (*sqlx.DB, error) {
	var conn *sql.DB
	var err error
	driver := dialect.SQLite3
	switch database.Driver {
	case "sqlite":
		if _, err := os.Stat(path); err != nil {
			return nil, err
		}
		conn, err = db.OpenSQLite(path)
	case "postgres":
		driver = dialect.PGX
		conn, err = db.OpenPostgres(database.DSN(), 1, 1)
	default:
		return nil, fmt.Errorf("unsupported database driver: %s", database.Driver)
	}
	if err != nil {
		return nil, err
	}
	return sqlx.NewDb(conn, driver), nil
}

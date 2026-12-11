package launcher

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/backendapp/ownershiplock"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/persistence"
	"github.com/kandev/kandev/internal/testutil"
)

const (
	exactCancelRequiredLevelKey = "exact_cancel_required_level"
	exactCancelStoreEpochKey    = "exact_cancel_store_epoch"
	downgradeOverrideResult     = "unfinished exact cancellations and protected streams"
)

func TestAcceptDowngradeOverride(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		clearLauncherConfigurationEnvironment(t)
		home := t.TempDir()
		t.Chdir(home)
		path := filepath.Join(home, "kandev-test.db")
		t.Setenv("KANDEV_DATABASE_DRIVER", "sqlite")
		t.Setenv("KANDEV_DATABASE_PATH", path)
		store, err := sqlx.Open("sqlite3", path)
		require.NoError(t, err)
		t.Cleanup(func() { _ = store.Close() })
		seedMarkedStore(t, store)
		targets, err := ownershiplock.Targets(home, "sqlite", path)
		require.NoError(t, err)
		owner, err := ownershiplock.Acquire(targets)
		require.NoError(t, err)
		t.Cleanup(func() { _ = owner.Close() })
		output, err := downgradeCommand(t, home)
		requireExitFailure(t, output, err, "exclusive database access")
		assertMetaValue(t, store, exactCancelRequiredLevelKey, "1")
		assertMetaValue(t, store, exactCancelStoreEpochKey, "8")
		require.NoError(t, owner.Close())
		assertDowngradeOverride(t, home, store)
	})
	t.Run("postgres", func(t *testing.T) {
		home, store, _ := postgresDowngradeFixture(t)
		seedMarkedStore(t, store)
		assertDowngradeOverride(t, home, store, "--no-running-backends")
	})
}

func TestAcceptDowngradeAdvancesEpochAndRequiresConfirmation(t *testing.T) {
	home, store, _ := postgresDowngradeFixture(t)
	seedMarkedStore(t, store)
	output, err := downgradeCommand(t, home)
	requireExitFailure(t, output, err, "--no-running-backends")
	assertMetaValue(t, store, exactCancelRequiredLevelKey, "1")
	assertMetaValue(t, store, exactCancelStoreEpochKey, "8")
	assertDowngradeOverride(t, home, store, "--no-running-backends")
}

func TestAcceptDowngradeRollsBackOnEpochCauseConflict(t *testing.T) {
	home, store, _ := postgresDowngradeFixture(t)
	seedMarkedStore(t, store)
	inserted, err := persistence.WriteMetaKeyIfAbsent(store, "exact_cancel_epoch_cause.9", "restore")
	require.NoError(t, err)
	require.True(t, inserted)
	output, err := downgradeCommand(t, home, "--no-running-backends")
	requireExitFailure(t, output, err, "record exact cancellation epoch cause")
	assertMetaValue(t, store, exactCancelStoreEpochKey, "8")
	assertMetaValue(t, store, exactCancelRequiredLevelKey, "1")
	assertMetaValue(t, store, "exact_cancel_epoch_cause.9", "restore")
	assertMetaValue(t, store, "exact_cancel_forfeit.9", "")
}

func TestAcceptDowngradeRefusesWhileBackendRuns(t *testing.T) {
	home, store, cfg := postgresDowngradeFixture(t)
	pool, cleanup, err := persistence.Provide(cfg, nil, "")
	require.NoError(t, err)
	t.Cleanup(func() { _ = cleanup() })
	// Seeding after boot exercises the lifetime lock, not the startup check.
	seedMarkedStore(t, pool.Writer())
	output, err := downgradeCommand(t, home, "--no-running-backends")
	requireExitFailure(t, output, err, "running backend")
	assertMetaValue(t, store, exactCancelRequiredLevelKey, "1")
	require.NoError(t, cleanup())
	assertDowngradeOverride(t, home, store, "--no-running-backends")
}

func TestStartupRefusesWithExactCancelMarkerPostgres(t *testing.T) {
	_, store, cfg := postgresDowngradeFixture(t)
	seedMarkedStore(t, store)
	_, cleanup, err := persistence.Provide(cfg, nil, "")
	if cleanup != nil {
		require.NoError(t, cleanup())
	}
	require.ErrorContains(t, err, "accept-downgrade")
}

func postgresDowngradeFixture(t *testing.T) (string, *sqlx.DB, *config.Config) {
	t.Helper()
	dsn := testutil.PostgresDSNFromEnv(t)
	pg, err := pgx.ParseConfig(dsn)
	require.NoError(t, err)
	store := testutil.OpenIsolatedPostgres(t, dsn)
	var schema string
	require.NoError(t, store.Get(&schema, "SELECT current_schema()"))
	clearLauncherConfigurationEnvironment(t)
	home := t.TempDir()
	t.Chdir(home)
	t.Setenv("PGOPTIONS", "-c search_path="+schema)
	t.Setenv("KANDEV_DATABASE_DRIVER", "postgres")
	t.Setenv("KANDEV_DATABASE_HOST", pg.Host)
	t.Setenv("KANDEV_DATABASE_PORT", strconv.Itoa(int(pg.Port)))
	t.Setenv("KANDEV_DATABASE_USER", pg.User)
	t.Setenv("KANDEV_DATABASE_PASSWORD", pg.Password)
	t.Setenv("KANDEV_DATABASE_DBNAME", pg.Database)
	sslMode := "disable"
	if pg.TLSConfig != nil {
		sslMode = "require"
	}
	t.Setenv("KANDEV_DATABASE_SSLMODE", sslMode)
	cfg, err := loadBootstrapConfigWithHome(home)
	require.NoError(t, err)
	cfg.Database.MaxConns = 1
	return home, store, cfg
}

func seedMarkedStore(t *testing.T, store *sqlx.DB) {
	t.Helper()
	require.NoError(t, persistence.EnsureMetaTable(store))
	for key, value := range map[string]string{exactCancelRequiredLevelKey: "1", exactCancelStoreEpochKey: "8"} {
		inserted, err := persistence.WriteMetaKeyIfAbsent(store, key, value)
		require.NoError(t, err)
		require.True(t, inserted)
	}
}

func assertMetaValue(t *testing.T, store *sqlx.DB, key, want string) {
	t.Helper()
	value, err := persistence.ReadMetaKey(store, key)
	require.NoError(t, err)
	require.Equal(t, want, value, key)
}

func assertDowngradeOverride(t *testing.T, home string, store *sqlx.DB, flags ...string) {
	t.Helper()
	output, err := downgradeCommand(t, home, flags...)
	require.NoError(t, err, "%s", output)
	require.Contains(t, output, downgradeOverrideResult)
	assertMetaValue(t, store, exactCancelRequiredLevelKey, "")
	assertMetaValue(t, store, exactCancelStoreEpochKey, "9")
	assertMetaValue(t, store, "exact_cancel_epoch_cause.9", "accept_downgrade")
	assertMetaValue(t, store, "exact_cancel_forfeit.9", downgradeOverrideResult+" (required level 1)")
}

func requireExitFailure(t *testing.T, output string, err error, message string) {
	t.Helper()
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit, "%s", output)
	require.Equal(t, 1, exit.ExitCode(), output)
	require.Contains(t, output, message)
}

func downgradeCommand(t *testing.T, home string, flags ...string) (string, error) {
	t.Helper()
	args := append([]string{"-test.run=^TestExactCancelDowngradeCLIHelper$", "--", "accept-downgrade", "--home-dir", home}, flags...)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], args...)
	cmd.Env = append(os.Environ(), "KANDEV_TEST_DOWNGRADE_CLI=1")
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func TestExactCancelDowngradeCLIHelper(t *testing.T) {
	if os.Getenv("KANDEV_TEST_DOWNGRADE_CLI") != "1" {
		return
	}
	os.Exit(runMaintenance(os.Args[3:], BuildInfo{}))
}

package persistence

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/config"
)

// @covers AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.13
func TestStartupRefusesWithExactCancelMarker(t *testing.T) {
	home := seedVersionedUpgradeDB(t, "v2.0.0")
	backupDir := filepath.Join(home, "data", "backups")
	seedBootStaging(t, backupDir, bootStagingDirPrefix+"stale", 2*staleBootStagingAge)
	for _, name := range []string{"kandev-v1.9.9-20260101T000001Z.db", "kandev-v1.9.9-20260101T000002Z.db"} {
		require.NoError(t, os.WriteFile(filepath.Join(backupDir, name), []byte(name), 0o600))
	}
	before := backupTree(t, backupDir)
	store, err := sqlx.Open("sqlite3", filepath.Join(home, "data", "kandev.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	require.NoError(t, writeKey(store, "exact_cancel_required_level", "1"))
	cfg := &config.Config{HomeDir: home}
	pool, cleanup, err := Provide(cfg, nil, "v1.9.9")
	if cleanup != nil {
		require.NoError(t, cleanup())
	}
	require.ErrorContains(t, err, "accept-downgrade")
	require.Nil(t, pool)
	require.Equal(t, before, backupTree(t, backupDir))
}

func TestExactCancelMarkerRefusesLegacyAdoption(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "kandev.db")
	seedLegacyTaskDatabase(t, path)
	store, err := sqlx.Open("sqlite3", path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	require.NoError(t, ensureMetaTable(store))
	require.NoError(t, writeKey(store, "exact_cancel_required_level", "1"))
	require.NoError(t, store.Close())
	_, cleanup, err := Provide(&config.Config{HomeDir: home}, nil, "v1.9.9")
	if cleanup != nil {
		require.NoError(t, cleanup())
	}
	require.ErrorContains(t, err, "accept-downgrade")
	_, err = os.Stat(filepath.Join(home, "data"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func backupTree(t *testing.T, root string) map[string]string {
	t.Helper()
	entries := make(map[string]string)
	require.NoError(t, fs.WalkDir(os.DirFS(root), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			entries[path+"/"] = ""
			return nil
		}
		contents, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		entries[path] = string(contents)
		return err
	}))
	return entries
}

func TestExactCancelMarkerCorruptionRefusesStartup(t *testing.T) {
	home := seedVersionedUpgradeDB(t, "v2.0.0")
	store, err := sqlx.Open("sqlite3", filepath.Join(home, "data", "kandev.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	for _, value := range []string{"", "-1", "1.0", strings.Repeat("9", 22)} {
		require.NoError(t, writeKey(store, "exact_cancel_required_level", value))
		_, cleanup, err := Provide(&config.Config{HomeDir: home}, nil, "v2.0.0")
		if cleanup != nil {
			require.NoError(t, cleanup())
		}
		require.ErrorContains(t, err, "invalid exact cancellation enforcement level")
	}
}

func TestExactCancelMarkerWriterFollowsPredicate(t *testing.T) {
	pool, cleanup, err := Provide(&config.Config{HomeDir: t.TempDir()}, nil, "")
	require.NoError(t, err)
	t.Cleanup(func() { _ = cleanup() })
	store := pool.Writer()
	_, err = store.Exec(`CREATE TABLE protected_test_sessions (id TEXT PRIMARY KEY)`)
	require.NoError(t, err)
	ctx := t.Context()
	for _, step := range []struct {
		statement string
		session   string
		needed    bool
	}{
		{`INSERT INTO protected_test_sessions VALUES (?)`, "session-a", true},
		{`INSERT INTO protected_test_sessions VALUES (?)`, "session-b", true},
		{`DELETE FROM protected_test_sessions WHERE id = ?`, "session-a", true},
		{`DELETE FROM protected_test_sessions WHERE id = ?`, "session-b", false},
	} {
		changeProtectedTestSession(t, store, step.statement, step.session)
		require.NoError(t, checkExactCancelCompatibility(ctx, store, 1))
		err = checkExactCancelCompatibility(ctx, store, 0)
		if step.needed {
			require.ErrorContains(t, err, "requires exact cancellation enforcement level 1")
		} else {
			require.NoError(t, err)
		}
	}
}

func changeProtectedTestSession(t *testing.T, store *sqlx.DB, statement, session string) {
	t.Helper()
	ctx := t.Context()
	tx, err := store.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, statement, session)
	require.NoError(t, err)
	require.NoError(t, RefreshExactCancelMarker(ctx, tx, 1, anyProtectedTestSession))
	require.NoError(t, tx.Commit())
}

func anyProtectedTestSession(ctx context.Context, tx *sqlx.Tx) (bool, error) {
	var active bool
	err := tx.GetContext(ctx, &active, `SELECT EXISTS (SELECT 1 FROM protected_test_sessions)`)
	return active, err
}

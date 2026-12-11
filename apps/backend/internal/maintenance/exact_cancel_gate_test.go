package maintenance

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/persistence"
)

// @covers AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.13
func TestExactCancelMarkerRefusesMaintenanceBeforeBackup(t *testing.T) {
	f := newTestFixture(t)
	require.NoError(t, persistence.EnsureMetaTable(f.sqlxDB))
	_, err := persistence.WriteMetaKeyIfAbsent(f.sqlxDB, "exact_cancel_required_level", "1")
	require.NoError(t, err)
	home := filepath.Dir(f.dbPath)
	for _, tc := range []struct {
		name    string
		execute bool
	}{{"dry run", false}, {"execute", true}} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Run(t.Context(), home, "sqlite", f.dbPath, RunOptions{Execute: tc.execute}, nil)
			require.ErrorContains(t, err, "accept-downgrade")
			_, err = os.Stat(filepath.Join(home, "backups"))
			require.ErrorIs(t, err, os.ErrNotExist)
		})
	}
}

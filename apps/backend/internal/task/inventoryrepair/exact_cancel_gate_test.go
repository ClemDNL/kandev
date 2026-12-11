package inventoryrepair

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/persistence"
)

// @covers AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.13
func TestExactCancelMarkerRefusesInventoryRepair(t *testing.T) {
	f := newFixture(t)
	p := observedPlan(t, f)
	require.NoError(t, persistence.EnsureMetaTable(f.db))
	_, err := persistence.WriteMetaKeyIfAbsent(f.db, "exact_cancel_required_level", "1")
	require.NoError(t, err)
	for _, mode := range []string{modeApply, modeRollback} {
		t.Run(mode, func(t *testing.T) {
			err := repairWithIsolatedHost(p, mode)
			require.ErrorContains(t, err, "accept-downgrade")
			require.NoError(t, CheckPending(p.Home, p.Driver, p.Database))
			var branch string
			require.NoError(t, f.db.Get(&branch, `SELECT worktree_branch FROM task_environment_repos WHERE id='slot'`))
			require.Equal(t, "feature/stale", branch)
		})
	}
}

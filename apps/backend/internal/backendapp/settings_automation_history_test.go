package backendapp

import (
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/automation"
	internaldb "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/events/bus"
	mcphandlers "github.com/kandev/kandev/internal/mcp/handlers"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func TestSettingsUpdatePreservesRunHistoryPolicy(t *testing.T) {
	raw, err := internaldb.OpenSQLite(filepath.Join(t.TempDir(), "settings.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, raw.Close()) })
	database := sqlx.NewDb(raw, "sqlite3")
	store, err := automation.NewStore(database, database)
	require.NoError(t, err)
	log := newTestLogger()
	events := bus.NewMemoryEventBus(log)
	t.Cleanup(events.Close)
	svc := automation.NewService(store, events, log)
	ctx := authn.WithIdentity(t.Context(), authn.Identity{Synthetic: true})
	created, err := svc.CreateAutomation(ctx, &automation.CreateAutomationRequest{Name: "Before", WorkspaceID: "workspace-1", RunHistoryLimit: 50})
	require.NoError(t, err)
	limit := 60
	updated, err := svc.UpdateAutomation(ctx, created.ID, &automation.UpdateAutomationRequest{
		RunHistoryLimit: &limit, ExpectedRunHistoryPolicyRevision: &created.RunHistoryPolicyRevision,
	})
	require.NoError(t, err)
	require.Greater(t, updated.RunHistoryPolicyRevision, created.RunHistoryPolicyRevision)
	registry, err := buildSettingsRegistry()
	require.NoError(t, err)
	h := mcphandlers.NewHandlers(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, log)
	h.SetSettingsCatalog(registry)
	h.SetSettingsOperations(newSettingsOperations(registry, nil, nil, settingsDomainDependencies{automation: svc}))
	dispatcher := ws.NewDispatcher()
	h.RegisterHandlers(dispatcher)

	for _, field := range []string{"run_history_limit", "run_history_policy_revision", "expected_run_history_policy_revision", ""} {
		changes := map[string]any{"name": "After"}
		typ, name := ws.MessageTypeResponse, "After"
		if field != "" {
			changes[field] = 0
			typ, name = ws.MessageTypeError, "Before"
		}
		request, err := ws.NewRequest("settings-save", ws.ActionMCPUpdateSettings, map[string]any{
			"target":  map[string]any{"resource_type": "automation", "resource_id": created.ID, "workspace_id": created.WorkspaceID},
			"changes": changes,
		})
		require.NoError(t, err)
		reply, err := dispatcher.Dispatch(ctx, request)
		require.NoError(t, err)
		require.Equal(t, typ, reply.Type, string(reply.Payload))
		actual, err := store.GetAutomation(ctx, created.ID)
		require.NoError(t, err)
		require.Equal(t, name, actual.Name)
		require.Equal(t, limit, actual.RunHistoryLimit)
		require.Equal(t, updated.RunHistoryPolicyRevision, actual.RunHistoryPolicyRevision)
	}
}

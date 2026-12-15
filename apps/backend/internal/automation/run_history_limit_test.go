package automation

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/testutil"
	ws "github.com/kandev/kandev/pkg/websocket"
)

const (
	historyLimitField      = "run_history_limit"
	historyRevisionField   = "run_history_policy_revision"
	historyExpectedField   = "expected_run_history_policy_revision"
	historyPreflightAction = "automation.retention_preflight"
)

func dispatchHistoryRequest(t *testing.T, dispatcher *ws.Dispatcher, action string, fields map[string]any) *ws.Message {
	t.Helper()
	msg, err := ws.NewRequest("policy", action, fields)
	require.NoError(t, err)
	reply, err := dispatcher.Dispatch(t.Context(), msg)
	require.NoError(t, err)
	return reply
}

func historyResponse(t *testing.T, msg *ws.Message) map[string]any {
	t.Helper()
	require.Equal(t, ws.MessageTypeResponse, msg.Type, string(msg.Payload))
	var fields map[string]any
	require.NoError(t, json.Unmarshal(msg.Payload, &fields))
	return fields
}

func historyError(t *testing.T, msg *ws.Message, code string) ws.ErrorPayload {
	t.Helper()
	require.Equal(t, ws.MessageTypeError, msg.Type, string(msg.Payload))
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(msg.Payload, &payload))
	require.Equal(t, code, payload.Code)
	return payload
}

func historyDispatcher(svc *Service) *ws.Dispatcher {
	dispatcher := ws.NewDispatcher()
	registerWSHandlers(dispatcher, svc, logger.Default())
	return dispatcher
}

func createHistoryPolicyAutomation(t *testing.T, dispatcher *ws.Dispatcher, name string) map[string]any {
	t.Helper()
	return historyResponse(t, dispatchHistoryRequest(t, dispatcher, ws.ActionAutomationCreate,
		map[string]any{"name": name, "workspace_id": "ws-1"}))
}

// @covers AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.2, AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.6
func TestRunHistoryLimit_DefaultsOffAndPersists(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) { testHistoryLimitPersistence(t, newTestService(t)) })
	t.Run("postgres", func(t *testing.T) { testHistoryLimitPersistence(t, newPostgresHistoryService(t)) })
}

func newPostgresHistoryService(t *testing.T) *Service {
	t.Helper()
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	store, err := NewStore(db, db)
	require.NoError(t, err)
	log := logger.Default()
	return NewService(store, bus.NewMemoryEventBus(log), log)
}

func testHistoryLimitPersistence(t *testing.T, svc *Service) {
	t.Helper()
	dispatcher := historyDispatcher(svc)
	created := createHistoryPolicyAutomation(t, dispatcher, "initial")
	require.Equal(t, float64(0), created[historyLimitField])
	revision := created[historyRevisionField]
	id := created["id"].(string)
	for _, limit := range []int{1, 10000, 0} {
		updated := historyResponse(t, dispatchHistoryRequest(t, dispatcher, ws.ActionAutomationUpdate,
			map[string]any{"id": id, historyLimitField: limit, historyExpectedField: revision}))
		require.Equal(t, float64(limit), updated[historyLimitField])
		require.Greater(t, updated[historyRevisionField].(float64), revision.(float64))
		revision = updated[historyRevisionField]
		unrelated := historyResponse(t, dispatchHistoryRequest(t, dispatcher, ws.ActionAutomationUpdate,
			map[string]any{"id": id, "description": "unrelated"}))
		require.Equal(t, float64(limit), unrelated[historyLimitField])
		require.Equal(t, revision, unrelated[historyRevisionField])
		got := historyResponse(t, dispatchHistoryRequest(t, dispatcher, ws.ActionAutomationGet, map[string]any{"id": id}))
		require.Equal(t, float64(limit), got[historyLimitField])
		rows, err := svc.store.ListAutomations(t.Context(), "ws-1")
		require.NoError(t, err)
		require.Len(t, rows, 1)
		data, err := json.Marshal(rows[0])
		require.NoError(t, err)
		require.Contains(t, string(data), fmt.Sprintf(`"run_history_limit":%d`, limit))
	}
}

func TestRunHistoryLimit_MigrationDefaultsExistingRowsOff(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) { testHistoryMigration(t, newTestService(t)) })
	t.Run("postgres", func(t *testing.T) { testHistoryMigration(t, newPostgresHistoryService(t)) })
}

func testHistoryMigration(t *testing.T, svc *Service) {
	t.Helper()
	created := createHistoryPolicyAutomation(t, historyDispatcher(svc), "before upgrade")
	for _, column := range []string{historyLimitField, historyRevisionField, "run_history_policy_actor_id"} {
		_, err := svc.store.db.ExecContext(t.Context(), "ALTER TABLE automations DROP COLUMN "+column)
		require.NoError(t, err)
	}
	for range 2 {
		store, err := NewStore(svc.store.db, svc.store.ro)
		require.NoError(t, err)
		got, err := store.GetAutomation(t.Context(), created["id"].(string))
		require.NoError(t, err)
		require.Equal(t, "before upgrade", got.Name)
		payload, err := json.Marshal(got)
		require.NoError(t, err)
		require.Contains(t, string(payload), `"run_history_limit":0`)
	}
}

// @covers AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.4
func TestRunHistoryLimit_RejectsOutOfRange(t *testing.T) {
	dispatcher := historyDispatcher(newTestService(t))
	created := createHistoryPolicyAutomation(t, dispatcher, "initial")
	id, revision := created["id"], created[historyRevisionField]
	for _, value := range []any{-1, 10001, nil, 1.5, "1", true} {
		t.Run(fmt.Sprintf("limit_%v", value), func(t *testing.T) {
			create := map[string]any{"workspace_id": "ws-1", "name": "refused", historyLimitField: value}
			historyError(t, dispatchHistoryRequest(t, dispatcher, ws.ActionAutomationCreate, create), ws.ErrorCodeValidation)
			update := map[string]any{"id": id, "name": "refused", historyLimitField: value, historyExpectedField: revision}
			historyError(t, dispatchHistoryRequest(t, dispatcher, ws.ActionAutomationUpdate, update), ws.ErrorCodeValidation)
		})
	}
	for _, value := range []any{nil, -1, 0.5, "0", true} {
		update := map[string]any{"id": id, "name": "refused", historyLimitField: 0, historyExpectedField: value}
		historyError(t, dispatchHistoryRequest(t, dispatcher, ws.ActionAutomationUpdate, update), ws.ErrorCodeValidation)
	}
	historyError(t, dispatchHistoryRequest(t, dispatcher, ws.ActionAutomationUpdate,
		map[string]any{"id": id, "name": "refused", historyLimitField: 0}), ws.ErrorCodeValidation)
	listed := dispatchHistoryRequest(t, dispatcher, ws.ActionAutomationList, map[string]any{"workspace_id": "ws-1"})
	var rows []map[string]any
	require.NoError(t, json.Unmarshal(listed.Payload, &rows))
	require.Len(t, rows, 1)
	require.Equal(t, "initial", rows[0]["name"])
	require.Equal(t, revision, rows[0][historyRevisionField])
}

func TestRunHistoryLimit_StaleMixedSaveAndWriterPreflight(t *testing.T) {
	svc := newTestService(t)
	dispatcher := historyDispatcher(svc)
	created := createHistoryPolicyAutomation(t, dispatcher, "initial")
	id, old := created["id"], created[historyRevisionField]
	v := historyResponse(t, dispatchHistoryRequest(t, dispatcher, ws.ActionAutomationUpdate,
		map[string]any{"id": id, historyLimitField: 50, historyExpectedField: old}))
	current := v[historyRevisionField]
	conflict := historyError(t, dispatchHistoryRequest(t, dispatcher, ws.ActionAutomationUpdate,
		map[string]any{"id": id, "name": "must not commit", historyLimitField: 0, historyExpectedField: old}), ws.ErrorCodeConflict)
	require.Equal(t, "run_history_policy_conflict", conflict.Details["kind"])
	require.Equal(t, current, conflict.Details[historyRevisionField])
	require.Equal(t, float64(50), conflict.Details[historyLimitField])
	for _, tc := range []struct {
		revision any
		status   string
	}{{old, "stale"}, {current, "ok"}} {
		preflight := historyResponse(t, dispatchHistoryRequest(t, dispatcher, historyPreflightAction,
			map[string]any{"id": id, historyLimitField: 0, historyExpectedField: tc.revision}))
		require.Equal(t, tc.status, preflight["status"])
	}
	got := historyResponse(t, dispatchHistoryRequest(t, dispatcher, ws.ActionAutomationGet, map[string]any{"id": id}))
	require.Equal(t, "initial", got["name"])
	require.Equal(t, current, got[historyRevisionField])
	require.Equal(t, float64(50), got[historyLimitField])
}

func TestRunHistoryLimit_OnlyPolicyDoesNotResolveManagedDestination(t *testing.T) {
	svc := newTestService(t)
	svc.SetManagedConversationDestinationResolver(managedScheduleResolverFake{})
	dispatcher := historyDispatcher(svc)
	created := historyResponse(t, dispatchHistoryRequest(t, dispatcher, ws.ActionAutomationCreate, map[string]any{
		"name": "managed", "workspace_id": "ws-1", "task_mode": "managed_conversation",
		"managed_destination": map[string]any{"plugin_id": "coordinator", "instance_key": "daily-brief", "revision": 7},
	}))
	svc.SetManagedConversationDestinationResolver(nil)
	changed := historyResponse(t, dispatchHistoryRequest(t, dispatcher, ws.ActionAutomationUpdate, map[string]any{
		"id": created["id"], historyLimitField: 50, historyExpectedField: created[historyRevisionField],
	}))
	require.Equal(t, float64(50), changed[historyLimitField])
	require.Equal(t, created["managed_destination"], changed["managed_destination"])
}

func TestExportRunHistoryLimit_YAMLAndZIP(t *testing.T) {
	svc, lookup := exportServiceTestFixture(t)
	lookup.exists["ws-1"] = true
	dispatcher := historyDispatcher(svc)
	createHistoryPolicyAutomation(t, dispatcher, "Off")
	historyResponse(t, dispatchHistoryRequest(t, dispatcher, ws.ActionAutomationCreate,
		map[string]any{"workspace_id": "ws-1", "name": "On", historyLimitField: 50}))
	router := newExportTestRouter(svc)
	plain := doExportRequest(router, "/api/v1/workspaces/ws-1/automations/export")
	require.Equal(t, 200, plain.Code)
	require.Len(t, checkExportHistoryLimit(t, plain.Body.Bytes()), 2)
	archive := doExportRequest(router, "/api/v1/workspaces/ws-1/automations/export/zip")
	require.Equal(t, 200, archive.Code)
	reader, err := zip.NewReader(bytes.NewReader(archive.Body.Bytes()), int64(archive.Body.Len()))
	require.NoError(t, err)
	seen := map[string]bool{}
	for _, file := range reader.File {
		if file.Name == "warnings.yaml" {
			continue
		}
		entry, err := file.Open()
		require.NoError(t, err)
		body, err := io.ReadAll(entry)
		require.NoError(t, entry.Close())
		require.NoError(t, err)
		for _, name := range checkExportHistoryLimit(t, body) {
			seen[name] = true
		}
	}
	require.Equal(t, map[string]bool{"Off": true, "On": true}, seen)
}

func checkExportHistoryLimit(t *testing.T, body []byte) []string {
	t.Helper()
	var doc struct {
		Automations []yaml.Node `yaml:"automations"`
	}
	require.NoError(t, yaml.Unmarshal(body, &doc))
	var names []string
	for _, row := range doc.Automations {
		var name string
		var policyAt = -1
		for i := 0; i < len(row.Content); i += 2 {
			switch row.Content[i].Value {
			case "name":
				name = row.Content[i+1].Value
			case historyLimitField:
				policyAt = i
			}
		}
		names = append(names, name)
		if name == "Off" {
			require.Equal(t, -1, policyAt)
		} else {
			require.Equal(t, "On", name)
			require.GreaterOrEqual(t, policyAt, 2, string(body))
			require.Equal(t, "max_concurrent_runs", row.Content[policyAt-2].Value)
			require.Equal(t, "50", row.Content[policyAt+1].Value)
		}
	}
	return names
}

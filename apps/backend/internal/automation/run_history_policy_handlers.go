package automation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	ws "github.com/kandev/kandev/pkg/websocket"
)

const (
	runHistoryLimitKey            = "run_history_limit"
	runHistoryExpectedRevisionKey = "expected_run_history_policy_revision"
)

func validateRunHistoryPayload(payload map[string]json.RawMessage, updating bool) error {
	for key, value := range payload {
		if !strings.EqualFold(key, runHistoryLimitKey) && !strings.EqualFold(key, runHistoryExpectedRevisionKey) {
			continue
		}
		var integer *int64
		if (key != runHistoryLimitKey && key != runHistoryExpectedRevisionKey) ||
			json.Unmarshal(value, &integer) != nil || integer == nil || *integer < 0 {
			return fmt.Errorf("%w: %s must be a non-negative integer", errInvalidRunHistoryPolicy, key)
		}
	}
	if updating && payload[runHistoryLimitKey] != nil && payload[runHistoryExpectedRevisionKey] == nil {
		return fmt.Errorf("%w: %s is required", errInvalidRunHistoryPolicy, runHistoryExpectedRevisionKey)
	}
	return nil
}

func wsRetentionPreflight(svc *Service) ws.HandlerFunc {
	return func(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
		if isMCPAutomationContext(ctx) {
			return automationMCPMutationDenied(msg)
		}
		var fields map[string]json.RawMessage
		if err := msg.ParsePayload(&fields); err != nil {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid payload", nil)
		}
		if err := validateRunHistoryPayload(fields, true); err != nil {
			return automationMutationError(msg, err)
		}
		var req struct {
			ID       string `json:"id"`
			Limit    *int   `json:"run_history_limit"`
			Expected *int64 `json:"expected_run_history_policy_revision"`
		}
		if err := msg.ParsePayload(&req); err != nil || req.ID == "" || req.Limit == nil || req.Expected == nil {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "id, run_history_limit and expected_run_history_policy_revision are required", nil)
		}
		result, err := svc.retentionPreflight(ctx, req.ID, *req.Limit, *req.Expected)
		if errors.Is(err, ErrAutomationNotFound) {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeNotFound, ErrAutomationNotFound.Error(), nil)
		}
		if err != nil {
			return automationMutationError(msg, err)
		}
		return ws.NewResponse(msg.ID, msg.Action, result)
	}
}

func runHistoryMutationError(msg *ws.Message, err error) (*ws.Message, bool, error) {
	var conflict *runHistoryPolicyConflict
	if errors.As(err, &conflict) {
		reply, encodeErr := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, conflict.Error(), map[string]any{
			"kind": "run_history_policy_conflict", runHistoryLimitKey: conflict.policy.Limit,
			"run_history_policy_revision": conflict.policy.Revision,
		})
		return reply, true, encodeErr
	}
	if errors.Is(err, errInvalidRunHistoryPolicy) {
		reply, encodeErr := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, err.Error(), nil)
		return reply, true, encodeErr
	}
	return nil, false, nil
}

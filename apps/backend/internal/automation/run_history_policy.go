package automation

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
)

const MaxRunHistoryLimit = 10000

var errInvalidRunHistoryPolicy = errors.New("invalid run history policy")

type runHistoryPolicy struct {
	Limit    int   `json:"run_history_limit" db:"run_history_limit"`
	Revision int64 `json:"run_history_policy_revision" db:"run_history_policy_revision"`
}

type runHistoryPolicyConflict struct{ policy runHistoryPolicy }

func (*runHistoryPolicyConflict) Error() string { return "automation run history policy changed" }

func validateRunHistoryLimit(limit int) error {
	if limit < 0 || limit > MaxRunHistoryLimit {
		return fmt.Errorf("%w: run_history_limit must be between 0 and %d", errInvalidRunHistoryPolicy, MaxRunHistoryLimit)
	}
	return nil
}

func validateRunHistoryUpdate(limit *int, revision *int64) error {
	if limit == nil {
		return nil
	}
	if revision == nil || *revision < 0 {
		return fmt.Errorf("%w: expected_run_history_policy_revision is required and must be non-negative", errInvalidRunHistoryPolicy)
	}
	return validateRunHistoryLimit(*limit)
}

func (r *UpdateAutomationRequest) isRunHistoryPolicyOnly() bool {
	return r.RunHistoryLimit != nil && !automationExecutableUpdate(r) &&
		r.Name == nil && r.Description == nil && r.Enabled == nil &&
		r.FollowUpPrompt == nil && r.PRContinuationStepID == nil &&
		r.PRMergedAction == nil && r.PRClosedAction == nil &&
		r.ManagedDestinationInstallationID == "" && r.ManagedDestinationConversationID == "" &&
		r.ExpectedMCPSelectionRevision == nil && r.PersonalCredentialBindings == nil
}

func initialRunHistoryPolicyActor(ctx context.Context, limit int) string {
	if actor, ok := authn.IdentityFromContext(ctx); limit != 0 && ok && !actor.Synthetic {
		return actor.UserID
	}
	return ""
}

func checkRunHistoryPolicy(policy runHistoryPolicy, expected int64) error {
	if policy.Revision != expected {
		return &runHistoryPolicyConflict{policy: policy}
	}
	return nil
}

// The caller holds the automation writer lock through the surrounding commit.
func writeRunHistoryPolicy(ctx context.Context, tx *sqlx.Tx, id string, req *UpdateAutomationRequest) error {
	if err := validateRunHistoryUpdate(req.RunHistoryLimit, req.ExpectedRunHistoryPolicyRevision); err != nil {
		return err
	}
	var policy runHistoryPolicy
	if err := tx.GetContext(ctx, &policy, tx.Rebind(`SELECT run_history_limit, run_history_policy_revision FROM automations WHERE id = ?`), id); err != nil {
		return err
	}
	if err := checkRunHistoryPolicy(policy, *req.ExpectedRunHistoryPolicyRevision); err != nil {
		return err
	}
	if *req.RunHistoryLimit == policy.Limit {
		return nil
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE automations SET run_history_limit = ?, run_history_policy_actor_id = ?,
		run_history_policy_revision = run_history_policy_revision + 1 WHERE id = ?`),
		*req.RunHistoryLimit, initialRunHistoryPolicyActor(ctx, *req.RunHistoryLimit), id)
	return err
}

func (s *Store) updateRunHistoryPolicy(ctx context.Context, id string, req *UpdateAutomationRequest) (*Automation, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := lockCredentialAutomation(ctx, tx, id); err != nil {
		return nil, err
	}
	if err := writeRunHistoryPolicy(ctx, tx, id, req); err != nil {
		return nil, err
	}
	var a Automation
	if err := tx.GetContext(ctx, &a, tx.Rebind(`SELECT `+automationColumns+` FROM automations WHERE id = ?`), id); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.hydrateAutomation(ctx, &a)
}

type retentionPreflightResult struct {
	Status string `json:"status"`
	runHistoryPolicy
}

func (s *Service) retentionPreflight(ctx context.Context, id string, limit int, expected int64) (retentionPreflightResult, error) {
	if err := validateRunHistoryUpdate(&limit, &expected); err != nil {
		return retentionPreflightResult{}, err
	}
	var row struct {
		WorkspaceID string
		runHistoryPolicy
	}
	writer := s.store.db
	err := writer.QueryRowxContext(ctx, writer.Rebind(`SELECT workspace_id, run_history_limit, run_history_policy_revision
		FROM automations WHERE id = ?`), id).Scan(&row.WorkspaceID, &row.Limit, &row.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		return retentionPreflightResult{}, ErrAutomationNotFound
	}
	if err != nil {
		return retentionPreflightResult{}, err
	}
	if err := s.authorizeWs(ctx, row.WorkspaceID); err != nil {
		return retentionPreflightResult{}, ErrAutomationNotFound
	}
	status := "ok"
	if checkRunHistoryPolicy(row.runHistoryPolicy, expected) != nil {
		status = "stale"
	}
	return retentionPreflightResult{Status: status, runHistoryPolicy: row.runHistoryPolicy}, nil
}

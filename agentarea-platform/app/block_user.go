package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	governanceapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
)

// runBlockUser shuts a person out: sign-in, sessions, API keys and OAuth
// grants, with a row in the audit trail of their personal workspace. Each step
// is tried whatever the others did, and running it again is safe.
func (b *Build) runBlockUser(ctx context.Context, args []string) error {
	usage := fmt.Errorf("%w: block-user <user id> --reason <why>", ErrUsage)
	fs := flag.NewFlagSet("block-user", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	reason := fs.String("reason", "", "why, for the audit trail")
	if len(args) == 0 {
		return usage
	}
	id, err := uuid.Parse(args[0])
	if err != nil {
		return usage
	}
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() > 0 || strings.TrimSpace(*reason) == "" {
		return usage
	}
	return b.runParts(ctx, "block-user", parts{job: func(ctx context.Context, m *moduleSet) error {
		return b.blockUser(ctx, m, id.String(), *reason)
	}})
}

func (b *Build) blockUser(ctx context.Context, m *moduleSet, userID, reason string) error {
	keys, blockErr := m.identity.BlockUser(ctx, userID)
	grantsErr := m.connections.RevokeUserGrants(ctx, userID)
	failed := errors.Join(blockErr, grantsErr)
	outcome := "blocked"
	if failed != nil {
		outcome = "incomplete: " + failed.Error()
	}
	auditErr := m.auditOperator(ctx, userID, "account.block", map[string]any{"reason": reason, "api_keys_off": keys, "outcome": outcome})
	_, _ = fmt.Fprintf(b.stdout, "%s: %s; %d API keys turned off\n", userID, outcome, keys)
	return errors.Join(failed, auditErr)
}

// auditOperator records what an operator did to userID from the command line.
func (m *moduleSet) auditOperator(ctx context.Context, userID, action string, meta map[string]any) error {
	ws, err := scope.NewWorkspace(userID, "")
	if err != nil {
		return err
	}
	return m.governance.RecordAudit(ctx, ws, governanceapi.AuditRecord{EventID: uuid.NewString(), Action: action,
		ResourceType: "user", ResourceID: userID, ActorType: "operator", ActorID: "operator", Metadata: meta})
}

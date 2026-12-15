package workflows

import "testing"

func TestEntitlementMessagePlanRequired(t *testing.T) {
	msg, ok := entitlementMessage("plan_required")
	if !ok || msg != "This workspace has no active plan. Choose a plan in Billing to run agents." {
		t.Fatalf("plan_required = %q, %v", msg, ok)
	}
}

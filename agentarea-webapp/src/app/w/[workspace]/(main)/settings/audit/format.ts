/** What a verb did, as a colour: made, changed, took away, or waits on someone. */
const VERB_TONES: Record<string, string> = {
  create: "hsl(var(--status-success))",
  invite: "hsl(var(--status-success))",
  grant: "hsl(var(--status-success))",
  allowed: "hsl(var(--status-success))",
  approved: "hsl(var(--status-success))",
  update: "hsl(var(--status-info))",
  rotate: "hsl(var(--status-info))",
  signing_secret_rotate: "hsl(var(--status-info))", // pragma: allowlist secret
  set_enabled: "hsl(var(--status-info))",
  delete: "hsl(var(--status-danger))",
  remove: "hsl(var(--status-danger))",
  revoke: "hsl(var(--status-danger))",
  invitation_revoke: "hsl(var(--status-danger))",
  denied: "hsl(var(--status-danger))",
  approval_required: "hsl(var(--status-attention))",
};

/** The last segment of an action: `secret.rotate` → `rotate`. */
export function auditVerb(action: string): string {
  return action.split(".").pop() || "";
}

/** The colour of an action's verb; anything unlisted stays neutral. */
export function auditVerbTone(action: string): string | undefined {
  return VERB_TONES[auditVerb(action)];
}

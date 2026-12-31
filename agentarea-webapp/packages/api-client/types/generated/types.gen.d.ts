export type ClientOptions = {
    baseUrl: `${string}://${string}` | (string & {});
};
/**
 * A2UIActionPayload
 *
 * Validated A2UI action payload from the frontend.
 */
export type A2UiActionPayload = {
    /**
     * Context
     */
    context?: {
        [key: string]: unknown;
    };
    /**
     * Name
     */
    name: string;
    /**
     * Source Component Id
     */
    source_component_id?: string;
    /**
     * Surface Id
     */
    surface_id: string;
};
/**
 * APIKeyCreateRequest
 */
export type ApiKeyCreateRequest = {
    /**
     * Agent Id
     *
     * Bind the key to one agent of this workspace: it then reaches only that agent over A2A, nothing else. The key to hand to a caller outside the workspace.
     */
    agent_id?: string | null;
    /**
     * Expires In Days
     *
     * Optional expiry in days (omit for non-expiring)
     */
    expires_in_days?: number | null;
    /**
     * Models Only
     *
     * Reach only the workspace's models at /v1/workspaces/{workspace}/llm, nothing else: the key to put in an app. Not together with agent_id.
     */
    models_only?: boolean;
    /**
     * Name
     *
     * Human-friendly label for this API key
     */
    name: string;
};
/**
 * APIKeyCreateResponse
 *
 * Extends APIKeyResponse with the raw token — shown ONCE at creation.
 */
export type ApiKeyCreateResponse = {
    /**
     * Access Count
     */
    access_count: number;
    /**
     * Agent Id
     *
     * The one agent the key reaches over A2A; None for a workspace key
     */
    agent_id?: string | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Expires At
     */
    expires_at: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Is Active
     */
    is_active: boolean;
    /**
     * Last Accessed At
     */
    last_accessed_at: string | null;
    /**
     * Models Only
     *
     * Whether the key reaches only the workspace's models
     */
    models_only: boolean;
    /**
     * Name
     */
    name: string;
    /**
     * Token
     *
     * Raw token value — copy it now, it won't be shown again
     */
    token: string;
    /**
     * Token Prefix
     */
    token_prefix: string;
};
/**
 * APIKeyResponse
 */
export type ApiKeyResponse = {
    /**
     * Access Count
     */
    access_count: number;
    /**
     * Agent Id
     *
     * The one agent the key reaches over A2A; None for a workspace key
     */
    agent_id?: string | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Expires At
     */
    expires_at: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Is Active
     */
    is_active: boolean;
    /**
     * Last Accessed At
     */
    last_accessed_at: string | null;
    /**
     * Models Only
     *
     * Whether the key reaches only the workspace's models
     */
    models_only: boolean;
    /**
     * Name
     */
    name: string;
    /**
     * Token Prefix
     */
    token_prefix: string;
};
/**
 * AcceptInvitationBody
 */
export type AcceptInvitationBody = {
    /**
     * Token
     */
    token: string;
};
/**
 * AcceptInvitationResponse
 */
export type AcceptInvitationResponse = {
    /**
     * Invitation Id
     */
    invitation_id: string;
    /**
     * User Id
     */
    user_id: string;
    /**
     * Workspace Id
     */
    workspace_id: string;
};
/**
 * AddSkillRequest
 */
export type AddSkillRequest = {
    /**
     * Skill Id
     */
    skill_id: string;
};
/**
 * AgentCardLookup
 */
export type AgentCardLookup = {
    /**
     * Url
     *
     * The agent's address, or the URL of its agent card
     */
    url: string;
};
/**
 * AgentCardSkill
 */
export type AgentCardSkill = {
    /**
     * Description
     */
    description: string;
    /**
     * Name
     */
    name: string;
};
/**
 * AgentCardSummary
 */
export type AgentCardSummary = {
    /**
     * Address
     *
     * The agent's address, the form a delegate stores
     */
    address: string;
    /**
     * Description
     */
    description: string;
    /**
     * Name
     */
    name: string;
    /**
     * Skills
     */
    skills: Array<AgentCardSkill>;
};
/**
 * AgentClientSummary
 */
export type AgentClientSummary = {
    /**
     * Default Model
     */
    default_model: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Kind
     */
    kind: string;
    /**
     * Name
     */
    name: string;
    /**
     * Online
     */
    online: boolean;
};
/**
 * AgentCreateRequest
 *
 * ``AgentCreate`` plus the triggers created with the agent.
 */
export type AgentCreateRequest = {
    /**
     * A2Ui Enabled
     *
     * Expose this agent over the A2UI protocol.
     */
    a2ui_enabled?: boolean | null;
    /**
     * Agent Type
     *
     * DEPRECATED — stored and echoed back, but the runtime never reads it, so every agent behaves as 'stateless' regardless of this value. Conversation history does not currently survive across runs. Do not branch on this field.
     *
     * @deprecated
     */
    agent_type?: 'stateless' | 'stateful';
    /**
     * Check the agent's final answer for leaks (other scripts, tool names, codes, JSON, stack traces) and have the model rewrite it once before the person sees it. Null leaves it off. A governance safety rule that sets answer_check overrides this setting.
     */
    answer_check?: AnswerCheckPolicy | null;
    /**
     * Client Id
     *
     * A Codex or Claude Code client of this workspace whose runner runs the agent's tasks on the CLI's subscription; null runs them on the platform's own loop and model.
     */
    client_id?: string | null;
    /**
     * Description
     *
     * Short summary of what the agent does.
     */
    description?: string;
    /**
     * Instruction
     *
     * System prompt / behavioural instructions for the agent.
     */
    instruction?: string;
    /**
     * Model Id
     *
     * UUID of a model instance in this workspace (see GET /v1/model-instances). Null means no model is bound yet and the agent cannot be run.
     */
    model_id?: string | null;
    /**
     * Name
     *
     * Human-readable agent name (unique per workspace).
     */
    name: string;
    /**
     * Planning
     *
     * Enable explicit planning step before execution.
     */
    planning?: boolean | null;
    /**
     * Reasoning Effort
     *
     * A reasoning level the model takes, e.g. low or high; the catalog lists each model's levels. Unset keeps the model's default. Not together with reasoning_max_tokens.
     */
    reasoning_effort?: string | null;
    /**
     * Reasoning Max Tokens
     *
     * A token budget for the model's reasoning, a positive integer. Unset keeps the model's default. Not together with reasoning_effort.
     */
    reasoning_max_tokens?: number | null;
    /**
     * Skill Ids
     *
     * UUIDs of skills to attach to the agent.
     */
    skill_ids?: Array<string> | null;
    /**
     * Tools
     *
     * Tools attached to the agent (code/connection/agent). Required: pass [] for an agent with no tools. Built-in toolsets and their groups are listed by GET /v1/agents/tools.
     */
    tools: Array<CodeToolConfig | AgentToolConfig | ConnectionToolConfig | TaskToolConfig>;
    /**
     * Triggers
     *
     * Triggers that start the agent: cron schedules, or stream triggers on a stream whose sources are webhooks and polled providers. Created with the agent; if any cannot be created, neither the agent nor any trigger is kept.
     */
    triggers?: Array<TriggerSpec>;
};
/**
 * AgentOverviewResponse
 */
export type AgentOverviewResponse = {
    /**
     * Cost Mtd Usd
     */
    cost_mtd_usd: string;
    /**
     * Cost Today Usd
     */
    cost_today_usd: string;
    /**
     * Daily Spend
     */
    daily_spend: Array<DailySpendPoint>;
    /**
     * Daily Tasks
     */
    daily_tasks: Array<DailyTaskCounts>;
    /**
     * Last Activity At
     */
    last_activity_at: string | null;
    /**
     * Tasks Done Today
     */
    tasks_done_today: number;
    /**
     * Tasks Failed Today
     */
    tasks_failed_today: number;
    /**
     * Upcoming
     */
    upcoming: Array<UpcomingItem>;
};
/**
 * AgentPresetResponse
 *
 * A starting point for a new agent: applying it fills the create form.
 */
export type AgentPresetResponse = {
    /**
     * Description
     */
    description?: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Instruction
     */
    instruction?: string;
    /**
     * Name
     */
    name: string;
    /**
     * Preferred Models
     */
    preferred_models?: Array<string>;
    /**
     * Skills
     */
    skills: Array<PresetSkillResponse>;
    /**
     * Tools
     */
    tools: Array<CodeToolConfig | AgentToolConfig | ConnectionToolConfig | TaskToolConfig>;
    /**
     * Triggers
     */
    triggers: Array<TriggerSpec>;
    /**
     * Unavailable Skills
     */
    unavailable_skills?: Array<string>;
};
/**
 * AgentResponse
 */
export type AgentResponse = {
    /**
     * A2A Url
     */
    a2a_url?: string | null;
    /**
     * A2Ui Enabled
     */
    a2ui_enabled?: boolean | null;
    /**
     * Agent Type
     */
    agent_type?: string;
    answer_check?: AnswerCheckPolicy | null;
    /**
     * Can Invoke
     *
     * Whether the caller may run the agent.
     */
    can_invoke?: boolean;
    client?: AgentClientSummary | null;
    /**
     * Client Id
     */
    client_id?: string | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Instruction
     */
    instruction?: string | null;
    /**
     * Is Catalog
     */
    is_catalog?: boolean;
    /**
     * Is Platform
     *
     * The workspace's built-in AgentArea agent: it answers a chat that names no agent and is never archived.
     */
    is_platform?: boolean;
    /**
     * Model Id
     */
    model_id?: string | null;
    /**
     * Name
     */
    name: string;
    /**
     * Planning
     */
    planning?: boolean | null;
    /**
     * Reasoning Effort
     */
    reasoning_effort?: string | null;
    /**
     * Reasoning Max Tokens
     */
    reasoning_max_tokens?: number | null;
    /**
     * Registry Item Id
     */
    registry_item_id?: string | null;
    /**
     * Skills
     */
    skills?: Array<{
        [key: string]: unknown;
    }> | null;
    /**
     * Slug
     */
    slug: string;
    /**
     * Status
     */
    status: string;
    /**
     * Tools
     */
    tools?: Array<CodeToolConfig | AgentToolConfig | ConnectionToolConfig | TaskToolConfig> | null;
    /**
     * Update Available
     */
    update_available?: boolean;
    /**
     * Bundle
     *
     * Name of the bundle install that manages the agent; such an agent is changed in the bundle and redeployed.
     */
    bundle?: string | null;
};
/**
 * AgentSpend
 */
export type AgentSpend = {
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * Agent Name
     */
    agent_name?: string | null;
    /**
     * Usd
     */
    usd: string;
};
/**
 * AgentToolConfig
 */
export type AgentToolConfig = {
    /**
     * Name
     */
    name: string;
    settings?: AgentToolSettings | null;
    /**
     * Type
     */
    type?: 'agent';
};
/**
 * AgentToolSettings
 *
 * Settings for an agent-to-agent (delegation) tool.
 *
 * ``a2a_url`` selects the *remote* transport binding; absent → same-platform
 * direct delegation. Lives here only — A2A is a per-edge binding, not a
 * property every tool type carries.
 */
export type AgentToolSettings = {
    /**
     * A2A Url
     */
    a2a_url?: string | null;
    /**
     * Agent Id
     */
    agent_id?: string | null;
    /**
     * Auth Secret Name
     *
     * Workspace secret holding the bearer token sent to ``a2a_url``.
     */
    auth_secret_name?: string | null;
    /**
     * Description Override
     */
    description_override?: string | null;
    /**
     * Requires User Confirmation
     */
    requires_user_confirmation?: boolean | null;
};
/**
 * AgentUpdate
 *
 * Patch payload for an agent. All fields optional — unset = unchanged.
 */
export type AgentUpdate = {
    /**
     * A2Ui Enabled
     */
    a2ui_enabled?: boolean | null;
    /**
     * Agent Type
     */
    agent_type?: 'stateless' | 'stateful';
    answer_check?: AnswerCheckPolicy | null;
    /**
     * Capabilities
     */
    capabilities?: Array<string> | null;
    /**
     * Client Id
     *
     * A Codex or Claude Code client of this workspace whose runner runs the agent's tasks on the CLI's subscription; null runs them on the platform's own loop and model.
     */
    client_id?: string | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Instruction
     */
    instruction?: string | null;
    /**
     * Model Id
     */
    model_id?: string | null;
    /**
     * Name
     */
    name?: string;
    /**
     * Planning
     */
    planning?: boolean | null;
    /**
     * Reasoning Effort
     *
     * A reasoning level the model takes, e.g. low or high; the catalog lists each model's levels. Unset keeps the model's default. Not together with reasoning_max_tokens.
     */
    reasoning_effort?: string | null;
    /**
     * Reasoning Max Tokens
     *
     * A token budget for the model's reasoning, a positive integer. Unset keeps the model's default. Not together with reasoning_effort.
     */
    reasoning_max_tokens?: number | null;
    /**
     * Skill Ids
     */
    skill_ids?: Array<string> | null;
    /**
     * Tools
     */
    tools?: Array<CodeToolConfig | AgentToolConfig | ConnectionToolConfig | TaskToolConfig> | null;
};
/**
 * AgentVersionSummary
 *
 * One saved version of an agent, without its state.
 */
export type AgentVersionSummary = {
    /**
     * Number
     */
    number: number;
    /**
     * Current
     */
    current: boolean;
    /**
     * Origin
     *
     * What made the version: a save, a new version of an attached skill, a restore, or the start of version history (migration).
     */
    origin: 'create' | 'edit' | 'skill' | 'restore' | 'migration';
    /**
     * Changes
     *
     * What differs from the version before.
     */
    changes: Array<'instruction' | 'model' | 'reasoning' | 'tools' | 'approvals' | 'skills' | 'behaviour'>;
    /**
     * Restored From
     */
    restored_from?: number | null;
    /**
     * Created By
     */
    created_by: string;
    /**
     * Acting Agent Id
     *
     * The agent that made the change on the user's behalf.
     */
    acting_agent_id?: string | null;
    /**
     * Created At
     */
    created_at: string;
};
/**
 * AgentVersionSkill
 *
 * A skill an agent version had, and which version of the skill.
 */
export type AgentVersionSkill = {
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
    /**
     * Version Id
     */
    version_id?: string | null;
};
/**
 * AgentVersionMissing
 *
 * Something a version used that the workspace no longer has.
 */
export type AgentVersionMissing = {
    /**
     * Kind
     */
    kind: 'model' | 'client' | 'connection' | 'agent' | 'tool' | 'skill' | 'task';
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
};
/**
 * AgentVersionDetail
 *
 * A version with everything a run on it acted on.
 */
export type AgentVersionDetail = {
    /**
     * Number
     */
    number: number;
    /**
     * Current
     */
    current: boolean;
    /**
     * Origin
     *
     * What made the version: a save, a new version of an attached skill, a restore, or the start of version history (migration).
     */
    origin: 'create' | 'edit' | 'skill' | 'restore' | 'migration';
    /**
     * Changes
     *
     * What differs from the version before.
     */
    changes: Array<'instruction' | 'model' | 'reasoning' | 'tools' | 'approvals' | 'skills' | 'behaviour'>;
    /**
     * Restored From
     */
    restored_from?: number | null;
    /**
     * Created By
     */
    created_by: string;
    /**
     * Acting Agent Id
     *
     * The agent that made the change on the user's behalf.
     */
    acting_agent_id?: string | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Instruction
     */
    instruction?: string | null;
    /**
     * Model Id
     */
    model_id?: string | null;
    /**
     * Client Id
     */
    client_id?: string | null;
    /**
     * Agent Type
     */
    agent_type: string;
    /**
     * Planning
     */
    planning: boolean;
    /**
     * A2Ui Enabled
     */
    a2ui_enabled: boolean;
    /**
     * Reasoning Effort
     */
    reasoning_effort?: string | null;
    /**
     * Reasoning Max Tokens
     */
    reasoning_max_tokens?: number | null;
    answer_check?: AnswerCheckPolicy | null;
    /**
     * Tools
     */
    tools: Array<CodeToolConfig | AgentToolConfig | ConnectionToolConfig | TaskToolConfig>;
    /**
     * Skills
     */
    skills: Array<AgentVersionSkill>;
    /**
     * Missing
     */
    missing: Array<AgentVersionMissing>;
};
/**
 * AnalyticsResponse
 */
export type AnalyticsResponse = {
    /**
     * Collector Url
     */
    collector_url: string | null;
    /**
     * Edition
     */
    edition: string | null;
    /**
     * Enabled
     */
    enabled: boolean;
    /**
     * Install Id
     */
    install_id: string | null;
};
/**
 * AnalyzeRequest
 *
 * Analyze a bundle into an import preview.
 *
 * Provide exactly one of ``source`` (pasted text), ``source_url`` (a URL the
 * server fetches behind the SSRF guard), ``files`` (an agent folder) or
 * ``bundle`` (a canonical bundle, e.g. one edited after an earlier analyze).
 * ``source_url`` is what a landing-page deep-link (`/bundles/import?src=<url>`)
 * uses for one-click installs; ``files`` is what ``agentarea deploy`` sends.
 */
export type AnalyzeRequest = {
    /**
     * A canonical bundle, as an earlier analyze returned it.
     */
    bundle?: BundleInput | null;
    /**
     * Files
     *
     * A bundle folder: relative POSIX path -> UTF-8 file text, rooted at agentarea.yaml. 5MB total.
     */
    files?: {
        [key: string]: string;
    } | null;
    /**
     * Into
     *
     * The install to update: its id, or the name of exactly one install. Without it the bundle's name must be free in the workspace, else the plan blocks with code bundle_exists.
     */
    into?: string | null;
    /**
     * Where the folder came from; informational.
     */
    origin?: BundleOrigin | null;
    /**
     * Setup Values
     *
     * Setup values the install will be given, so a redeploy plan shows what a changed value updates. The plan_digest holds only for these values.
     */
    setup_values?: {
        [key: string]: unknown;
    };
    /**
     * Source
     *
     * Raw bundle source text (YAML or JSON).
     */
    source?: string | null;
    /**
     * Source Url
     *
     * URL to fetch raw bundle source from (YAML or JSON).
     */
    source_url?: string | null;
};
/**
 * AnswerCheckPolicy
 *
 * Check an agent's final answer and have the model rewrite it once if it leaks.
 *
 * Leaks: CJK characters, tool names and snake_case codes, stack traces, raw
 * JSON, and (for ``language: ru``) lowercase English words in a Russian answer.
 */
export type AnswerCheckPolicy = {
    /**
     * Enabled
     */
    enabled?: boolean;
    /**
     * Language
     */
    language?: string | null;
    /**
     * Rewrite Instruction
     */
    rewrite_instruction?: string | null;
};
/**
 * ApprovalDecision
 *
 * One answered approval request, as the audit trail recorded the answer.
 */
export type ApprovalDecision = {
    /**
     * Agent Id
     */
    agent_id?: string | null;
    /**
     * Agent Name
     */
    agent_name?: string | null;
    /**
     * Approved
     */
    approved?: boolean | null;
    /**
     * Comment
     */
    comment?: string | null;
    /**
     * Decided At
     */
    decided_at: string;
    /**
     * Decided By
     */
    decided_by?: string | null;
    /**
     * Escalation Id
     */
    escalation_id: string;
    /**
     * Task Description
     */
    task_description?: string | null;
    /**
     * Task Id
     */
    task_id: string;
    /**
     * Tool Name
     */
    tool_name?: string | null;
};
/**
 * ApprovalDecisionsResponse
 */
export type ApprovalDecisionsResponse = {
    /**
     * Items
     */
    items: Array<ApprovalDecision>;
    /**
     * Page
     */
    page: number;
    /**
     * Page Size
     */
    page_size: number;
    /**
     * Total
     */
    total: number;
};
/**
 * ApprovalPolicy
 *
 * Human approval and escalation requirements.
 */
export type ApprovalPolicy = {
    /**
     * Approvers
     */
    approvers?: Array<string>;
    /**
     * Approvers By Tool
     */
    approvers_by_tool?: {
        [key: string]: Array<string>;
    };
    /**
     * Escalation Rules
     */
    escalation_rules?: Array<string>;
    /**
     * Requires Human Approval
     */
    requires_human_approval?: boolean | null;
};
/**
 * ArchivedFileResponse
 */
export type ArchivedFileResponse = {
    /**
     * Archived Path
     */
    archived_path: string;
    /**
     * Path
     */
    path: string;
};
/**
 * ArtifactEventResponse
 */
export type ArtifactEventResponse = {
    /**
     * Action
     */
    action: string;
    /**
     * Actor Type
     */
    actor_type: string;
    /**
     * Agent Id
     */
    agent_id?: string | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Created By
     */
    created_by: string;
    /**
     * Previous Path
     *
     * The archived version this change replaced; POST /files/restore/{path} brings it back.
     */
    previous_path?: string | null;
    /**
     * Reason
     *
     * Why the file changed, when whoever changed it said so.
     */
    reason?: string | null;
    /**
     * Task Id
     */
    task_id?: string | null;
};
/**
 * ArtifactHistoryResponse
 */
export type ArtifactHistoryResponse = {
    /**
     * Events
     */
    events: Array<ArtifactEventResponse>;
    /**
     * Path
     */
    path: string;
};
/**
 * AssociationBody
 */
export type AssociationBody = {
    /**
     * Id
     */
    id: string;
};
/**
 * AuditEventResponse
 *
 * Audit event response schema.
 */
export type AuditEventResponse = {
    /**
     * Action
     */
    action: string;
    /**
     * Actor Id
     */
    actor_id: string;
    /**
     * Actor Type
     */
    actor_type: string;
    /**
     * Changes
     */
    changes: Array<{
        [key: string]: unknown;
    }> | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Event Metadata
     */
    event_metadata: {
        [key: string]: unknown;
    };
    /**
     * Id
     */
    id: string;
    /**
     * Request Id
     */
    request_id: string | null;
    /**
     * Resource Id
     */
    resource_id: string | null;
    /**
     * Resource Type
     */
    resource_type: string;
    /**
     * Source Ip
     */
    source_ip: string | null;
    /**
     * User Agent
     */
    user_agent: string | null;
    /**
     * Workspace Id
     */
    workspace_id: string;
};
/**
 * AuditLogListResponse
 *
 * Paginated audit log response.
 */
export type AuditLogListResponse = {
    /**
     * Events
     */
    events: Array<AuditEventResponse>;
    /**
     * Next Cursor
     */
    next_cursor: string | null;
};
/**
 * BalanceResponse
 */
export type BalanceResponse = {
    /**
     * Amount
     */
    amount: string | null;
    /**
     * Currency
     */
    currency: string;
    /**
     * Exhausted
     */
    exhausted: boolean;
    /**
     * Money given each month that pays for compute only; null when the payer gets none.
     */
    free_compute?: FreeComputeResponse | null;
    /**
     * Locked
     */
    locked: boolean;
    /**
     * Runway Days
     */
    runway_days?: string | null;
    /**
     * Spend Per Day
     */
    spend_per_day?: string | null;
    /**
     * Viewer Is Payer
     */
    viewer_is_payer: boolean;
};
/**
 * BlockedTaskBlocker
 */
export type BlockedTaskBlocker = {
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * Agent Name
     */
    agent_name?: string | null;
    /**
     * Description
     */
    description: string;
    /**
     * Error
     */
    error: string | null;
    /**
     * Occurred At
     */
    occurred_at: string;
    /**
     * Task Id
     */
    task_id: string;
};
/**
 * Blockers
 */
export type Blockers = {
    /**
     * Awaiting Continuation
     */
    awaiting_continuation: Array<HitlBlocker>;
    /**
     * Blocked 24H
     */
    blocked_24h: Array<BlockedTaskBlocker>;
    /**
     * Failed 24H
     */
    failed_24h: Array<FailedTaskBlocker>;
    /**
     * Hitl
     */
    hitl: Array<HitlBlocker>;
    /**
     * Wallet Exhausted
     */
    wallet_exhausted: Array<WalletExhaustedBlocker>;
};
/**
 * Body_upload_skill_v1_skills_upload_post
 */
export type BodyUploadSkillV1SkillsUploadPost = {
    /**
     * File
     *
     * ZIP file containing the skill package
     */
    file: Blob | File;
};
/**
 * Body_upload_workspace_logo_v1_logo_put
 */
export type BodyUploadWorkspaceLogoV1LogoPut = {
    /**
     * File
     *
     * PNG, JPEG or WebP image, at most 1 MB
     */
    file: Blob | File;
};
/**
 * BrokenConnection
 */
export type BrokenConnection = {
    /**
     * At
     */
    at: string | null;
    /**
     * Error
     */
    error: string | null;
    /**
     * Instance Id
     */
    instance_id: string;
    /**
     * Name
     */
    name: string;
    /**
     * Reason
     */
    reason: 'verification_failed' | 'last_call_failed';
};
/**
 * BrokenTrigger
 */
export type BrokenTrigger = {
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * Agent Name
     */
    agent_name?: string | null;
    /**
     * Consecutive Failures
     */
    consecutive_failures: number;
    /**
     * Failure Threshold
     */
    failure_threshold: number;
    /**
     * Last Execution At
     */
    last_execution_at: string | null;
    /**
     * Name
     */
    name: string;
    /**
     * Reason
     */
    reason: 'failing' | 'stopped_after_failures' | 'needs_owner';
    /**
     * Trigger Id
     */
    trigger_id: string;
};
/**
 * BudgetPeriod
 *
 * Budget reset period.
 */
export type BudgetPeriod = 'execution' | 'daily' | 'monthly';
/**
 * BudgetPolicy
 *
 * Budget-related ceilings.
 *
 * ``monthly_spend_cap_usd`` caps the whole workspace's spend in a calendar
 * month; ``agent_monthly_spend_cap_usd`` caps the spend of the run's agent
 * alone, summed over all its runs in the month. ``spend_caps`` are the caps
 * narrowed to model or tool spend, a client, a connection or one of its tools,
 * per month or per run; every one applies.
 */
export type BudgetPolicyInput = {
    /**
     * Agent Monthly Spend Cap Usd
     */
    agent_monthly_spend_cap_usd?: number | string | null;
    /**
     * Monthly Spend Cap Usd
     */
    monthly_spend_cap_usd?: number | string | null;
    /**
     * Run Budget Usd
     */
    run_budget_usd?: number | string | null;
    /**
     * Service Budget Usd
     */
    service_budget_usd?: number | string | null;
    /**
     * Spend Caps
     */
    spend_caps?: Array<ScopedSpendCapInput> | null;
};
/**
 * BudgetPolicy
 *
 * Budget-related ceilings.
 *
 * ``monthly_spend_cap_usd`` caps the whole workspace's spend in a calendar
 * month; ``agent_monthly_spend_cap_usd`` caps the spend of the run's agent
 * alone, summed over all its runs in the month. ``spend_caps`` are the caps
 * narrowed to model or tool spend, a client, a connection or one of its tools,
 * per month or per run; every one applies.
 */
export type BudgetPolicyOutput = {
    /**
     * Agent Monthly Spend Cap Usd
     */
    agent_monthly_spend_cap_usd?: string | null;
    /**
     * Monthly Spend Cap Usd
     */
    monthly_spend_cap_usd?: string | null;
    /**
     * Run Budget Usd
     */
    run_budget_usd?: string | null;
    /**
     * Service Budget Usd
     */
    service_budget_usd?: string | null;
    /**
     * Spend Caps
     */
    spend_caps?: Array<ScopedSpendCapOutput> | null;
};
/**
 * Bundle
 *
 * The canonical, fully-inlined package object.
 */
export type BundleInput = {
    /**
     * Agents
     */
    agents?: Array<BundleAgent>;
    /**
     * Apps
     */
    apps?: Array<BundleApp>;
    /**
     * Automations
     */
    automations?: Array<BundleAutomation>;
    /**
     * Channels
     */
    channels?: Array<BundleChannel>;
    /**
     * Connections
     *
     * The bundle's connections, MCP servers and API connections alike; each entry's kind says which, and the rest of it is that kind's fields.
     */
    connections?: Array<BundleMcp | BundleOpenApi>;
    /**
     * Data
     */
    data?: Array<BundleFile>;
    /**
     * Description
     */
    description?: string;
    /**
     * Display Name
     */
    display_name?: string | null;
    metadata?: BundleMetadata;
    /**
     * Name
     *
     * Stable package identifier (idempotency key).
     */
    name: string;
    /**
     * Policies
     */
    policies?: Array<BundlePolicyInput>;
    /**
     * Projects
     */
    projects?: Array<BundleProject>;
    /**
     * Schema Version
     *
     * The bundle format: 2, whose MCP servers and API connections are one connections list.
     */
    schema_version?: string;
    /**
     * Setup
     */
    setup?: Array<SetupField>;
    /**
     * Skills
     */
    skills?: Array<BundleSkill>;
    /**
     * Streams
     */
    streams?: Array<BundleStream>;
    /**
     * Tasks
     */
    tasks?: Array<BundleTask>;
};
/**
 * Bundle
 *
 * The canonical, fully-inlined package object.
 */
export type BundleOutput = {
    /**
     * Agents
     */
    agents?: Array<BundleAgent>;
    /**
     * Apps
     */
    apps?: Array<BundleApp>;
    /**
     * Automations
     */
    automations?: Array<BundleAutomation>;
    /**
     * Channels
     */
    channels?: Array<BundleChannel>;
    /**
     * Connections
     *
     * The bundle's connections, MCP servers and API connections alike; each entry's kind says which, and the rest of it is that kind's fields.
     */
    connections?: Array<BundleMcp | BundleOpenApi>;
    /**
     * Data
     */
    data?: Array<BundleFile>;
    /**
     * Description
     */
    description?: string;
    /**
     * Display Name
     */
    display_name?: string | null;
    metadata?: BundleMetadata;
    /**
     * Name
     *
     * Stable package identifier (idempotency key).
     */
    name: string;
    /**
     * Policies
     */
    policies?: Array<BundlePolicy>;
    /**
     * Projects
     */
    projects?: Array<BundleProject>;
    /**
     * Schema Version
     *
     * The bundle format: 2, whose MCP servers and API connections are one connections list.
     */
    schema_version?: string;
    /**
     * Setup
     */
    setup?: Array<SetupField>;
    /**
     * Skills
     */
    skills?: Array<BundleSkill>;
    /**
     * Streams
     */
    streams?: Array<BundleStream>;
    /**
     * Tasks
     */
    tasks?: Array<BundleTask>;
};
/**
 * BundleAgent
 *
 * An agent to create for the package.
 */
export type BundleAgent = {
    /**
     * Client
     *
     * The id of a Codex or Claude Code client of the workspace whose runner runs the agent's tasks, or a ${setup.x} reference to one. Unset runs them on the platform.
     */
    client?: string | null;
    /**
     * Connections
     *
     * Keys of the bundle's connections the agent calls, of either kind.
     */
    connections?: Array<string>;
    /**
     * Delegates
     *
     * BundleAgent keys this agent may hand work to; each becomes a delegate tool.
     */
    delegates?: Array<string>;
    /**
     * Description
     */
    description?: string;
    /**
     * Instruction
     */
    instruction?: string;
    /**
     * Key
     */
    key: string;
    /**
     * Model
     */
    model?: string | null;
    /**
     * Name
     */
    name: string;
    /**
     * Reasoning Effort
     *
     * A reasoning level the model takes, e.g. low or high. Not with reasoning_max_tokens.
     */
    reasoning_effort?: string | null;
    /**
     * Reasoning Max Tokens
     *
     * A token budget for the model's reasoning. Not with reasoning_effort.
     */
    reasoning_max_tokens?: number | null;
    /**
     * Renamed From
     *
     * The key an earlier install of this bundle knew the object by; the redeploy updates that object in place under the new key.
     */
    renamed_from?: string | null;
    /**
     * Skills
     *
     * BundleSkill keys to attach.
     */
    skills?: Array<string>;
    /**
     * Toolsets
     *
     * Built-in toolsets to attach: a name, e.g. "agentarea/files", or a BundleToolset with the toolset's settings.
     */
    toolsets?: Array<string | BundleToolset>;
    /**
     * Tasks
     *
     * BundleTask keys this agent may run; each becomes a tool of its own.
     */
    tasks?: Array<string>;
};
/**
 * BundleApp
 *
 * An app to publish: pages over the bundle's connections, or a small table of its own.
 */
export type BundleApp = {
    /**
     * Files
     *
     * The app's files by name: app.yaml and its pages. A name in app.yaml's uses is a key of the bundle's connections, or agentarea for the workspace itself.
     */
    files: {
        [key: string]: string;
    };
    /**
     * Key
     */
    key: string;
    /**
     * Name
     */
    name: string;
};
/**
 * BundleAutomation
 *
 * A run of one of the package's agents: on a cron schedule, or on the events of a stream (`on`). Exactly one of `cron` and `on`, and either `task` or `agent` with `prompt`.
 *
 * Automations are imported disabled by default; the user enables them after
 * verifying connections, mirroring the Zapier/Make "connect then activate"
 * flow.
 */
export type BundleAutomation = {
    /**
     * Agent
     *
     * BundleAgent key to invoke; with task, the task's agent or left out.
     */
    agent?: string;
    /**
     * Cron
     *
     * 5- or 6-field cron expression.
     */
    cron?: string;
    /**
     * Enabled
     */
    enabled?: boolean;
    /**
     * Key
     */
    key: string;
    /**
     * Run on a stream's events instead of a cron schedule.
     */
    on?: BundleTriggerOn;
    /**
     * Parameters
     *
     * Parameters of the saved task's runs; with task only.
     */
    parameters?: {
        [key: string]: unknown;
    };
    /**
     * Prompt
     *
     * Task query passed to the agent on each run; left out with task.
     */
    prompt?: string;
    /**
     * Renamed From
     *
     * The key an earlier install of this bundle knew the object by; the redeploy updates that object in place under the new key.
     */
    renamed_from?: string | null;
    /**
     * Task
     *
     * The saved task it runs instead of asking agent a prompt: a task key of the bundle or the name of a workspace's saved task. Its agent is the task's; prompt stays empty.
     */
    task?: string | null;
    /**
     * Timezone
     */
    timezone?: string;
    /**
     * Type
     */
    type?: 'cron';
};
/**
 * BundleChannel
 *
 * An inbound webhook trigger bound to one of the package's agents.
 *
 * Telegram channels may require a bot token, which enters via ``bindings`` →
 * ``${setup.x}``; generic webhook triggers need no credential.
 */
export type BundleChannel = {
    /**
     * Agent
     *
     * BundleAgent key that handles inbound messages.
     */
    agent: string;
    /**
     * Bindings
     *
     * Maps a credential the channel needs to a ${setup.x} reference, e.g. {'bot_token': '${setup.telegram_bot_token}'}.
     */
    bindings?: {
        [key: string]: string;
    };
    /**
     * Enabled
     */
    enabled?: boolean;
    /**
     * Key
     */
    key: string;
    /**
     * Name
     *
     * Display name for the created channel trigger.
     */
    name: string;
    /**
     * Prompt
     *
     * Task query template used for each inbound message.
     */
    prompt?: string;
    /**
     * Renamed From
     *
     * The key an earlier install of this bundle knew the object by; the redeploy updates that object in place under the new key.
     */
    renamed_from?: string | null;
    /**
     * Type
     *
     * Webhook provider for the created trigger.
     */
    type?: 'telegram' | 'generic';
};
/**
 * BundleFile
 *
 * A file the first deploy leaves in the workspace; later deploys never write it.
 */
export type BundleFile = {
    /**
     * Content
     */
    content: string;
    /**
     * Path
     *
     * The file's path in the workspace.
     */
    path: string;
};
/**
 * BundleInstallRef
 *
 * The install of a bundle a plan updates.
 */
export type BundleInstallRef = {
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
    /**
     * Where the folder last deployed came from.
     */
    origin?: BundleOrigin | null;
    /**
     * Updated At
     */
    updated_at: string;
    /**
     * Updated By
     */
    updated_by?: string | null;
};
/**
 * BundleMcp
 *
 * An MCP server to provision for the package.
 */
export type BundleMcp = {
    /**
     * Bindings
     *
     * Maps an env var / header name the server needs to a ${setup.x} reference, e.g. {'GITHUB_TOKEN': '${setup.github_token}'}.
     */
    bindings?: {
        [key: string]: string;
    };
    /**
     * Catalog
     *
     * Id of a catalog MCP server, e.g. 'io.github.owner/server' or 'io.github.owner/server/command'. Set this or json_spec.
     */
    catalog?: string | null;
    /**
     * Context Secret
     *
     * URL MCPs only. A ${setup.x} reference to a secret setup field whose value becomes the instance's context_secret: the key AgentArea signs each tool call's context with. Write-only, like a header secret.
     */
    context_secret?: string | null;
    /**
     * Json Spec
     *
     * Native MCP runtime spec. Must include 'type' (command|docker|url).
     */
    json_spec?: {
        [key: string]: unknown;
    } | null;
    /**
     * Key
     *
     * In-package reference key (agents point at this).
     */
    key: string;
    /**
     * Kind
     *
     * The connection's kind: mcp for an MCP server, openapi for an API connection.
     */
    kind: 'mcp';
    /**
     * Name
     *
     * Instance display name created in the workspace.
     */
    name: string;
    /**
     * Renamed From
     *
     * The key an earlier install of this bundle knew the object by; the redeploy updates that object in place under the new key.
     */
    renamed_from?: string | null;
};
/**
 * BundleMetadata
 *
 * Marketplace presentation metadata (parity with plugin/app listings).
 */
export type BundleMetadata = {
    /**
     * Capabilities
     *
     * e.g. ["interactive", "write"].
     */
    capabilities?: Array<string>;
    /**
     * Category
     */
    category?: string | null;
    /**
     * Developer
     *
     * Publisher name.
     */
    developer?: string | null;
    /**
     * Icon
     *
     * Icon URL or asset reference.
     */
    icon?: string | null;
    /**
     * Privacy Url
     */
    privacy_url?: string | null;
    /**
     * Terms Url
     */
    terms_url?: string | null;
    /**
     * Website
     */
    website?: string | null;
};
/**
 * BundleOpenAPI
 *
 * An OpenAPI connection the bundle creates: its spec at spec_url or inline in spec (exactly one).
 */
export type BundleOpenApi = {
    /**
     * Base Url
     */
    base_url: string;
    /**
     * Description
     */
    description?: string;
    /**
     * Headers
     *
     * A secret header's value is ${secret.<name>} or ${setup.<key>}.
     */
    headers?: {
        [key: string]: string;
    };
    /**
     * Key
     */
    key: string;
    /**
     * Kind
     *
     * The connection's kind: mcp for an MCP server, openapi for an API connection.
     */
    kind: 'openapi';
    /**
     * Name
     */
    name: string;
    /**
     * Query
     *
     * Query parameters; one reading a secret is stored as a secret.
     */
    query?: {
        [key: string]: string;
    };
    /**
     * Renamed From
     *
     * The key an earlier install of this bundle knew the object by; the redeploy updates that object in place under the new key.
     */
    renamed_from?: string | null;
    /**
     * Spec
     *
     * The OpenAPI document inline.
     */
    spec?: {
        [key: string]: unknown;
    } | null;
    /**
     * Spec Url
     */
    spec_url?: string | null;
    /**
     * Variables
     *
     * Values of the base URL's {variables}.
     */
    variables?: {
        [key: string]: string;
    };
};
/**
 * BundleOrigin
 *
 * Where a deployed folder came from, as the CLI reports it. Shown in the plan and the install record, never checked.
 */
export type BundleOrigin = {
    /**
     * Git Commit
     */
    git_commit?: string | null;
    /**
     * Git Remote
     */
    git_remote?: string | null;
    /**
     * Path
     *
     * The folder's path inside the repository.
     */
    path?: string | null;
};
/**
 * BundlePolicy
 *
 * A governance rule the package installs on its own agents (maps to a PolicyRule).
 *
 * ``subject`` is a BundleAgent ``key``, a list of them, or "*" for every agent of the bundle; a list or "*" becomes one policy per agent, keyed ``<key>-<agent>``. "workspace" and effect "allow" are refused: rules that reach beyond the bundle or loosen belong to an admin.
 */
export type BundlePolicy = {
    /**
     * Approvers
     *
     * Who approves an approval policy: emails or user:<id>, resolved to members of the workspace the bundle deploys into. None is whoever may act on the run.
     */
    approvers?: Array<string>;
    /**
     * Billing Currency
     *
     * The currency params' amounts are in; the plan blocks when the workspace bills in another.
     */
    billing_currency?: string | null;
    /**
     * Condition
     *
     * Optional CEL condition.
     */
    condition?: string | null;
    /**
     * Effect
     */
    effect: 'allow' | 'deny' | 'cap' | 'approval' | 'safety';
    /**
     * Enabled
     */
    enabled?: boolean;
    /**
     * Key
     */
    key: string;
    /**
     * Message
     *
     * Human-readable reason.
     */
    message?: string | null;
    /**
     * Params
     *
     * Effect-specific params, e.g. {amount_usd, period} for cap.
     */
    params?: {
        [key: string]: unknown;
    };
    /**
     * Priority
     */
    priority?: number;
    /**
     * Renamed From
     *
     * The key an earlier install of this bundle knew the object by; the redeploy updates that object in place under the new key.
     */
    renamed_from?: string | null;
    /**
     * Subject
     *
     * The BundleAgent key the rule binds to (a list or "*" was expanded to one policy per agent). "workspace" makes it a workspace policy: it binds every agent in the workspace and only a workspace admin deploys it.
     */
    subject: string;
    /**
     * Target
     *
     * Selector, e.g. "tool:send_email", "spend", "content", "*".
     */
    target: string;
};
/**
 * BundlePolicy
 *
 * A governance rule the package installs on its own agents (maps to a PolicyRule).
 *
 * ``subject`` is a BundleAgent ``key``, a list of them, or "*" for every agent of the bundle; a list or "*" becomes one policy per agent, keyed ``<key>-<agent>``. "workspace" and effect "allow" are refused: rules that reach beyond the bundle or loosen belong to an admin.
 */
export type BundlePolicyInput = {
    /**
     * Approvers
     *
     * Who approves an approval policy: emails or user:<id>, resolved to members of the workspace the bundle deploys into. None is whoever may act on the run.
     */
    approvers?: Array<string>;
    /**
     * Billing Currency
     *
     * The currency params' amounts are in; the plan blocks when the workspace bills in another.
     */
    billing_currency?: string | null;
    /**
     * Condition
     *
     * Optional CEL condition.
     */
    condition?: string | null;
    /**
     * Effect
     */
    effect: 'allow' | 'deny' | 'cap' | 'approval' | 'safety';
    /**
     * Enabled
     */
    enabled?: boolean;
    /**
     * Key
     */
    key: string;
    /**
     * Message
     *
     * Human-readable reason.
     */
    message?: string | null;
    /**
     * Params
     *
     * Effect-specific params, e.g. {amount_usd, period} for cap.
     */
    params?: {
        [key: string]: unknown;
    };
    /**
     * Priority
     */
    priority?: number;
    /**
     * Renamed From
     *
     * The key an earlier install of this bundle knew the object by; the redeploy updates that object in place under the new key.
     */
    renamed_from?: string | null;
    /**
     * Subject
     *
     * A BundleAgent key, a list of them, or "*". "workspace" makes it a workspace policy: it binds every agent in the workspace and only a workspace admin deploys it.
     */
    subject: string | Array<string>;
    /**
     * Target
     *
     * Selector, e.g. "tool:send_email", "spend", "content", "*".
     */
    target: string;
};
/**
 * BundleProject
 *
 * A project grouping the bundle's agents, connections, skills and apps by key.
 */
export type BundleProject = {
    /**
     * Agents
     *
     * BundleAgent keys.
     */
    agents?: Array<string>;
    /**
     * Apps
     *
     * BundleApp keys: the apps the project's members open.
     */
    apps?: Array<string>;
    /**
     * Connections
     *
     * Keys of the bundle's connections, of either kind.
     */
    connections?: Array<string>;
    /**
     * Description
     */
    description?: string;
    /**
     * Instructions
     */
    instructions?: string | null;
    /**
     * Key
     */
    key: string;
    /**
     * Name
     */
    name: string;
    /**
     * Parent
     *
     * Key of the bundle's project this one sits inside; omitted at the top of the workspace.
     */
    parent?: string | null;
    /**
     * Renamed From
     *
     * The key an earlier install of this bundle knew the object by; the redeploy updates that object in place under the new key.
     */
    renamed_from?: string | null;
    /**
     * Skills
     *
     * BundleSkill keys.
     */
    skills?: Array<string>;
};
/**
 * BundleSkill
 *
 * A skill to create for the package.
 */
export type BundleSkill = {
    /**
     * Content
     *
     * SKILL.md markdown for source_type=content.
     */
    content?: string | null;
    /**
     * Files
     *
     * Package files for source_type=files: relative path -> UTF-8 text, SKILL.md at the root.
     */
    files?: {
        [key: string]: string;
    } | null;
    /**
     * Key
     */
    key: string;
    /**
     * Name
     */
    name: string;
    /**
     * Renamed From
     *
     * The key an earlier install of this bundle knew the object by; the redeploy updates that object in place under the new key.
     */
    renamed_from?: string | null;
    /**
     * Source Type
     */
    source_type?: 'content' | 'files' | 'github';
    /**
     * Source Url
     *
     * Repo URL for source_type=github.
     */
    source_url?: string | null;
};
/**
 * BundleStream
 *
 * A stream the bundle creates, with its sources, processors and forwards.
 */
export type BundleStream = {
    /**
     * Description
     */
    description?: string;
    /**
     * Forwards
     */
    forwards?: Array<BundleStreamForward>;
    /**
     * Key
     */
    key: string;
    /**
     * Name
     */
    name: string;
    /**
     * Processors
     */
    processors?: Array<BundleStreamProcessor>;
    /**
     * Renamed From
     *
     * The key an earlier install of this bundle knew the object by; the redeploy updates that object in place under the new key.
     */
    renamed_from?: string | null;
    /**
     * Sources
     */
    sources?: Array<BundleStreamSource>;
};
/**
 * BundleStreamForward
 *
 * A forward copying a bundle stream's events into other streams.
 */
export type BundleStreamForward = {
    /**
     * Filter
     *
     * EventFilter of the events it copies.
     */
    filter?: {
        [key: string]: unknown;
    };
    /**
     * Outputs
     *
     * Stream keys of the bundle or names of workspace streams.
     */
    outputs: Array<string>;
};
/**
 * BundleStreamProcessor
 *
 * A processor of a bundle stream.
 */
export type BundleStreamProcessor = {
    /**
     * Code
     *
     * Python defining process(event).
     */
    code: string;
    /**
     * Filter
     *
     * EventFilter of the events it takes.
     */
    filter?: {
        [key: string]: unknown;
    };
    /**
     * Outputs
     *
     * Stream keys of the bundle or names of workspace streams.
     */
    outputs: Array<string>;
};
/**
 * BundleStreamSource
 *
 * A source feeding a bundle stream; credentials are ${secret.<name>} or ${setup.<key>} references.
 */
export type BundleStreamSource = {
    /**
     * Config
     *
     * Source settings.
     */
    config?: {
        [key: string]: string;
    };
    /**
     * Credentials
     *
     * Credentials as ${secret.<name>} or ${setup.<key>}.
     */
    credentials?: {
        [key: string]: string;
    };
    /**
     * Kind
     */
    kind?: 'webhook' | 'poll';
    /**
     * Type
     *
     * Source type slug from the catalog.
     */
    type: string;
};
/**
 * BundleTask
 *
 * A saved task the bundle creates: a run of agent asked prompt.
 */
export type BundleTask = {
    /**
     * Agent
     *
     * BundleAgent key.
     */
    agent: string;
    /**
     * Key
     */
    key: string;
    /**
     * Connections
     *
     * Connections of the bundle, of either kind, the task may use beside its agent's own: a key, or a mapping of one key to the tools or operations it may call.
     */
    connections?: Array<string | {
        [key: string]: Array<string>;
    }>;
    /**
     * Name
     */
    name: string;
    /**
     * Parameters
     *
     * Default parameters of a run.
     */
    parameters?: {
        [key: string]: unknown;
    };
    /**
     * Prompt
     */
    prompt: string;
    /**
     * Renamed From
     *
     * The key an earlier install of this bundle knew the object by; the redeploy updates that object in place under the new key.
     */
    renamed_from?: string | null;
};
/**
 * BundleToolset
 *
 * A built-in toolset with its settings. agentarea/media needs image_model or video_model; agentarea/llm needs models.
 */
export type BundleToolset = {
    /**
     * Image Model
     *
     * The image model instance the toolset generates with: its id, its name, or its model's name, as the agent's model; a literal or ${setup.x}.
     */
    image_model?: string | null;
    /**
     * Files
     *
     * agentarea/context: the files and folders of the workspace's files the agent may reach. A path alone is read; a BundleToolsetFile says read or write. A folder covers everything under it, and / is all of them. Left out, a new agent reaches all of them and a redeploy keeps the choice made in the workspace.
     */
    files?: Array<string | BundleToolsetFile>;
    /**
     * Models
     *
     * agentarea/llm: the models the toolset may call, each named as the agent's model (a literal or ${setup.x}), or a BundleToolsetModel with its default reasoning and output budget.
     */
    models?: Array<string | BundleToolsetModel>;
    /**
     * Name
     */
    name: string;
    /**
     * Video Model
     *
     * The video model instance the toolset generates with, named as image_model.
     */
    video_model?: string | null;
};
/**
 * BundleToolsetFile
 *
 * A file or folder of the workspace's files agentarea/context may reach.
 */
export type BundleToolsetFile = {
    /**
     * Access
     *
     * read, or write to save there too.
     */
    access?: 'read' | 'write';
    /**
     * Path
     *
     * A path in the workspace's files, such as context/product.md or prices/.
     */
    path: string;
};
/**
 * BundleToolsetModel
 *
 * A model agentarea/llm may call and the reasoning and output budget a call gets unless it sets its own; reasoning_effort and reasoning_max_tokens exclude each other.
 */
export type BundleToolsetModel = {
    /**
     * Max Tokens
     *
     * The most tokens an answer may take.
     */
    max_tokens?: number | null;
    /**
     * Name
     *
     * The model instance: its id, its name, or its model's name, as the agent's model; a literal or ${setup.x}.
     */
    name: string;
    /**
     * Reasoning Effort
     *
     * A reasoning level the model takes; a literal or ${setup.x}.
     */
    reasoning_effort?: string | null;
    /**
     * Reasoning Max Tokens
     *
     * A reasoning token budget, for a provider that takes one.
     */
    reasoning_max_tokens?: number | null;
};
/**
 * BundleTriggerOn
 *
 * The stream an automation runs on and the events it takes.
 */
export type BundleTriggerOn = {
    /**
     * The window a 'digest' automation fires per: {"window": "1d"} or {"max_events": 50}, whichever comes first when both are set.
     */
    batch?: TriggerBatchWindow | null;
    /**
     * Conditions
     *
     * The trigger's conditions an event must meet (rule, llm or combined); strings may hold ${setup.<key>}, and an LLM condition's model_id may name a chat or decision model instance by name.
     */
    conditions?: {
        [key: string]: unknown;
    };
    /**
     * Filter
     *
     * EventFilter: kinds and fields; empty takes every event.
     */
    filter?: {
        [key: string]: unknown;
    };
    /**
     * Mode
     *
     * How the automation fires: 'each' runs once per event (a reaction to each event; no batch), 'digest' once per batch window and needs batch (a summary of the events of a period; a summary at fixed times is a cron automation). A new automation states it; left out, a redeploy keeps how its trigger fires.
     */
    mode?: 'each' | 'digest';
    /**
     * Stream
     *
     * A stream key of the bundle, or the name of a workspace stream.
     */
    stream: string;
};
/**
 * CatalogBrowseResponse
 *
 * One page of a type's catalog plus the context needed to browse it.
 *
 * ``total`` and the facets cover the whole filtered catalog, not the page:
 * without them a page that happens to contain no visible matches is
 * indistinguishable from the end of the catalog, and facet counts drift as
 * more pages load.
 *
 * ``protocols`` is populated for the connections catalog only, where an entry
 * is either an MCP server or a plain HTTP API; every other type holds one
 * kind of thing and gets an empty list.
 */
export type CatalogBrowseResponse = {
    /**
     * Categories
     */
    categories: Array<CategoryFacet>;
    /**
     * Hostings
     */
    hostings?: Array<CategoryFacet>;
    /**
     * Items
     */
    items: Array<RegistryItemResponse>;
    /**
     * Pricings
     */
    pricings?: Array<CategoryFacet>;
    /**
     * Protocols
     */
    protocols: Array<CategoryFacet>;
    /**
     * Total
     */
    total: number;
};
/**
 * CatalogComputeEstimate
 *
 * What a running instance of an entry hosted on AgentArea reserves, and its hour.
 *
 * ``hourly`` is null where nothing prices compute: the reservation is shown alone.
 */
export type CatalogComputeEstimate = {
    /**
     * Currency
     */
    currency: string | null;
    /**
     * Hourly
     */
    hourly: string | null;
    /**
     * Memory Gib
     */
    memory_gib: string;
    /**
     * Vcpu
     */
    vcpu: string;
};
/**
 * CatalogConnectFormResponse
 *
 * How a catalog API is connected: by signing in, or by entering its keys.
 */
export type CatalogConnectFormResponse = {
    /**
     * Auth
     */
    auth: 'oauth' | 'api_key';
    /**
     * Catalog Item Id
     */
    catalog_item_id: string;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Fields
     */
    fields?: Array<CatalogKeyFieldResponse>;
    /**
     * Name
     */
    name: string;
};
/**
 * CatalogConnectRequest
 *
 * What a catalog API connects with: its keys, one per field of its connect form, or `accounts: end_user` for one that signs in.
 */
export type CatalogConnectRequest = {
    /**
     * Accounts
     *
     * The connection works through the accounts of your app's customers from the start: nobody signs in to it here. Only for an API that signs in.
     */
    accounts?: 'end_user';
    /**
     * Client Id
     *
     * Your own OAuth app's client id, which your customers sign in with. Leave out to use the installation's app.
     */
    client_id?: string;
    /**
     * Client Secret
     *
     * The secret of the OAuth app named in client_id.
     */
    client_secret?: string;
    /**
     * Credentials
     *
     * Required unless accounts is given.
     */
    credentials?: Array<CatalogKeyValue>;
};
/**
 * CatalogConnection
 *
 * One existing connection made from a catalog item.
 */
export type CatalogConnection = {
    /**
     * Id
     */
    id: string;
    /**
     * Kind
     */
    kind: 'mcp' | 'openapi';
    /**
     * Name
     */
    name: string;
};
/**
 * CatalogItemCreate
 *
 * Definition published directly into a platform-managed catalog.
 */
export type CatalogItemCreate = {
    /**
     * Description
     */
    description?: string | null;
    /**
     * External Id
     */
    external_id: string;
    /**
     * Name
     */
    name: string;
    /**
     * Recommendation Rank
     *
     * Curation position within this registry; lower comes first. Omit to publish after the registry's existing items.
     */
    recommendation_rank?: number | null;
    /**
     * Spec
     */
    spec?: {
        [key: string]: unknown;
    };
    /**
     * Tags
     */
    tags?: Array<string>;
    /**
     * Version
     */
    version?: string | null;
};
/**
 * CatalogItemPricingResponse
 *
 * Whether using a connection costs money through AgentArea (wiki ADR-0038).
 *
 * ``kind`` "paid": the platform's key may pay and the workspace is billed;
 * ``prices`` are per call on that key, ``price_from`` the cheapest. "own_key":
 * the vendor bills the workspace's own account. "free": nothing is charged.
 * ``kind`` is about calls only; ``compute`` is the separate hourly reservation
 * of an entry that runs on AgentArea.
 */
export type CatalogItemPricingResponse = {
    compute?: CatalogComputeEstimate | null;
    /**
     * Kind
     */
    kind: 'paid' | 'own_key' | 'free';
    /**
     * Payers
     */
    payers: Array<string>;
    price_from: CatalogToolPrice | null;
    /**
     * Prices
     */
    prices: Array<CatalogToolPrice>;
};
/**
 * CatalogItemUpdate
 */
export type CatalogItemUpdate = {
    /**
     * Description
     */
    description?: string | null;
    /**
     * External Id
     */
    external_id?: string | null;
    /**
     * Name
     */
    name?: string | null;
    /**
     * Spec
     */
    spec?: {
        [key: string]: unknown;
    } | null;
    /**
     * Tags
     */
    tags?: Array<string> | null;
    /**
     * Version
     */
    version?: string | null;
};
/**
 * CatalogKeyFieldResponse
 *
 * One value a catalog API needs before it can be called.
 */
export type CatalogKeyFieldResponse = {
    /**
     * Description
     */
    description?: string | null;
    /**
     * Label
     *
     * What the vendor calls it, for the form.
     */
    label: string;
    /**
     * Location
     */
    location: 'header' | 'query';
    /**
     * Name
     *
     * Header or query parameter the value is sent in.
     */
    name: string;
};
/**
 * CatalogKeyValue
 */
export type CatalogKeyValue = {
    /**
     * Name
     */
    name: string;
    /**
     * Value
     */
    value: string;
};
/**
 * CatalogToolPrice
 *
 * What one unit of a tool's calls costs; ``tool`` null is the connector's default.
 *
 * ``basis`` "price": billing's price on the platform's key, markup included.
 * "vendor_cost": the vendor's own cost, with no markup. ``unavailable``: billing could
 * not be asked for its price, so the vendor cost stands in.
 */
export type CatalogToolPrice = {
    /**
     * Amount
     */
    amount: string;
    /**
     * Basis
     */
    basis: 'price' | 'vendor_cost';
    /**
     * Currency
     */
    currency: string;
    /**
     * Tool
     */
    tool: string | null;
    /**
     * Unavailable
     */
    unavailable?: boolean;
    /**
     * Unit
     */
    unit: string;
};
/**
 * CategoryFacet
 */
export type CategoryFacet = {
    /**
     * Count
     */
    count: number;
    /**
     * Value
     */
    value: string;
};
/**
 * ChatGPTDeviceCodeResponse
 */
export type ChatGptDeviceCodeResponse = {
    /**
     * Expires In
     *
     * Seconds the code stays valid
     */
    expires_in: number;
    /**
     * Interval
     *
     * Seconds to wait between checks
     */
    interval: number;
    /**
     * User Code
     *
     * The code the user enters at verification_uri
     */
    user_code: string;
    /**
     * Verification Uri
     */
    verification_uri: string;
};
/**
 * ChatGPTSignInResponse
 */
export type ChatGptSignInResponse = {
    /**
     * Signed In
     *
     * False while the user has not entered the code yet
     */
    signed_in: boolean;
};
/**
 * PlanUsageResponse
 */
export type PlanUsageResponse = {
    /**
     * Windows
     *
     * The plan's usage windows, the shorter first
     */
    windows: Array<PlanUsageWindow>;
};
/**
 * PlanUsageWindow
 */
export type PlanUsageWindow = {
    /**
     * Used Percent
     *
     * Share of the window spent, 0 to 100
     */
    used_percent: number;
    /**
     * Window Minutes
     *
     * Length of the window: 300 is five hours, 10080 a week
     */
    window_minutes: number | null;
    /**
     * Resets At
     *
     * When the window starts over, Unix seconds
     */
    resets_at: number | null;
};
/**
 * CheckRequest
 */
export type CheckRequest = {
    /**
     * Namespace
     */
    namespace: string;
    /**
     * Object
     */
    object: string;
    /**
     * Relation
     */
    relation: string;
    /**
     * Subject Id
     */
    subject_id: string;
};
/**
 * CheckResponse
 */
export type CheckResponse = {
    /**
     * Allowed
     */
    allowed: boolean;
};
/**
 * ClientCreate
 *
 * Payload for registering a client (agent-proxy).
 */
export type ClientCreate = {
    /**
     * Description
     */
    description?: string | null;
    /**
     * Kind
     */
    kind?: string;
    /**
     * Name
     */
    name: string;
};
/**
 * ClientMcpInstanceRef
 */
export type ClientMcpInstanceRef = {
    /**
     * Allowed Tools
     */
    allowed_tools?: Array<string> | null;
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
    /**
     * Namespace Prefix
     */
    namespace_prefix?: string | null;
};
/**
 * ClientOpenAPIConnectionRef
 */
export type ClientOpenApiConnectionRef = {
    /**
     * Allowed Tools
     */
    allowed_tools?: Array<string> | null;
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
    /**
     * Namespace Prefix
     */
    namespace_prefix?: string | null;
};
/**
 * ClientPlatformToolsetRef
 */
export type ClientPlatformToolsetRef = {
    /**
     * Disabled Methods
     */
    disabled_methods?: Array<string> | null;
    /**
     * Name
     */
    name: string;
};
/**
 * ClientRef
 */
export type ClientRef = {
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
};
/**
 * ClientPlanUsage
 *
 * How much of the subscription a client's CLI is signed in with is spent, everything on that account included.
 */
export type ClientPlanUsage = {
    /**
     * Windows
     *
     * The plan's usage windows, the shorter first
     */
    windows: Array<PlanUsageWindow>;
    /**
     * Read At
     *
     * When the CLI said so, Unix seconds: as a turn on the client's machine last ended
     */
    read_at: number;
};
/**
 * ClientResponse
 */
export type ClientResponse = {
    /**
     * Allow Domains
     */
    allow_domains?: Array<string>;
    /**
     * Created By
     */
    created_by: string;
    /**
     * Default Model
     */
    default_model?: string | null;
    /**
     * Description
     */
    description: string | null;
    /**
     * Has Runner
     *
     * The client's kind is one a machine's harness role runs.
     */
    has_runner?: boolean;
    /**
     * Id
     */
    id: string;
    /**
     * Kind
     */
    kind: string;
    /**
     * Mcp Endpoint Url
     */
    mcp_endpoint_url?: string | null;
    /**
     * Mcp Instances
     */
    mcp_instances?: Array<ClientMcpInstanceRef>;
    /**
     * Models
     */
    models?: Array<{
        [key: string]: unknown;
    }> | null;
    /**
     * Name
     */
    name: string;
    /**
     * Online
     */
    online?: boolean;
    /**
     * Openapi Connections
     */
    openapi_connections?: Array<ClientOpenApiConnectionRef>;
    /**
     * Platform Toolsets
     */
    platform_toolsets?: Array<ClientPlatformToolsetRef>;
    /**
     * Sandbox
     */
    sandbox?: boolean;
    /**
     * Skills
     */
    skills?: Array<ClientRef>;
    /**
     * Workspace Id
     */
    workspace_id: string;
    /**
     * Dataplane Id
     *
     * The machine the client's turns run on; null when it is bound to none.
     */
    dataplane_id?: string | null;
    /**
     * What is spent of the subscription the client's CLI runs on; null until a turn on its machine reports it.
     */
    plan_usage?: ClientPlanUsage | null;
};
/**
 * ClientUpdate
 *
 * Patch payload for a client. Unset fields remain unchanged.
 */
export type ClientUpdate = {
    /**
     * Allow Domains
     */
    allow_domains?: Array<string>;
    /**
     * Default Model
     */
    default_model?: string | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Kind
     */
    kind?: string;
    /**
     * Name
     */
    name?: string;
    /**
     * Sandbox
     */
    sandbox?: boolean;
};
/**
 * CodeToolConfig
 */
export type CodeToolConfig = {
    /**
     * Name
     */
    name: string;
    settings?: CodeToolSettings | null;
    /**
     * Type
     */
    type?: 'code';
};
/**
 * CodeToolFile
 *
 * A file or folder of the workspace's files agentarea/context may reach. The grant holds for the path: a folder covers everything under it, now and later.
 */
export type CodeToolFile = {
    /**
     * Access
     *
     * read, or write to save there too.
     */
    access?: 'read' | 'write';
    /**
     * Path
     *
     * A path in the workspace's files, such as context/product.md or prices/; / is all of them.
     */
    path: string;
};
/**
 * CodeToolModel
 *
 * A model instance agentarea/llm may call, with the reasoning and output budget a call gets unless it sets its own.
 *
 * reasoning_effort and reasoning_max_tokens exclude each other; a decision model takes neither, nor max_tokens.
 */
export type CodeToolModel = {
    /**
     * Max Tokens
     *
     * The most tokens an answer may take.
     */
    max_tokens?: number | null;
    /**
     * Model Id
     *
     * The model instance's id.
     */
    model_id: string;
    /**
     * Reasoning Effort
     *
     * A reasoning level the model takes, such as low or high.
     */
    reasoning_effort?: string | null;
    /**
     * Reasoning Max Tokens
     *
     * A reasoning token budget, for a provider that takes one.
     */
    reasoning_max_tokens?: number | null;
};
/**
 * CodeToolSettings
 *
 * Settings for a built-in code toolset.
 *
 * The model ids are model instances of the workspace, each of the kind its
 * toolset needs: ``agentarea/media`` takes an image and/or a video model,
 * ``agentarea/llm`` the chat and decision models it may call (``models``).
 * No other toolset takes one. ``files`` is for ``agentarea/context`` alone.
 */
export type CodeToolSettings = {
    /**
     * Disabled Methods
     */
    disabled_methods?: Array<string> | null;
    /**
     * Files
     *
     * agentarea/context: the files and folders the agent may reach, at least one, each of which the caller may reach too. Null on a new agent is all of them; on an update it keeps the agent's current ones.
     */
    files?: Array<CodeToolFile> | null;
    /**
     * Image Model Id
     *
     * agentarea/media: model instance generating images.
     */
    image_model_id?: string | null;
    /**
     * Models
     *
     * agentarea/llm: the model instances the toolset may call, at least one, each a chat or decision model.
     */
    models?: Array<CodeToolModel> | null;
    /**
     * Requires User Confirmation
     */
    requires_user_confirmation?: boolean | null;
    /**
     * Video Model Id
     *
     * agentarea/media: model instance generating videos.
     */
    video_model_id?: string | null;
};
/**
 * CollectionCreateRequest
 */
export type CollectionCreateRequest = {
    /**
     * Description
     */
    description?: string | null;
    /**
     * Name
     */
    name: string;
};
/**
 * CollectionDetailResponse
 */
export type CollectionDetailResponse = {
    /**
     * Description
     */
    description: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
    /**
     * Skills
     */
    skills: Array<SkillRef>;
};
/**
 * CollectionSummaryResponse
 */
export type CollectionSummaryResponse = {
    /**
     * Description
     */
    description: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
    /**
     * Skill Count
     */
    skill_count: number;
};
/**
 * CollectionUpdateRequest
 */
export type CollectionUpdateRequest = {
    /**
     * Description
     */
    description?: string | null;
    /**
     * Name
     */
    name?: string | null;
};
/**
 * ConnectionPeopleResponse
 */
export type ConnectionPeopleResponse = {
    /**
     * User Ids
     */
    user_ids: Array<string>;
};
/**
 * ConnectionSharingRequest
 */
export type ConnectionSharingRequest = {
    /**
     * Shared
     */
    shared: boolean;
};
/**
 * ConnectionToolConfig
 *
 * A connection entry: an MCP server or an API connection, named by the connection's id. An agent's response gives the connection's kind, or missing when the workspace does not see it: the run skips that entry. A preset names connections as its spec does. A request may send an entry back as it came.
 */
export type ConnectionToolConfig = {
    /**
     * Kind
     *
     * The connection's kind; absent when it is missing.
     */
    readonly kind?: 'mcp' | 'openapi';
    /**
     * Missing
     *
     * The workspace sees no connection by this name; the run skips the entry.
     */
    readonly missing?: boolean;
    /**
     * Name
     */
    name: string;
    settings?: ConnectionToolSettings | null;
    /**
     * Type
     */
    type?: 'connection';
};
/**
 * ConnectionToolSettings
 *
 * Settings of a connection entry.
 */
export type ConnectionToolSettings = {
    /**
     * Allowed Tools
     */
    allowed_tools?: Array<McpToolPermission> | null;
    /**
     * Load Mode
     */
    load_mode?: 'explicit' | 'searchable' | null;
    /**
     * Requires User Confirmation
     */
    requires_user_confirmation?: boolean | null;
};
/**
 * ContentSafetyPolicy
 *
 * Content-safety governance controls.
 */
export type ContentSafetyPolicy = {
    answer_check?: AnswerCheckPolicy | null;
    /**
     * Fetch Seen Links Only
     */
    fetch_seen_links_only?: boolean | null;
    /**
     * Prompt Injection Detection Enabled
     */
    prompt_injection_detection_enabled?: boolean | null;
};
/**
 * ContinueTaskPayload
 */
export type ContinueTaskPayload = {
    /**
     * Additional Budget Usd
     */
    additional_budget_usd?: number | string | null;
    /**
     * Additional Iterations
     */
    additional_iterations?: number;
    /**
     * Additional Tokens
     */
    additional_tokens?: number;
    /**
     * Additional Tool Calls
     */
    additional_tool_calls?: number;
};
/**
 * CreateInvitationBody
 */
export type CreateInvitationBody = {
    /**
     * Email
     *
     * Address the invitation is for; omit for an open link anyone can accept
     */
    email?: string | null;
    /**
     * Expires In Days
     */
    expires_in_days?: number | null;
    /**
     * Grants
     */
    grants?: Array<InvitationGrant>;
    /**
     * Whole Workspace
     *
     * False shares only the folders in grants.
     */
    whole_workspace?: boolean;
};
/**
 * CreateWalletRequest
 */
export type CreateWalletRequest = {
    credentials?: WalletCredentialsSchema | null;
    mpp_config?: MppConfigSchema | null;
    service_budget_period?: BudgetPeriod;
    /**
     * Service Budget Usd
     */
    service_budget_usd?: number | string;
    wallet_type: WalletType;
    x402_config?: X402ConfigSchema | null;
};
/**
 * CreateWorkspaceBody
 */
export type CreateWorkspaceBody = {
    /**
     * Name
     */
    name: string;
};
/**
 * CreateWorkspaceDirectoryRequest
 */
export type CreateWorkspaceDirectoryRequest = {
    /**
     * Path
     */
    path: string;
};
/**
 * CurrencySpend
 */
export type CurrencySpend = {
    /**
     * Amount
     */
    amount: string;
    /**
     * Currency
     */
    currency: string;
};
/**
 * DailySpendPoint
 */
export type DailySpendPoint = {
    /**
     * Date
     */
    date: string;
    /**
     * Usd
     */
    usd: string;
};
/**
 * DailyTaskCounts
 */
export type DailyTaskCounts = {
    /**
     * Completed
     */
    completed: number;
    /**
     * Date
     */
    date: string;
    /**
     * Failed
     */
    failed: number;
    /**
     * Input Required
     */
    input_required: number;
};
/**
 * DailyTaskOutcomes
 *
 * Runs that ended on one UTC day: completed, and failed or blocked.
 */
export type DailyTaskOutcomes = {
    /**
     * Completed
     */
    completed: number;
    /**
     * Date
     */
    date: string;
    /**
     * Failed
     */
    failed: number;
};
/**
 * DashboardResponse
 */
export type DashboardResponse = {
    /**
     * Active Tasks
     */
    active_tasks: Array<DashboardTask>;
    blockers: Blockers;
    /**
     * Daily Spend
     */
    daily_spend: Array<DailySpendPoint>;
    /**
     * Daily Tasks
     */
    daily_tasks: Array<DailyTaskOutcomes>;
    health: Health;
    /**
     * Recent Tasks
     */
    recent_tasks: Array<DashboardTask>;
    schedule: Schedule;
    spend: SpendCard;
    /**
     * Top Agents
     */
    top_agents: Array<AgentSpend>;
    usage: RuntimeUsage | null;
};
/**
 * DashboardTask
 */
export type DashboardTask = {
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * Agent Name
     */
    agent_name?: string | null;
    /**
     * Cost Usd
     */
    cost_usd: string | null;
    /**
     * Finished At
     */
    finished_at: string | null;
    /**
     * Started At
     */
    started_at: string | null;
    /**
     * Status
     */
    status: string;
    /**
     * Task Id
     */
    task_id: string;
    /**
     * Title
     */
    title: string;
};
/**
 * DiscoverPreviewModelResponse
 */
export type DiscoverPreviewModelResponse = {
    /**
     * Cache Creation Input Cost Per Token
     */
    cache_creation_input_cost_per_token?: string | null;
    /**
     * Cached Input Cost Per Token
     */
    cached_input_cost_per_token?: string | null;
    /**
     * Context Window
     */
    context_window: number | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Display Name
     */
    display_name: string;
    /**
     * Id
     */
    id: string;
    /**
     * Input Cost Per Token
     */
    input_cost_per_token?: string | null;
    /**
     * Is New
     */
    is_new?: boolean;
    kind?: ModelKind;
    /**
     * Max Output Tokens
     */
    max_output_tokens?: number | null;
    /**
     * Model Name
     */
    model_name: string;
    /**
     * Output Cost Per Token
     */
    output_cost_per_token?: string | null;
    /**
     * Supports Function Calling
     */
    supports_function_calling?: boolean;
    /**
     * Supports Reasoning
     */
    supports_reasoning?: boolean;
    /**
     * Supports Vision
     */
    supports_vision?: boolean;
};
/**
 * DiscoverPreviewRequest
 */
export type DiscoverPreviewRequest = {
    /**
     * Api Key
     */
    api_key?: string | null;
    /**
     * Endpoint Url
     */
    endpoint_url?: string | null;
    /**
     * Provider Key
     */
    provider_key: string;
};
/**
 * DiscoverPreviewResponse
 */
export type DiscoverPreviewResponse = {
    /**
     * Discovered
     */
    discovered: number;
    /**
     * Models
     */
    models: Array<DiscoverPreviewModelResponse>;
    /**
     * New Models
     */
    new_models: number;
    /**
     * Skipped
     */
    skipped?: Array<SkippedModelResponse>;
};
/**
 * DiscoveredModelResponse
 */
export type DiscoveredModelResponse = {
    /**
     * Cache Creation Input Cost Per Token
     */
    cache_creation_input_cost_per_token?: string | null;
    /**
     * Cached Input Cost Per Token
     */
    cached_input_cost_per_token?: string | null;
    /**
     * Context Window
     */
    context_window: number | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Display Name
     */
    display_name: string;
    /**
     * Input Cost Per Token
     */
    input_cost_per_token?: string | null;
    /**
     * Is New
     */
    is_new?: boolean;
    kind?: ModelKind;
    /**
     * Max Output Tokens
     */
    max_output_tokens?: number | null;
    /**
     * Model Name
     */
    model_name: string;
    /**
     * Output Cost Per Token
     */
    output_cost_per_token?: string | null;
    /**
     * Supports Function Calling
     */
    supports_function_calling?: boolean;
    /**
     * Supports Reasoning
     */
    supports_reasoning?: boolean;
    /**
     * Supports Vision
     */
    supports_vision?: boolean;
};
/**
 * DiscoveryResponse
 */
export type DiscoveryResponse = {
    /**
     * Discovered
     */
    discovered: number;
    /**
     * Models
     */
    models: Array<DiscoveredModelResponse>;
    /**
     * New Models
     */
    new_models: number;
    /**
     * Skipped
     */
    skipped?: Array<SkippedModelResponse>;
};
/**
 * EffectivePolicy
 *
 * Resolved immutable policy snapshot.
 */
export type EffectivePolicy = {
    approval?: ApprovalPolicy | null;
    budget?: BudgetPolicyOutput | null;
    content_safety?: ContentSafetyPolicy | null;
    execution?: ExecutionLimitsPolicy | null;
    /**
     * Resolver Version
     */
    resolver_version?: string;
    /**
     * Source Policy Ids
     */
    source_policy_ids?: Array<string>;
    tokens?: TokenPolicy | null;
    tools?: ToolsPolicy | null;
};
/**
 * EffectivePolicyPreviewRequest
 *
 * Body for dry-run effective-policy resolution.
 */
export type EffectivePolicyPreviewRequest = {
    /**
     * Agent Id
     */
    agent_id?: string | null;
    task_policy?: PolicyDocument | null;
};
/**
 * EffectivePolicyResponse
 */
export type EffectivePolicyResponse = {
    effective_policy: EffectivePolicy;
};
/**
 * EgressExitCreate
 *
 * A proxy of the workspace's own that its MCP instances may leave through.
 */
export type EgressExitCreate = {
    /**
     * Allow Plaintext Credentials
     *
     * Send the credentials to an http or socks5 proxy, where they are unencrypted.
     */
    allow_plaintext_credentials?: boolean;
    /**
     * Description
     *
     * What this exit is for.
     */
    description?: string | null;
    /**
     * Name
     *
     * Name, unique in the workspace.
     */
    name: string;
    /**
     * Password Secret Id
     *
     * The proxy password as a workspace secret (id from the secrets catalog). It is read when an instance starts; changing the secret's value takes effect at the instance's next start.
     */
    password_secret_id?: string | null;
    /**
     * Upstream Url
     *
     * The proxy as scheme://host:port: http, https or socks5, no credentials.
     */
    upstream_url: string;
    /**
     * Username
     *
     * Proxy username, if it needs one.
     */
    username?: string | null;
};
/**
 * EgressExitResponse
 */
export type EgressExitResponse = {
    /**
     * Allow Plaintext Credentials
     */
    allow_plaintext_credentials: boolean;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Created By
     */
    created_by: string;
    /**
     * Description
     */
    description: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Managed By
     *
     * "platform" for an exit the operator manages; null for the workspace's own.
     */
    managed_by: string | null;
    /**
     * Name
     */
    name: string;
    /**
     * Password Secret Id
     */
    password_secret_id: string | null;
    /**
     * Updated At
     */
    updated_at: string;
    /**
     * Upstream Url
     */
    upstream_url: string | null;
    /**
     * Username
     */
    username: string | null;
    /**
     * Via
     *
     * The platform hop this exit leaves through, if any.
     */
    via: string | null;
};
/**
 * EgressExitUpdate
 *
 * Patch an exit: only the fields sent change; null clears an optional one.
 */
export type EgressExitUpdate = {
    /**
     * Allow Plaintext Credentials
     */
    allow_plaintext_credentials?: boolean | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Name
     */
    name?: string | null;
    /**
     * Password Secret Id
     */
    password_secret_id?: string | null;
    /**
     * Upstream Url
     */
    upstream_url?: string | null;
    /**
     * Username
     */
    username?: string | null;
};
/**
 * EntityKind
 */
export type EntityKind = 'mcp' | 'skill' | 'agent' | 'channel' | 'automation' | 'policy' | 'stream' | 'openapi' | 'task' | 'project' | 'app' | 'file';
/**
 * EntityStatus
 */
export type EntityStatus = 'will_create' | 'will_update' | 'unchanged' | 'orphaned' | 'changes_not_applied' | 'already_exists' | 'unsupported';
/**
 * EscalationResolution
 */
export type EscalationResolution = {
    /**
     * Approved
     */
    approved: boolean;
    /**
     * Comment
     */
    comment?: string;
    /**
     * Escalation Id
     */
    escalation_id: string;
};
/**
 * EventAttachmentResponse
 */
export type EventAttachmentResponse = {
    /**
     * Mime
     */
    mime: string | null;
    /**
     * Name
     */
    name: string;
    /**
     * Ref
     *
     * A workspace file path, or the provider's reference (JSON).
     */
    ref: string;
    /**
     * Sha256
     */
    sha256: string | null;
    /**
     * Size
     */
    size: number | null;
    /**
     * Url
     *
     * Download link for a stored file; null for a provider's reference.
     */
    url: string | null;
};
/**
 * EventFilter
 *
 * Empty kinds and fields match every event.
 */
export type EventFilter = {
    /**
     * Fields
     */
    fields?: {
        [key: string]: unknown;
    };
    /**
     * Kinds
     */
    kinds?: Array<string>;
};
/**
 * EventOverrides
 *
 * What one source may set in place of its entry's templates (a generic webhook's own key).
 */
export type EventOverrides = {
    /**
     * Key
     */
    key?: string | Array<string> | null;
    /**
     * Kind
     */
    kind?: string | Array<string> | null;
    /**
     * Session Key
     */
    session_key?: string | Array<string> | null;
};
/**
 * ExecutionCorrelationResponse
 *
 * Response model for execution correlation data.
 */
export type ExecutionCorrelationResponse = {
    /**
     * Executions
     */
    executions: Array<{
        [key: string]: unknown;
    }>;
    /**
     * Has Next
     */
    has_next: boolean;
    /**
     * Page
     */
    page: number;
    /**
     * Page Size
     */
    page_size: number;
    /**
     * Total
     */
    total: number;
};
/**
 * ExecutionHistoryResponse
 *
 * Response model for paginated execution history.
 */
export type ExecutionHistoryResponse = {
    /**
     * Executions
     */
    executions: Array<TriggerExecutionResponse>;
    /**
     * Has Next
     */
    has_next: boolean;
    /**
     * Page
     */
    page: number;
    /**
     * Page Size
     */
    page_size: number;
    /**
     * Total
     */
    total: number;
};
/**
 * ExecutionLimitsPolicy
 *
 * Ceilings for the agent loop and tool execution.
 */
export type ExecutionLimitsPolicy = {
    /**
     * Max Model Turns
     */
    max_model_turns?: number | null;
    /**
     * Max Tool Calls Per Turn
     */
    max_tool_calls_per_turn?: number | null;
    /**
     * Max Tool Calls Total
     */
    max_tool_calls_total?: number | null;
};
/**
 * ExecutionMetricsResponse
 *
 * Response model for execution metrics.
 */
export type ExecutionMetricsResponse = {
    /**
     * Avg Cost Usd
     *
     * Spend per run that produced a costed task.
     */
    avg_cost_usd?: number;
    /**
     * Avg Execution Time Ms
     */
    avg_execution_time_ms: number;
    /**
     * Costed Executions
     *
     * Runs whose task reported a cost; the divisor behind avg_cost_usd.
     */
    costed_executions?: number;
    /**
     * Failed Executions
     */
    failed_executions: number;
    /**
     * Failure Rate
     *
     * Percentage, 0-100, of the runs that tried to start a task; skips excluded.
     */
    failure_rate: number;
    /**
     * Max Execution Time Ms
     */
    max_execution_time_ms: number;
    /**
     * Min Execution Time Ms
     */
    min_execution_time_ms: number;
    /**
     * Period Hours
     *
     * Window these metrics cover. Null means the whole history.
     */
    period_hours?: number | null;
    /**
     * Skipped Executions
     *
     * Events the trigger's conditions turned away, or that came while it was off.
     */
    skipped_executions: number;
    /**
     * Success Rate
     *
     * Percentage, 0-100, of the runs that tried to start a task; skips excluded.
     */
    success_rate: number;
    /**
     * Successful Executions
     */
    successful_executions: number;
    /**
     * Timeout Executions
     */
    timeout_executions: number;
    /**
     * Total Cost Usd
     *
     * Spend of the tasks these runs created.
     */
    total_cost_usd?: number;
    /**
     * Total Executions
     */
    total_executions: number;
    /**
     * Trigger Id
     */
    trigger_id: string;
};
/**
 * ExecutionTimelineResponse
 *
 * Response model for execution timeline.
 */
export type ExecutionTimelineResponse = {
    /**
     * Period Hours
     */
    period_hours: number;
    /**
     * Timeline
     */
    timeline: Array<{
        [key: string]: unknown;
    }>;
    /**
     * Trigger Id
     */
    trigger_id: string;
};
/**
 * ExistingBundleInstall
 *
 * The install that already has a bundle's name: deploy into it by id, or rename the bundle.
 */
export type ExistingBundleInstall = {
    /**
     * Created By
     */
    created_by: string;
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
    /**
     * Updated At
     */
    updated_at: string;
    /**
     * Updated By
     */
    updated_by?: string | null;
};
/**
 * ExternalIdentityResponse
 *
 * A messenger account linked to the caller. username and display_name are how the
 * messenger named the account when it was linked; null for links made before they were kept.
 */
export type ExternalIdentityResponse = {
    /**
     * Display Name
     */
    display_name: string | null;
    /**
     * External Id
     */
    external_id: string;
    /**
     * Id
     */
    id: string;
    /**
     * Linked At
     */
    linked_at: string;
    /**
     * Provider
     */
    provider: string;
    /**
     * Username
     */
    username: string | null;
};
/**
 * FailedTaskBlocker
 */
export type FailedTaskBlocker = {
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * Agent Name
     */
    agent_name?: string | null;
    /**
     * Error
     */
    error: string | null;
    /**
     * Occurred At
     */
    occurred_at: string;
    /**
     * Task Id
     */
    task_id: string;
};
/**
 * FeedEventResponse
 *
 * An event's envelope without its body, and what the platform did with it.
 */
export type FeedEventResponse = {
    /**
     * Attachments
     *
     * How many files the event carries.
     */
    attachments: number;
    /**
     * Causation Id
     */
    causation_id: string | null;
    /**
     * Correlation Id
     */
    correlation_id: string | null;
    /**
     * Depth
     */
    depth: number;
    /**
     * Event Id
     */
    event_id: string;
    /**
     * Key
     */
    key: string;
    /**
     * Kind
     */
    kind: string;
    /**
     * Occurred At
     */
    occurred_at: string;
    processing: Processing;
    /**
     * Received At
     */
    received_at: string;
    /**
     * Sender
     */
    sender: string | null;
    /**
     * Sequence
     */
    sequence: number;
    /**
     * Session Key
     */
    session_key: string | null;
    /**
     * Source Id
     */
    source_id: string | null;
    /**
     * Source Type
     */
    source_type: string | null;
    /**
     * Stream Id
     */
    stream_id: string;
    /**
     * Summary
     */
    summary: string | null;
    /**
     * V
     */
    v?: number;
};
/**
 * FeedFacetsResponse
 */
export type FeedFacetsResponse = {
    /**
     * Capped
     *
     * Under a filter other than stream and source type the counts stop after the first 1000 matching events; true when more match, so each count is a lower bound.
     */
    capped?: boolean;
    /**
     * Source Types
     *
     * Events per source type under the other filters.
     */
    source_types: {
        [key: string]: number;
    };
    /**
     * Streams
     *
     * Events per stream under the other filters.
     */
    streams: {
        [key: string]: number;
    };
};
/**
 * ForwardCreate
 */
export type ForwardCreate = {
    /**
     * Which events are copied; empty copies all.
     */
    event_filter?: EventFilter;
    /**
     * Output Stream Ids
     *
     * Streams every matching event is copied into; never the input.
     */
    output_stream_ids: Array<string>;
};
/**
 * FrequentSchedule
 */
export type FrequentSchedule = {
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * Agent Name
     */
    agent_name?: string | null;
    /**
     * Cron Expression
     */
    cron_expression: string;
    /**
     * Next Run At
     */
    next_run_at: string;
    /**
     * Runs Per Day
     */
    runs_per_day: number;
    /**
     * Title
     */
    title: string;
    /**
     * Trigger Id
     */
    trigger_id: string;
};
/**
 * FundWalletRequest
 */
export type FundWalletRequest = {
    /**
     * Service Budget Usd
     */
    service_budget_usd: number | string;
};
/**
 * GovernanceOverlay
 */
export type GovernanceOverlay = {
    /**
     * Category
     */
    category: string;
    /**
     * Interceptor Name
     */
    interceptor_name: string;
    /**
     * Phases
     */
    phases: Array<string>;
};
/**
 * GraphNode
 */
export type GraphNode = {
    /**
     * Color
     */
    color: string;
    /**
     * Count
     */
    count?: number | null;
    /**
     * Id
     */
    id: string;
    /**
     * Kind
     */
    kind: 'agent' | 'collection' | 'mcp';
    /**
     * Name
     */
    name: string;
    /**
     * Subtitle
     */
    subtitle: string;
};
/**
 * GraphResponse
 */
export type GraphResponse = {
    /**
     * Edges
     */
    edges: Array<{
        [key: string]: unknown;
    }>;
    /**
     * Enabled
     */
    enabled: boolean;
    /**
     * Nodes
     */
    nodes: Array<GraphNode>;
    stats: GraphStats;
};
/**
 * GraphStats
 */
export type GraphStats = {
    /**
     * Direct Exception Count
     */
    direct_exception_count: number;
    /**
     * Governed Skill Count
     */
    governed_skill_count: number;
    /**
     * Rule Count
     */
    rule_count: number;
};
/**
 * HTTPValidationError
 */
export type HttpValidationError = {
    /**
     * Detail
     */
    detail?: Array<ValidationError>;
};
/**
 * HandlerResponse
 *
 * One subscription's reaction to an event, named for the person reading it.
 */
export type HandlerResponse = {
    /**
     * Derived Event Ids
     */
    derived_event_ids: Array<string>;
    /**
     * Kind
     *
     * trigger, forward, or deleted
     */
    kind: string;
    /**
     * Name
     *
     * The trigger's name, or the streams a forward writes to.
     */
    name: string;
    /**
     * Reason
     */
    reason: string | null;
    /**
     * Subscription Id
     */
    subscription_id: string;
    /**
     * Task Id
     */
    task_id: string | null;
    /**
     * Task Status
     */
    task_status: string | null;
    /**
     * Verdict
     *
     * reacted, skipped, error, or batched while it waits in an open batch
     */
    verdict: string;
};
/**
 * HeaderInput
 *
 * One custom HTTP header attached to an OpenAPI connection.
 *
 * Non-safe header names (e.g. ``Authorization``) are stored encrypted in the
 * secret manager — pass the plaintext value here at create/update time.
 */
export type HeaderInput = {
    /**
     * Name
     *
     * HTTP header name. Allowed characters: letters, digits, '-', '_'.
     */
    name: string;
    /**
     * Value
     *
     * Header value. May not contain CR, LF, or NUL bytes.
     */
    value?: string;
};
/**
 * HeaderOutput
 *
 * Header metadata returned in API responses (secret values are masked).
 */
export type HeaderOutput = {
    /**
     * Name
     */
    name: string;
    /**
     * Secret
     */
    secret: boolean;
    /**
     * Value
     */
    value?: string | null;
};
/**
 * Health
 */
export type Health = {
    /**
     * Connections
     */
    connections: Array<BrokenConnection>;
    /**
     * Triggers
     */
    triggers: Array<BrokenTrigger>;
};
/**
 * HitlBlocker
 */
export type HitlBlocker = {
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * Agent Name
     */
    agent_name?: string | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Description
     */
    description: string;
    /**
     * Status
     */
    status: string;
    /**
     * Task Id
     */
    task_id: string;
};
/**
 * ImportPreview
 *
 * What the wizard renders before the user commits to installing.
 */
export type ImportPreview = {
    bundle: BundleOutput;
    /**
     * Entities
     */
    entities?: Array<PreviewEntity>;
    /**
     * The install that already has the bundle's name, when that blocks the plan.
     */
    existing_install?: ExistingBundleInstall | null;
    /**
     * The install this plan updates; null when it creates one.
     */
    install?: BundleInstallRef | null;
    /**
     * Installable
     *
     * True when there are no blocking issues (setup may still be required).
     */
    installable: boolean;
    /**
     * Issues
     */
    issues?: Array<PreviewIssue>;
    /**
     * Plan Digest
     *
     * Names this plan: the bundle and what it does with each entity. Install takes it and refuses with 409 when the plan it would carry out is no longer this one. Null when there is no plan to install.
     */
    plan_digest?: string | null;
    /**
     * Setup
     */
    setup?: Array<SetupField>;
};
/**
 * InboxResponse
 */
export type InboxResponse = {
    /**
     * Items
     */
    items: Array<TaskWithAgent>;
    /**
     * Page
     */
    page: number;
    /**
     * Page Size
     */
    page_size: number;
    /**
     * Total
     */
    total: number;
};
/**
 * InputSecretValue
 *
 * Secret value submitted through the protected input endpoint.
 */
export type InputSecretValue = {
    /**
     * Secret Name
     */
    secret_name?: string | null;
    /**
     * Value
     */
    value: string;
};
/**
 * InstallAction
 */
export type InstallAction = 'created' | 'updated' | 'unchanged' | 'orphaned' | 'reused' | 'skipped';
/**
 * InstallRequest
 *
 * Install a canonical bundle by the plan analyze showed for it.
 */
export type InstallRequest = {
    bundle: BundleInput;
    /**
     * Install Id
     *
     * The install the plan was made for (the plan's install.id); null when the plan creates one. Another id, or an install written since the plan, is refused with 409.
     */
    install_id?: string | null;
    /**
     * Where the folder came from; informational.
     */
    origin?: BundleOrigin | null;
    /**
     * Plan Digest
     *
     * The plan_digest analyze returned for this bundle and these setup values: the plan the caller approved.
     */
    plan_digest: string;
    /**
     * Setup Values
     *
     * Values for the bundle's setup fields, keyed by setup field key.
     */
    setup_values?: {
        [key: string]: unknown;
    };
};
/**
 * InstallResult
 */
export type InstallResult = {
    /**
     * Bundle Name
     */
    bundle_name: string;
    /**
     * Entities
     */
    entities?: Array<InstalledEntity>;
    /**
     * Install Id
     *
     * The install this deploy wrote; pass it as into and install_id on the next deploy.
     */
    install_id?: string;
    /**
     * Installed Bundle Id
     */
    installed_bundle_id?: string | null;
    /**
     * Setup Values
     *
     * Non-secret setup values supplied to installs of this bundle, reused on redeploy.
     */
    setup_values?: {
        [key: string]: unknown;
    };
};
/**
 * InstalledEntity
 */
export type InstalledEntity = {
    action: InstallAction;
    /**
     * Detail
     */
    detail?: string | null;
    /**
     * Fingerprint
     *
     * sha256 of the resolved non-secret spec last applied; a redeploy diffs on it.
     */
    fingerprint?: string | null;
    /**
     * Id
     *
     * Created/reused entity id, when applicable.
     */
    id?: string | null;
    /**
     * Key
     */
    key: string;
    kind: EntityKind;
    /**
     * Model Id
     *
     * For an agent whose model is given by name: the model instance the name resolved to when the agent was last written.
     */
    model_id?: string | null;
    /**
     * Name
     */
    name: string;
    /**
     * Parts
     *
     * Ids of the sources and writers the bundle declared on a stream; a redeploy changes only these.
     */
    parts?: Array<string> | null;
};
/**
 * InvitationCreatedResponse
 *
 * Same as InvitationResponse plus the plaintext token, returned ONCE.
 */
export type InvitationCreatedResponse = {
    /**
     * Accepted At
     */
    accepted_at: string | null;
    /**
     * Accepted By User Id
     */
    accepted_by_user_id: string | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Email
     */
    email: string | null;
    email_delivery: InvitationEmailDelivery;
    /**
     * Expires At
     */
    expires_at: string;
    /**
     * Grants
     */
    grants?: Array<InvitationGrant>;
    /**
     * Id
     */
    id: string;
    /**
     * Invited By
     */
    invited_by: string;
    /**
     * Invited By Display Name
     */
    invited_by_display_name: string | null;
    /**
     * Status
     */
    status: string;
    /**
     * Token
     */
    token: string;
    /**
     * Whole Workspace
     *
     * False shares only the folders in grants.
     */
    whole_workspace?: boolean;
    /**
     * Workspace Id
     */
    workspace_id: string;
};
/**
 * InvitationEmailDelivery
 */
export type InvitationEmailDelivery = 'sent' | 'not_requested' | 'not_configured' | 'failed';
/**
 * InvitationPreviewBody
 */
export type InvitationPreviewBody = {
    /**
     * Token
     */
    token: string;
};
/**
 * InvitationPreviewResponse
 *
 * What an invitee is shown before joining: who asked, where to, until when.
 *
 * The caller is not a member yet, so nothing else about the workspace leaves
 * this endpoint. The inviter fields are nullable because the identity
 * provider may not resolve them; the client states that rather than guessing.
 */
export type InvitationPreviewResponse = {
    /**
     * Expires At
     */
    expires_at: string;
    /**
     * Inviter Display Name
     */
    inviter_display_name: string | null;
    /**
     * Inviter Email
     */
    inviter_email: string | null;
    /**
     * Workspace Name
     */
    workspace_name: string;
};
/**
 * InvitationResponse
 */
export type InvitationResponse = {
    /**
     * Accepted At
     */
    accepted_at: string | null;
    /**
     * Accepted By User Id
     */
    accepted_by_user_id: string | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Email
     */
    email: string | null;
    /**
     * Expires At
     */
    expires_at: string;
    /**
     * Grants
     */
    grants?: Array<InvitationGrant>;
    /**
     * Id
     */
    id: string;
    /**
     * Invited By
     */
    invited_by: string;
    /**
     * Invited By Display Name
     */
    invited_by_display_name: string | null;
    /**
     * Status
     */
    status: string;
    /**
     * Whole Workspace
     *
     * False shares only the folders in grants.
     */
    whole_workspace?: boolean;
    /**
     * Workspace Id
     */
    workspace_id: string;
};
/**
 * IssueSeverity
 */
export type IssueSeverity = 'block' | 'warn';
/**
 * MCPAuthConfigCreateRequest
 */
export type McpAuthConfigCreateRequest = {
    /**
     * Auth Type
     *
     * One of: api_key, bearer, oauth2
     */
    auth_type: string;
    /**
     * Config
     *
     * Non-sensitive config (header_name, token_url, client_id, scopes, …)
     */
    config?: {
        [key: string]: unknown;
    };
    /**
     * Credentials
     *
     * Sensitive credentials encrypted at rest (header_value, token, client_secret, …)
     */
    credentials?: {
        [key: string]: unknown;
    };
    /**
     * Description
     */
    description?: string | null;
    /**
     * Name
     *
     * Human-readable name for this auth config
     */
    name: string;
};
/**
 * MCPAuthConfigResponse
 */
export type McpAuthConfigResponse = {
    /**
     * Auth Type
     */
    auth_type: string;
    /**
     * Config
     */
    config: {
        [key: string]: unknown;
    };
    /**
     * Created At
     */
    created_at: string;
    /**
     * Description
     */
    description: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
    /**
     * Updated At
     */
    updated_at: string;
};
/**
 * MCPAuthConfigUpdateRequest
 */
export type McpAuthConfigUpdateRequest = {
    /**
     * Config
     */
    config?: {
        [key: string]: unknown;
    } | null;
    /**
     * Credentials
     */
    credentials?: {
        [key: string]: unknown;
    } | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Name
     */
    name?: string | null;
};
/**
 * MCPContainersHealthResponse
 */
export type McpContainersHealthResponse = {
    /**
     * Healthy
     */
    healthy: number;
    /**
     * Connections
     */
    connections: Array<McpConnectionHealth>;
    /**
     * Total
     */
    total: number;
};
/**
 * ConnectionConsumer
 *
 * An agent that has this connection attached, and which of its tools it enabled.
 */
export type ConnectionConsumer = {
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * Agent Name
     */
    agent_name: string;
    /**
     * Agent Slug
     */
    agent_slug?: string | null;
    /**
     * Confirm Tools
     */
    confirm_tools?: Array<string>;
    /**
     * Enabled Tools
     */
    enabled_tools?: Array<string> | null;
};
/**
 * MCPConnectionHealth
 *
 * One workload's health, as the calling workspace is entitled to see it.
 *
 * Deliberately just the verdict and its reason. The manager's own health body
 * is richer — container id, image, ports, the gateway path it serves the
 * workload on — and none of that is something a caller needs in order to learn
 * that a workload is up. It is dropped here rather than passed through, so the
 * endpoint cannot become a way to enumerate the data plane.
 */
export type McpConnectionHealth = {
    /**
     * Healthy
     */
    healthy: boolean;
    /**
     * Connection Id
     */
    connection_id: string;
    /**
     * Name
     */
    name?: string | null;
    /**
     * Status
     */
    status: string;
};
/**
 * ConnectionToolPolicies
 */
export type ConnectionToolPolicies = {
    /**
     * Tools
     */
    tools: Array<ConnectionToolPolicy>;
};
/**
 * ConnectionToolPoliciesOfConnection
 */
export type ConnectionToolPoliciesOfConnection = {
    /**
     * Connection Id
     */
    connection_id: string;
    /**
     * Kind
     */
    kind: 'mcp' | 'openapi';
    /**
     * Tools
     */
    tools: Array<ConnectionToolPolicy>;
};
/**
 * ConnectionToolPolicy
 *
 * One tool of a connection: its workspace default and the workspace's verdict on it.
 */
export type ConnectionToolPolicy = {
    /**
     * Default
     */
    default: 'allow' | 'approval' | 'deny';
    /**
     * Effective
     */
    effective: 'allow' | 'approval' | 'deny';
    /**
     * Name
     */
    name: string;
    /**
     * Reason
     */
    reason?: string | null;
};
/**
 * MCPServerConnectionCreateRequest
 */
export type McpServerConnectionCreateRequest = {
    instance: McpServerInstanceCreateWithoutSpec;
    server: McpServerCreate;
};
/**
 * MCPServerCreate
 *
 * Payload for creating an MCP server spec (catalog template).
 *
 * Either ``docker_image_url`` (for container-based servers) or
 * ``remote_url`` (for HTTP-based servers like GitHub Copilot) should be
 * supplied. ``env_schema`` describes the variables an instance built from
 * this spec needs to provide; secret entries (``isSecret: true``) are
 * routed through the secret manager rather than stored in plaintext.
 */
export type McpServerCreate = {
    /**
     * Cmd
     *
     * Custom command override for container CMD (e.g. switching between stdio and HTTP modes).
     */
    cmd?: Array<string> | null;
    /**
     * Description
     *
     * Short summary of what this MCP server provides.
     */
    description: string;
    /**
     * Docker Image Url
     *
     * Docker image URL for container-based MCP servers.
     */
    docker_image_url?: string | null;
    /**
     * Env Schema
     *
     * Environment-variable schema entries (KeyValueInput from the MCP registry). Each item has at least 'name' and 'description'; mark secrets with 'isSecret: true'.
     */
    env_schema?: Array<{
        [key: string]: unknown;
    }> | null;
    /**
     * Is Public
     *
     * If true, the spec is visible across workspaces.
     */
    is_public?: boolean;
    /**
     * Json Spec
     *
     * Raw ServerJSON spec as published by the MCP registry.
     */
    json_spec?: {
        [key: string]: unknown;
    } | null;
    /**
     * Name
     *
     * Human-readable MCP server name (unique per workspace).
     */
    name: string;
    /**
     * Registry Url
     *
     * Source registry URL the spec was imported from.
     */
    registry_url?: string | null;
    /**
     * Remote Url
     *
     * Remote endpoint URL for HTTP-based MCP servers.
     */
    remote_url?: string | null;
    /**
     * Tags
     *
     * Tags used for search and categorization.
     */
    tags?: Array<string>;
    /**
     * Version
     *
     * Semantic version of the MCP server spec.
     */
    version?: string;
};
/**
 * MCPServerInstanceCreate
 *
 * Payload for creating an MCP server instance.
 *
 * The instance's transport (url, docker or command) is the one its server
 * spec declares; the response carries it as ``transport``. ``json_spec``
 * carries the instance's own configuration, e.g.
 * ``{"environment": {...}, "env_vars": [...]}`` or ``{"headers": {...}}``;
 * transport keys in it are ignored.
 * For URL-type instances the service synchronously verifies the endpoint;
 * docker/command kick off background verification.
 */
export type McpServerInstanceCreate = {
    /**
     * Auth Config Id
     *
     * ID of an MCP auth config (OAuth/credentials) to attach.
     */
    auth_config_id?: string | null;
    /**
     * Context Secret
     *
     * URL instances only. Shared secret (at least 32 characters) AgentArea signs each tool call's context token with, so the server can trust which task, workspace and end user the call is for. Write-only: stored in the secret manager; the instance's json_spec shows context_signing: true instead.
     */
    context_secret?: string | null;
    /**
     * Run On
     *
     * Docker and command servers only. Where the server runs: platform (AgentArea), machine (the one dataplane_id names) or machines (whichever of the workspace's connected machines has the most free memory that covers the server's memory limit when it starts; never AgentArea). Omitted, a dataplane_id runs it on that machine, and none on AgentArea. machines needs the right to manage the workspace's machines. A change stops the running server; the next call starts it where the connection now says.
     */
    run_on?: 'platform' | 'machine' | 'machines' | null;
    /**
     * Dataplane Id
     *
     * Docker and command servers only. The workspace's machine (data plane) the server runs on, with run_on machine or none; null runs it on AgentArea. The caller must be allowed to manage that machine. A change stops the running server; the next call starts it where the connection now says.
     */
    dataplane_id?: string | null;
    /**
     * Description
     *
     * Optional human-readable description of the instance.
     */
    description?: string | null;
    /**
     * Json Spec
     *
     * Instance configuration (environment, env_vars, headers). Transport keys such as 'type' are ignored: the server spec declares the transport.
     */
    json_spec: {
        [key: string]: unknown;
    };
    /**
     * Name
     *
     * Display name for this MCP server instance (unique per workspace).
     */
    name: string;
    /**
     * Server Spec Id
     *
     * ID of an existing MCP server spec to derive defaults from (env_schema, secret routing, etc.).
     */
    server_spec_id: string;
};
/**
 * MCPServerInstanceCreateWithoutSpec
 */
export type McpServerInstanceCreateWithoutSpec = {
    /**
     * Auth Config Id
     */
    auth_config_id?: string | null;
    /**
     * Context Secret
     *
     * URL instances only. Shared secret (at least 32 characters) AgentArea signs each tool call's context token with, so the server can trust which task, workspace and end user the call is for. Write-only: stored in the secret manager; the instance's json_spec shows context_signing: true instead.
     */
    context_secret?: string | null;
    /**
     * Run On
     *
     * Docker and command servers only. Where the server runs: platform (AgentArea), machine (the one dataplane_id names) or machines (whichever of the workspace's connected machines has the most free memory that covers the server's memory limit when it starts; never AgentArea). Omitted, a dataplane_id runs it on that machine, and none on AgentArea. machines needs the right to manage the workspace's machines. A change stops the running server; the next call starts it where the connection now says.
     */
    run_on?: 'platform' | 'machine' | 'machines' | null;
    /**
     * Dataplane Id
     *
     * Docker and command servers only. The workspace's machine (data plane) the server runs on, with run_on machine or none; null runs it on AgentArea. The caller must be allowed to manage that machine. A change stops the running server; the next call starts it where the connection now says.
     */
    dataplane_id?: string | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Json Spec
     */
    json_spec?: {
        [key: string]: unknown;
    };
    /**
     * Name
     */
    name: string;
};
/**
 * MCPServerInstanceResponse
 */
export type McpServerInstanceResponse = {
    /**
     * Auth Config Id
     */
    auth_config_id?: string | string | null;
    /**
     * Cost
     */
    cost?: {
        [key: string]: unknown;
    } | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Run On
     *
     * Where the server runs: platform (AgentArea), machine (the one dataplane_id names) or machines (whichever of the workspace's machines has the most free memory that covers the server's memory limit when it starts).
     */
    run_on?: 'platform' | 'machine' | 'machines';
    /**
     * Dataplane Id
     *
     * The workspace's machine (data plane) the server runs on; null when it runs on AgentArea.
     */
    dataplane_id?: string | null;
    /**
     * Description
     */
    description: string | null;
    /**
     * Events
     */
    events?: {
        [key: string]: unknown;
    } | null;
    /**
     * Id
     */
    id: string;
    /**
     * Is Owner
     */
    is_owner?: boolean;
    /**
     * Json Spec
     */
    json_spec: {
        [key: string]: unknown;
    };
    /**
     * Last Dispatch
     */
    last_dispatch?: {
        [key: string]: unknown;
    } | null;
    /**
     * Managed By
     */
    managed_by?: string | null;
    /**
     * Name
     */
    name: string;
    /**
     * Personal
     */
    personal?: boolean;
    /**
     * Server Spec Id
     */
    server_spec_id: string;
    /**
     * Slug
     *
     * An app's name in its links; null for a connection that opens by its id only.
     */
    slug?: string | null;
    /**
     * Tools
     */
    tools?: Array<{
        [key: string]: unknown;
    }> | null;
    transport: McpTransport;
    /**
     * Updated At
     */
    updated_at: string;
    /**
     * Verification
     */
    verification: {
        [key: string]: unknown;
    };
};
/**
 * MCPServerInstanceUpdate
 *
 * Patch payload for an MCP server instance. All fields optional — unset = unchanged.
 */
export type McpServerInstanceUpdate = {
    /**
     * Context Secret
     *
     * URL instances only. Shared secret (at least 32 characters) AgentArea signs each tool call's context token with, so the server can trust which task, workspace and end user the call is for. Write-only: stored in the secret manager; the instance's json_spec shows context_signing: true instead. Send null to remove it.
     */
    context_secret?: string | null;
    /**
     * Cost
     *
     * What a call of this connection costs, set by a member on a connection the workspace pays for: a rate (per call or per unit), a field of the response, or free (wiki ADR-0038 §2.3). It wins over the connector's declaration. Send null to go back to the connector's.
     */
    cost?: {
        [key: string]: unknown;
    } | null;
    /**
     * Run On
     *
     * Docker and command servers only. Where the server runs: platform (AgentArea), machine (the one dataplane_id names) or machines (whichever of the workspace's connected machines has the most free memory that covers the server's memory limit when it starts; never AgentArea). Omitted, a dataplane_id runs it on that machine and null on AgentArea. machines needs the right to manage the workspace's machines. A change stops the running server; the next call starts it where the connection now says.
     */
    run_on?: 'platform' | 'machine' | 'machines' | null;
    /**
     * Dataplane Id
     *
     * Docker and command servers only. The workspace's machine (data plane) the server runs on, with run_on machine or none; null moves it back to AgentArea. The caller must be allowed to manage that machine. A change stops the running server; the next call starts it where the connection now says.
     */
    dataplane_id?: string | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Json Spec
     */
    json_spec?: {
        [key: string]: unknown;
    };
    /**
     * Name
     */
    name?: string;
};
/**
 * MCPServerResponse
 */
export type McpServerResponse = {
    /**
     * Cmd
     */
    cmd: Array<string> | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Description
     */
    description: string;
    /**
     * Docker Image Url
     */
    docker_image_url?: string | null;
    /**
     * Env Schema
     */
    env_schema: Array<{
        [key: string]: unknown;
    }>;
    /**
     * Id
     */
    id: string;
    /**
     * Is Public
     */
    is_public: boolean;
    /**
     * Json Spec
     */
    json_spec?: {
        [key: string]: unknown;
    } | null;
    /**
     * Name
     */
    name: string;
    /**
     * Registry Item Id
     */
    registry_item_id?: string | null;
    /**
     * Registry Url
     */
    registry_url?: string | null;
    /**
     * Remote Url
     */
    remote_url?: string | null;
    /**
     * Slug
     */
    slug: string;
    /**
     * Status
     */
    status: string;
    /**
     * Tags
     */
    tags: Array<string>;
    /**
     * Updated At
     */
    updated_at: string;
    /**
     * Version
     */
    version: string;
};
/**
 * MCPServerUpdate
 *
 * Patch payload for an MCP server spec. All fields optional — unset = unchanged.
 */
export type McpServerUpdate = {
    /**
     * Cmd
     */
    cmd?: Array<string> | null;
    /**
     * Description
     */
    description?: string;
    /**
     * Docker Image Url
     */
    docker_image_url?: string | null;
    /**
     * Env Schema
     */
    env_schema?: Array<{
        [key: string]: unknown;
    }>;
    /**
     * Is Public
     */
    is_public?: boolean;
    /**
     * Json Spec
     */
    json_spec?: {
        [key: string]: unknown;
    } | null;
    /**
     * Name
     */
    name?: string;
    /**
     * Registry Url
     */
    registry_url?: string | null;
    /**
     * Remote Url
     */
    remote_url?: string | null;
    /**
     * Status
     *
     * Lifecycle status of the spec (e.g. 'active', 'deprecated').
     */
    status?: string;
    /**
     * Tags
     */
    tags?: Array<string>;
    /**
     * Version
     */
    version?: string;
};
/**
 * MCPTransport
 *
 * How a connection is reached: the instance's ``transport`` column, set once at creation.
 */
export type McpTransport = 'url' | 'docker' | 'command' | 'bundle' | 'page';
/**
 * ConnectionsToolPolicies
 */
export type ConnectionsToolPolicies = {
    /**
     * Connections
     */
    connections: Array<ConnectionToolPoliciesOfConnection>;
};
/**
 * MPPConfigSchema
 */
export type MppConfigSchema = {
    /**
     * Chain Id
     */
    chain_id?: number | null;
    /**
     * Currency
     */
    currency?: string | null;
    /**
     * Decimals
     */
    decimals?: number;
    /**
     * Payment Method Types
     */
    payment_method_types?: Array<string>;
    /**
     * Recipient
     */
    recipient?: string | null;
    /**
     * Rpc Url
     */
    rpc_url?: string | null;
    /**
     * Session Budget Usd
     */
    session_budget_usd: number | string;
    /**
     * Stripe Profile Id
     */
    stripe_profile_id?: string | null;
};
/**
 * McpInstanceAssociationBody
 *
 * Attach an instance, or replace how an attached one is served.
 */
export type McpInstanceAssociationBody = {
    /**
     * Allowed Tools
     */
    allowed_tools?: Array<string> | null;
    /**
     * Id
     */
    id: string;
    /**
     * Namespace Prefix
     */
    namespace_prefix?: string | null;
};
/**
 * McpToolPermission
 *
 * A single MCP tool the agent may call.
 *
 * Replaces the old ``list[Any]`` for ``allowed_tools`` (the former FIXME).
 * ``requires_user_confirmation`` is transport only: the API translates it into
 * an agent-scoped approval policy rule and does not persist it here, so it is
 * ``None`` at rest and reconstituted from rules on read.
 */
export type McpToolPermission = {
    /**
     * Requires User Confirmation
     */
    requires_user_confirmation?: boolean | null;
    /**
     * Tool Name
     */
    tool_name: string;
};
/**
 * MemberRemovalPendingResponse
 *
 * The membership has ended; its graph access is still being revoked.
 */
export type MemberRemovalPendingResponse = {
    /**
     * Status
     */
    status?: 'revocation_pending';
};
/**
 * MemberResponse
 */
export type MemberResponse = {
    /**
     * Access
     *
     * all: the person reads every folder of the workspace; selected: only the folders shared with them.
     */
    access?: 'all' | 'selected';
    /**
     * Display Name
     */
    display_name: string | null;
    /**
     * Email
     */
    email: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Invitation Id
     */
    invitation_id: string | null;
    /**
     * Is Owner
     */
    is_owner: boolean;
    /**
     * Joined At
     */
    joined_at: string | null;
    /**
     * Picture
     *
     * The http(s) address of the person's photo, from their sign-in provider.
     */
    picture?: string | null;
    /**
     * User Id
     */
    user_id: string;
    /**
     * Workspace Id
     */
    workspace_id: string;
};
/**
 * ModelInstanceBulkCreateRequest
 */
export type ModelInstanceBulkCreateRequest = {
    /**
     * Items
     */
    items: Array<ModelInstanceCreate>;
};
/**
 * ModelInstanceBulkCreateResponse
 */
export type ModelInstanceBulkCreateResponse = {
    /**
     * Failed
     */
    failed: Array<ModelInstanceBulkFailure>;
    /**
     * Failed Count
     */
    failed_count: number;
    /**
     * Succeeded
     */
    succeeded: Array<ModelInstanceResponse>;
    /**
     * Succeeded Count
     */
    succeeded_count: number;
};
/**
 * ModelInstanceBulkFailure
 */
export type ModelInstanceBulkFailure = {
    /**
     * Error
     */
    error: string;
    /**
     * Index
     */
    index: number;
    /**
     * Model Spec Id
     */
    model_spec_id: string;
};
/**
 * ModelInstanceCreate
 */
export type ModelInstanceCreate = {
    /**
     * Description
     */
    description?: string | null;
    /**
     * Is Public
     */
    is_public?: boolean;
    /**
     * Model Spec Id
     */
    model_spec_id: string;
    /**
     * Name
     */
    name: string;
    /**
     * Provider Config Id
     */
    provider_config_id: string;
};
/**
 * ModelInstanceResponse
 */
export type ModelInstanceResponse = {
    /**
     * Config Name
     */
    config_name?: string | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Description
     */
    description: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Is Active
     */
    is_active: boolean;
    /**
     * Is Public
     */
    is_public: boolean;
    /**
     * Managed By
     */
    managed_by?: string | null;
    /**
     * Model Display Name
     */
    model_display_name?: string | null;
    model_kind?: ModelKind | null;
    /**
     * Model Name
     */
    model_name?: string | null;
    /**
     * Model Spec Id
     */
    model_spec_id: string;
    /**
     * Name
     */
    name: string;
    /**
     * Provider Config Id
     */
    provider_config_id: string;
    /**
     * Provider Icon Url
     */
    provider_icon_url?: string | null;
    /**
     * Provider Key
     */
    provider_key?: string | null;
    /**
     * Provider Name
     */
    provider_name?: string | null;
    /**
     * Tags
     */
    tags?: Array<string>;
    /**
     * Updated At
     */
    updated_at: string;
};
/**
 * ModelInstanceTestRequest
 */
export type ModelInstanceTestRequest = {
    /**
     * Model Spec Id
     */
    model_spec_id: string;
    /**
     * Provider Config Id
     */
    provider_config_id: string;
    /**
     * Test Message
     */
    test_message?: string | null;
};
/**
 * ModelInstanceTestResponse
 */
export type ModelInstanceTestResponse = {
    /**
     * Cost
     */
    cost?: string | null;
    /**
     * Currency
     */
    currency?: 'USD';
    /**
     * Error Type
     */
    error_type?: string | null;
    /**
     * Message
     */
    message: string;
    /**
     * Model Name
     */
    model_name?: string | null;
    /**
     * Provider Type
     */
    provider_type?: string | null;
    /**
     * Response Content
     */
    response_content?: string | null;
    /**
     * Success
     */
    success: boolean;
    /**
     * Tokens Used
     */
    tokens_used?: number | null;
};
/**
 * ModelKind
 *
 * What a model produces, which decides every surface it may be bound to.
 *
 * An agent's main model is ``chat``; the media toolset takes ``image`` and
 * ``video``; the decide toolset and decision-backed trigger conditions take
 * ``decision``. A model has exactly one kind.
 */
export type ModelKind = 'chat' | 'embedding' | 'image' | 'video' | 'decision';
/**
 * ModelSpecCreate
 */
export type ModelSpecCreate = {
    /**
     * Cache Creation Input Cost Per Token
     */
    cache_creation_input_cost_per_token?: number | string | null;
    /**
     * Cached Input Cost Per Token
     */
    cached_input_cost_per_token?: number | string | null;
    /**
     * Context Window
     */
    context_window?: number | null;
    /**
     * Default Context Strategy
     */
    default_context_strategy?: string | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Display Name
     */
    display_name: string;
    /**
     * Input Cost Per Token
     */
    input_cost_per_token?: number | string | null;
    /**
     * Is Active
     */
    is_active?: boolean;
    kind?: ModelKind;
    /**
     * Max Output Tokens
     */
    max_output_tokens?: number | null;
    /**
     * Model Name
     */
    model_name: string;
    /**
     * Output Cost Per Image
     */
    output_cost_per_image?: number | string | null;
    /**
     * Output Cost Per Token
     */
    output_cost_per_token?: number | string | null;
    /**
     * Output Cost Per Video Per Second
     */
    output_cost_per_video_per_second?: number | string | null;
    /**
     * Provider Spec Id
     */
    provider_spec_id: string;
};
/**
 * ModelSpecUpdate
 */
export type ModelSpecUpdate = {
    /**
     * Cache Creation Input Cost Per Token
     */
    cache_creation_input_cost_per_token?: number | string | null;
    /**
     * Cached Input Cost Per Token
     */
    cached_input_cost_per_token?: number | string | null;
    /**
     * Context Window
     */
    context_window?: number | null;
    /**
     * Default Context Strategy
     */
    default_context_strategy?: string | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Display Name
     */
    display_name?: string | null;
    /**
     * Input Cost Per Token
     */
    input_cost_per_token?: number | string | null;
    /**
     * Is Active
     */
    is_active?: boolean | null;
    /**
     * Max Output Tokens
     */
    max_output_tokens?: number | null;
    /**
     * Output Cost Per Image
     */
    output_cost_per_image?: number | string | null;
    /**
     * Output Cost Per Token
     */
    output_cost_per_token?: number | string | null;
    /**
     * Output Cost Per Video Per Second
     */
    output_cost_per_video_per_second?: number | string | null;
};
/**
 * MoveWorkspaceFileRequest
 */
export type MoveWorkspaceFileRequest = {
    /**
     * Destination
     */
    destination: string;
    /**
     * Source
     */
    source: string;
};
/**
 * MovedFileResponse
 */
export type MovedFileResponse = {
    /**
     * Destination
     */
    destination: string;
    /**
     * Moved
     */
    moved: number;
    /**
     * Source
     */
    source: string;
};
/**
 * NetworkEdge
 */
export type NetworkEdge = {
    /**
     * Id
     */
    id: string;
    /**
     * Relation
     */
    relation: string;
    /**
     * Source
     */
    source: string;
    /**
     * Target
     */
    target: string;
};
/**
 * NetworkNode
 */
export type NetworkNode = {
    /**
     * Id
     */
    id: string;
    /**
     * Label
     */
    label: string;
    /**
     * Metadata
     */
    metadata?: {
        [key: string]: unknown;
    };
    /**
     * Status
     */
    status?: string | null;
    /**
     * Type
     */
    type: 'agent' | 'mcp_instance' | 'openapi_connection' | 'skill' | 'trigger';
};
/**
 * NetworkPeopleAccessResponse
 */
export type NetworkPeopleAccessResponse = {
    /**
     * Access
     */
    access: Array<NetworkPersonAgentAccess>;
    /**
     * Complete
     */
    complete: boolean;
    /**
     * Decision Source
     */
    decision_source?: 'agent_edge_admission';
    /**
     * Directory Status
     */
    directory_status?: 'available' | 'disabled';
    /**
     * People
     */
    people: Array<NetworkPerson>;
    /**
     * Total Agents
     */
    total_agents: number;
    /**
     * Total People
     */
    total_people: number | null;
    /**
     * Workspace Id
     */
    workspace_id: string;
};
/**
 * NetworkPerson
 */
export type NetworkPerson = {
    /**
     * Display Name
     */
    display_name?: string | null;
    /**
     * Email
     */
    email?: string | null;
    /**
     * User Id
     */
    user_id: string;
};
/**
 * NetworkPersonAgentAccess
 */
export type NetworkPersonAgentAccess = {
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * Allowed
     */
    allowed: boolean;
    /**
     * Reason
     */
    reason: string;
    /**
     * User Id
     */
    user_id: string;
};
/**
 * NetworkTopologyResponse
 */
export type NetworkTopologyResponse = {
    /**
     * Deployment Mode
     */
    deployment_mode?: string;
    /**
     * Edges
     */
    edges: Array<NetworkEdge>;
    /**
     * Governance
     */
    governance: Array<GovernanceOverlay>;
    /**
     * Nodes
     */
    nodes: Array<NetworkNode>;
};
/**
 * OAuthAuthorizeRequest
 *
 * Start a sign-in for one MCP instance or one catalog API.
 *
 * ``auto`` signs a connection connected with its own OAuth app in with that
 * app again; else it uses the operator's platform app when one serves the
 * provider, else registers AgentArea with it (RFC 7591). ``custom`` uses an
 * OAuth app the workspace registered with the provider, and overrides any.
 */
export type OAuthAuthorizeRequest = {
    /**
     * Catalog Item Id
     *
     * Catalog API to connect; the connection is created by this request.
     */
    catalog_item_id?: string | null;
    /**
     * Client Id
     */
    client_id?: string | null;
    /**
     * Client Id Secret Id
     *
     * Existing user-owned workspace secret containing the OAuth client ID.
     */
    client_id_secret_id?: string | null;
    /**
     * Client Secret
     */
    client_secret?: string | null;
    /**
     * Client Secret Secret Id
     *
     * Existing user-owned workspace secret containing the OAuth client secret.
     */
    client_secret_secret_id?: string | null;
    /**
     * Credential Mode
     */
    credential_mode?: 'auto' | 'custom';
    /**
     * Instance Id
     *
     * MCP instance to sign in to.
     */
    instance_id?: string | null;
    /**
     * Openapi Connection Id
     *
     * API connection made from the catalog, to sign in again.
     */
    openapi_connection_id?: string | null;
    /**
     * Return To
     */
    return_to?: string;
    /**
     * Scopes
     *
     * Scopes to ask for, among the preflight's `scopes`; omitted asks for its `default_scopes`.
     */
    scopes?: Array<string> | null;
};
/**
 * OAuthAuthorizeResponse
 */
export type OAuthAuthorizeResponse = {
    /**
     * Authorize Url
     */
    authorize_url: string;
    /**
     * Connection Id
     */
    connection_id: string;
};
/**
 * OAuthInstallation
 */
export type OAuthInstallation = {
    /**
     * Account
     */
    account: string;
    /**
     * Account Type
     *
     * Organization or User
     */
    account_type: string;
    /**
     * Id
     */
    id: number;
    /**
     * Repository Selection
     *
     * all or selected: what the installation itself reaches
     */
    repository_selection: string;
};
/**
 * OAuthInstallationsResponse
 */
export type OAuthInstallationsResponse = {
    /**
     * Installations
     */
    installations: Array<OAuthInstallation>;
};
/**
 * OAuthInstallationRepository
 */
export type OAuthInstallationRepository = {
    /**
     * Full Name
     */
    full_name: string;
    /**
     * Name
     */
    name: string;
    /**
     * Private
     */
    private: boolean;
};
/**
 * OAuthInstallationRepositoriesResponse
 */
export type OAuthInstallationRepositoriesResponse = {
    /**
     * Repositories
     */
    repositories: Array<OAuthInstallationRepository>;
};
/**
 * OAuthInstallationBinding
 *
 * The installation a connection's calls are limited to.
 */
export type OAuthInstallationBinding = {
    /**
     * Account
     *
     * Login of the account (organization or user) the installation belongs to
     */
    account: string;
    /**
     * Installation Id
     */
    installation_id: number;
    /**
     * Repositories
     *
     * Names of the repositories the token is limited to; null for every repository of the installation
     */
    repositories: Array<string> | null;
};
/**
 * OAuthInstallationBindingRequest
 */
export type OAuthInstallationBindingRequest = {
    /**
     * Installation Id
     *
     * Installation to bind to; null returns the connection to the user's token
     */
    installation_id: number | null;
    /**
     * Instance Id
     *
     * MCP instance to bind
     */
    instance_id?: string | null;
    /**
     * Openapi Connection Id
     *
     * API connection to bind
     */
    openapi_connection_id?: string | null;
    /**
     * Repositories
     *
     * Repository names to limit the token to; null or empty for every repository of the installation
     */
    repositories?: Array<string> | null;
};
/**
 * OAuthInstallationBindingResponse
 */
export type OAuthInstallationBindingResponse = {
    /**
     * Installation Binding
     */
    installation_binding: OAuthInstallationBinding | null;
};
/**
 * OAuthFinishRequest
 */
export type OAuthFinishRequest = {
    /**
     * Token
     */
    token: string;
};
/**
 * OAuthFinishResponse
 */
export type OAuthFinishResponse = {
    /**
     * Location
     */
    location: string;
};
/**
 * OAuthLinkCreateRequest
 */
export type OAuthLinkCreateRequest = {
    /**
     * Access Control
     *
     * Access control level: workspace | public
     */
    access_control?: string;
    /**
     * Expires In Days
     *
     * Optional link expiry in days
     */
    expires_in_days?: number | null;
    /**
     * Mcp Instance Id
     */
    mcp_instance_id: string;
    /**
     * Provider Config
     *
     * OAuth provider config: provider, auth_url, token_url, client_id, scopes, …
     */
    provider_config?: {
        [key: string]: unknown;
    };
};
/**
 * OAuthLinkResponse
 */
export type OAuthLinkResponse = {
    /**
     * Access Control
     */
    access_control: string;
    /**
     * Access Count
     */
    access_count: number;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Expires At
     */
    expires_at: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Is Active
     */
    is_active: boolean;
    /**
     * Last Accessed At
     */
    last_accessed_at: string | null;
    /**
     * Mcp Instance Id
     */
    mcp_instance_id: string;
    /**
     * Token
     */
    token: string;
};
/**
 * OAuthPreflightResponse
 *
 * What the UI needs before it can offer Connect.
 *
 * ``ready`` — Connect runs unattended, with the client ``credential_source``
 * names: the operator's ``platform`` app, one registered ``dynamic``-ally, or
 * the ``custom`` app the connection was connected with, signed in with again.
 * ``oauth_app_required`` — ask for a client ID/secret first.
 * ``unsupported`` — this cannot be authorized with OAuth; ``detail`` says why.
 */
export type OAuthPreflightResponse = {
    /**
     * Authorization Endpoint
     */
    authorization_endpoint?: string | null;
    /**
     * Client Id
     */
    client_id?: string | null;
    /**
     * Connected
     */
    connected: boolean;
    /**
     * Credential Source
     */
    credential_source?: 'platform' | 'dynamic' | 'custom' | null;
    /**
     * Default Scopes
     */
    default_scopes?: Array<string>;
    /**
     * Detail
     */
    detail?: string;
    /**
     * Install Url
     *
     * Install page of the platform OAuth app the connection's credential was minted through, where the user picks what the app may reach (a GitHub App's repositories). Null for any other credential.
     */
    install_url?: string | null;
    /**
     * Installation Binding
     *
     * The GitHub App installation the connection's calls are limited to; null when it uses the user's token.
     */
    installation_binding?: OAuthInstallationBinding | null;
    /**
     * Installation Binding Available
     *
     * The connection signed in through a platform GitHub App with installation tokens, so it can be bound to one of its installations.
     */
    installation_binding_available?: boolean;
    /**
     * Issuer
     */
    issuer?: string | null;
    /**
     * Redirect Uri
     */
    redirect_uri: string;
    /**
     * Scopes
     */
    scopes?: Array<string>;
    /**
     * Status
     */
    status: 'ready' | 'oauth_app_required' | 'unsupported';
};
/**
 * OpenAPIConnectionAssociationBody
 *
 * Attach an OpenAPI connection, or replace how an attached one is served.
 */
export type OpenApiConnectionAssociationBody = {
    /**
     * Allowed Tools
     */
    allowed_tools?: Array<string> | null;
    /**
     * Id
     */
    id: string;
    /**
     * Namespace Prefix
     */
    namespace_prefix?: string | null;
};
/**
 * OpenAPIConnectionCreate
 *
 * Payload for creating an OpenAPI connection.
 *
 * The connection ties a base URL (where requests are sent) to an
 * OpenAPI 3.x specification (which is parsed eagerly into a tool list).
 * Provide either ``spec_url`` or ``spec_content`` — not both required.
 */
export type OpenApiConnectionCreate = {
    /**
     * Auth Config Id
     *
     * Optional MCPAuthConfig UUID for OAuth2 token rotation. When set, tokens are minted/refreshed on the connection's behalf.
     */
    auth_config_id?: string | null;
    /**
     * Base Url
     *
     * Base URL for API requests, e.g. 'https://api.example.com'. The path may hold '{name}' placeholders filled from url_variables, e.g. 'https://api.telegram.org/bot{token}'.
     */
    base_url: string;
    /**
     * Custom Headers
     *
     * Custom HTTP headers attached to every request. Non-safe headers (e.g. Authorization) are stored encrypted in the secret manager.
     */
    custom_headers?: Array<HeaderInput> | null;
    /**
     * Custom Query Params
     *
     * Query parameters attached to every request, e.g. an API key the upstream takes as '?api_key='. Secret values are stored encrypted in the secret manager.
     */
    custom_query_params?: Array<QueryParamInput> | null;
    /**
     * Description
     *
     * Optional human-readable summary of what this API exposes.
     */
    description?: string | null;
    /**
     * Name
     *
     * Display name for the connection (unique per workspace).
     */
    name: string;
    /**
     * Spec Content
     *
     * Inline OpenAPI 3.x spec as a JSON object. Use instead of ``spec_url`` when the spec host is unreachable from the API.
     */
    spec_content?: {
        [key: string]: unknown;
    } | null;
    /**
     * Spec Url
     *
     * URL to an OpenAPI 3.x JSON or YAML spec. The spec is fetched and parsed eagerly at create time so the connection is ready for use.
     */
    spec_url?: string | null;
    /**
     * Url Variables
     *
     * Secret values for the '{name}' placeholders in the base URL path, one per placeholder. Stored encrypted in the secret manager.
     */
    url_variables?: Array<UrlVariableInput> | null;
};
/**
 * OpenAPIConnectionResponse
 */
export type OpenApiConnectionResponse = {
    /**
     * Auth Config Id
     */
    auth_config_id?: string | null;
    /**
     * Available Tools
     */
    available_tools: Array<OpenApiToolResponse>;
    /**
     * Base Url
     */
    base_url: string | null;
    /**
     * Can Edit
     *
     * Whether the caller may change this connection: the graph's can_write on it, and never for a connection the platform manages.
     */
    can_edit?: boolean;
    /**
     * Can Manage
     *
     * Whether the caller may delete this connection: the graph's can_manage on it, and never for a connection the platform manages.
     */
    can_manage?: boolean;
    /**
     * Cost
     */
    cost?: {
        [key: string]: unknown;
    } | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Custom Headers
     */
    custom_headers?: Array<HeaderOutput> | null;
    /**
     * Custom Query Params
     */
    custom_query_params?: Array<QueryParamOutput> | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Icon Url
     *
     * Logo of the catalog item the connection was made from; null for one made by hand.
     */
    icon_url?: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Is Owner
     */
    is_owner?: boolean;
    /**
     * Last Dispatch
     */
    last_dispatch?: {
        [key: string]: unknown;
    } | null;
    /**
     * Managed By
     */
    managed_by?: string | null;
    /**
     * Name
     */
    name: string;
    /**
     * Personal
     */
    personal?: boolean;
    /**
     * Registry Item Id
     */
    registry_item_id?: string | null;
    /**
     * Spec Url
     */
    spec_url?: string | null;
    /**
     * Status
     */
    status: string;
    /**
     * Updated At
     */
    updated_at: string;
    /**
     * Url Variables
     */
    url_variables?: Array<string> | null;
    /**
     * Accounts
     *
     * Whose accounts calls go through: the workspace's one, or each end user's own.
     */
    accounts?: 'workspace' | 'end_user';
};
/**
 * OpenAPIConnectionUpdate
 *
 * Patch payload for an OpenAPI connection. All fields optional — unset = unchanged.
 */
export type OpenApiConnectionUpdate = {
    /**
     * Auth Config Id
     *
     * Optional MCPAuthConfig UUID for OAuth2 token rotation.
     */
    auth_config_id?: string | null;
    /**
     * Base Url
     */
    base_url?: string | null;
    /**
     * Cost
     *
     * What a call of this connection costs, set by a member on a connection the workspace pays for: a rate (per call or per unit), a field of the response, or free (wiki ADR-0038 §2.3). It wins over the connector's declaration. Send null to go back to the connector's.
     */
    cost?: {
        [key: string]: unknown;
    } | null;
    /**
     * Custom Headers
     *
     * Replace the full custom-header set. Pass [] to clear all. Secret values are stored encrypted in the secret manager.
     */
    custom_headers?: Array<HeaderInput> | null;
    /**
     * Custom Query Params
     *
     * Replace the full query-parameter set. Pass [] to clear all. An empty value for a secret parameter keeps the one already stored under that name.
     */
    custom_query_params?: Array<QueryParamInput> | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Name
     */
    name?: string | null;
    /**
     * Spec Content
     */
    spec_content?: {
        [key: string]: unknown;
    } | null;
    /**
     * Spec Url
     */
    spec_url?: string | null;
    /**
     * Url Variables
     *
     * Replace the full URL-variable set; must match the base URL's placeholders. Pass [] to clear all. Values are stored encrypted.
     */
    url_variables?: Array<UrlVariableInput> | null;
};
/**
 * OpenAPIToolResponse
 */
export type OpenApiToolResponse = {
    /**
     * Description
     */
    description: string;
    /**
     * Inputschema
     */
    inputSchema: {
        [key: string]: unknown;
    };
    /**
     * Name
     */
    name: string;
};
/**
 * OutcomeResponse
 */
export type OutcomeResponse = {
    /**
     * Created At
     */
    created_at: string;
    /**
     * Derived Event Ids
     *
     * Events a forward wrote into its output streams, in output-stream order.
     */
    derived_event_ids: Array<string>;
    /**
     * Event Id
     */
    event_id: string;
    /**
     * Reason
     */
    reason: string | null;
    /**
     * Score
     */
    score: number | null;
    /**
     * Subscription Id
     */
    subscription_id: string;
    /**
     * Subscription Kind
     */
    subscription_kind: string;
    /**
     * Task Id
     */
    task_id: string | null;
    /**
     * Trigger Id
     */
    trigger_id: string | null;
    /**
     * Verdict
     *
     * reacted, skipped, error, or batched while it waits in an open batch
     */
    verdict: string;
};
/**
 * PaginatedPaymentsResponse
 */
export type PaginatedPaymentsResponse = {
    /**
     * Items
     */
    items: Array<PaymentRecordResponse>;
    /**
     * Page
     */
    page: number;
    /**
     * Page Size
     */
    page_size: number;
    /**
     * Total
     */
    total: number;
};
/**
 * PaginatedResponse[MCPServerResponse]
 */
export type PaginatedResponseMcpServerResponse = {
    /**
     * Has Next
     */
    has_next: boolean;
    /**
     * Items
     */
    items: Array<McpServerResponse>;
    /**
     * Page
     */
    page: number;
    /**
     * Page Size
     */
    page_size: number;
    /**
     * Total
     */
    total: number;
};
/**
 * PaginatedResponse[SkillResponse]
 */
export type PaginatedResponseSkillResponse = {
    /**
     * Has Next
     */
    has_next: boolean;
    /**
     * Items
     */
    items: Array<SkillResponse>;
    /**
     * Page
     */
    page: number;
    /**
     * Page Size
     */
    page_size: number;
    /**
     * Total
     */
    total: number;
};
/**
 * PaymentRecordResponse
 */
export type PaymentRecordResponse = {
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * Amount Usd
     */
    amount_usd: string;
    /**
     * Created At
     */
    created_at?: string | null;
    /**
     * Error Message
     */
    error_message?: string | null;
    /**
     * Execution Id
     */
    execution_id: string;
    /**
     * Id
     */
    id: string;
    /**
     * Protocol
     */
    protocol: string;
    /**
     * Protocol Metadata
     */
    protocol_metadata?: {
        [key: string]: unknown;
    } | null;
    /**
     * Recipient
     */
    recipient: string;
    /**
     * Status
     */
    status: string;
    /**
     * Tool Call Id
     */
    tool_call_id: string;
    /**
     * Tool Name
     */
    tool_name: string;
    /**
     * Tx Hash
     */
    tx_hash?: string | null;
};
/**
 * PendingEscalationResponse
 */
export type PendingEscalationResponse = {
    /**
     * Escalation Id
     */
    escalation_id: string;
    /**
     * Tool Args
     */
    tool_args: {
        [key: string]: unknown;
    };
    /**
     * Tool Call Id
     */
    tool_call_id: string;
    /**
     * Tool Name
     */
    tool_name: string;
};
/**
 * PlannedUpload
 */
export type PlannedUpload = {
    /**
     * Error
     */
    error?: string | null;
    /**
     * Expires In
     */
    expires_in?: number | null;
    /**
     * Headers
     */
    headers?: {
        [key: string]: string;
    } | null;
    /**
     * Method
     */
    method?: string | null;
    /**
     * Path
     */
    path: string;
    /**
     * Status
     */
    status: 'unchanged' | 'upload' | 'error';
    /**
     * Upload Url
     */
    upload_url?: string | null;
};
/**
 * PlatformToolsetAssociationBody
 *
 * Attach a platform toolset, or replace the methods an attached one leaves out.
 */
export type PlatformToolsetAssociationBody = {
    /**
     * Disabled Methods
     */
    disabled_methods?: Array<string> | null;
    /**
     * Name
     */
    name: string;
};
/**
 * PlatformToolsetMethod
 */
export type PlatformToolsetMethod = {
    /**
     * Description
     */
    description: string;
    /**
     * Display Name
     */
    display_name: string;
    /**
     * Effect
     */
    effect?: 'read' | 'write' | 'destructive' | 'privileged' | null;
    /**
     * Name
     */
    name: string;
};
/**
 * PlatformToolsetResponse
 *
 * A platform toolset a client can carry.
 */
export type PlatformToolsetResponse = {
    /**
     * Description
     */
    description: string;
    /**
     * Display Name
     */
    display_name: string;
    /**
     * Methods
     */
    methods: Array<PlatformToolsetMethod>;
    /**
     * Name
     */
    name: string;
};
/**
 * PolicyDocument
 *
 * Source policy document stored per scope.
 */
export type PolicyDocument = {
    approval?: ApprovalPolicy | null;
    budget?: BudgetPolicyInput | null;
    content_safety?: ContentSafetyPolicy | null;
    execution?: ExecutionLimitsPolicy | null;
    tokens?: TokenPolicy | null;
    tools?: ToolsPolicy | null;
};
/**
 * PolicyEffect
 *
 * What a rule does when it applies.
 */
export type PolicyEffect = 'allow' | 'deny' | 'cap' | 'approval' | 'safety' | 'egress';
/**
 * PolicyRuleCreateRequest
 *
 * Request body for creating a policy rule.
 */
export type PolicyRuleCreateRequest = {
    /**
     * Condition
     */
    condition?: string | null;
    effect: PolicyEffect;
    /**
     * Enabled
     */
    enabled?: boolean;
    /**
     * Params
     */
    params?: {
        [key: string]: unknown;
    };
    /**
     * Priority
     */
    priority?: number;
    /**
     * Subject Id
     */
    subject_id: string;
    subject_type: PolicySubjectType;
    /**
     * Target
     */
    target: string;
};
/**
 * PolicyRuleResponse
 *
 * Serialized policy rule returned to clients.
 */
export type PolicyRuleResponse = {
    /**
     * Condition
     */
    condition?: string | null;
    effect: PolicyEffect;
    /**
     * Enabled
     */
    enabled: boolean;
    /**
     * Id
     */
    id: string;
    /**
     * Params
     */
    params: {
        [key: string]: unknown;
    };
    /**
     * Priority
     */
    priority: number;
    /**
     * Subject Id
     */
    subject_id: string;
    subject_type: PolicySubjectType;
    /**
     * Target
     */
    target: string;
};
/**
 * PolicyRuleUpdateRequest
 *
 * Request body for partially updating a policy rule.
 */
export type PolicyRuleUpdateRequest = {
    /**
     * Condition
     */
    condition?: string | null;
    effect?: PolicyEffect | null;
    /**
     * Enabled
     */
    enabled?: boolean | null;
    /**
     * Params
     */
    params?: {
        [key: string]: unknown;
    } | null;
    /**
     * Priority
     */
    priority?: number | null;
    /**
     * Subject Id
     */
    subject_id?: string | null;
    subject_type?: PolicySubjectType | null;
    /**
     * Target
     */
    target?: string | null;
};
/**
 * PolicySubjectType
 *
 * The kind of subject a rule binds to.
 */
export type PolicySubjectType = 'workspace' | 'agent' | 'user' | 'group';
/**
 * PresetSkillResponse
 *
 * A catalog skill a preset attaches; attaching it installs it into the workspace.
 */
export type PresetSkillResponse = {
    /**
     * Description
     */
    description?: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
};
/**
 * PresignUploadRequest
 */
export type PresignUploadRequest = {
    /**
     * Content Type
     */
    content_type: string;
    /**
     * Filename
     */
    filename: string;
    /**
     * Sha256
     */
    sha256: string;
    /**
     * Size
     */
    size: number;
};
/**
 * PresignUploadResponse
 */
export type PresignUploadResponse = {
    /**
     * Expires In
     */
    expires_in: number;
    /**
     * Ref
     */
    ref: string;
    /**
     * Upload Url
     */
    upload_url: string;
};
/**
 * PreviewApproval
 *
 * An approval policy that binds an agent, as the agent's plan line shows it.
 */
export type PreviewApproval = {
    /**
     * Approvers
     *
     * Approvers by email or name; empty is whoever may act on the run.
     */
    approvers: Array<string>;
    /**
     * Policy
     */
    policy: string;
    /**
     * Target
     */
    target: string;
    /**
     * Workspace
     *
     * A workspace policy, binding every agent.
     */
    workspace: boolean;
};
/**
 * PreviewEntity
 *
 * One thing the package will (or won't) create.
 */
export type PreviewEntity = {
    /**
     * Approvals
     *
     * On an agent: the approval policies that bind it.
     */
    approvals?: Array<PreviewApproval>;
    /**
     * Detail
     */
    detail?: string | null;
    /**
     * Key
     */
    key: string;
    kind: EntityKind;
    /**
     * Name
     */
    name: string;
    status: EntityStatus;
};
/**
 * PreviewIssue
 *
 * A problem found while analyzing the package.
 */
export type PreviewIssue = {
    /**
     * Code
     *
     * Set on issues a client acts on: bundle_exists, bundle_install_not_found, bundle_install_ambiguous.
     */
    code?: string | null;
    /**
     * Entity Key
     */
    entity_key?: string | null;
    /**
     * Message
     */
    message: string;
    severity: IssueSeverity;
};
/**
 * PricingCurrencyResponse
 */
export type PricingCurrencyResponse = {
    /**
     * Currency
     */
    currency: string;
};
/**
 * PrincipalResponse
 */
export type PrincipalResponse = {
    /**
     * Display Name
     */
    display_name?: string | null;
    /**
     * Email
     */
    email?: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Picture
     *
     * The http(s) address of the person's photo, from their sign-in provider.
     */
    picture?: string | null;
    type: PrincipalType;
};
/**
 * PrincipalType
 *
 * What kind of thing an id refers to.
 */
export type PrincipalType = 'user' | 'agent' | 'platform';
/**
 * Processing
 */
export type Processing = {
    /**
     * Errors
     */
    errors: number;
    /**
     * Reacted
     *
     * Subscriptions whose reaction is recorded.
     */
    reacted: number;
    /**
     * Skipped
     */
    skipped: number;
    status: ProcessingStatus;
    /**
     * Subscribers
     *
     * Subscriptions the router matched; null until it routed the event.
     */
    subscribers: number | null;
    /**
     * Tasks
     */
    tasks?: Array<ProcessingTask>;
};
/**
 * ProcessingStatus
 */
export type ProcessingStatus = 'queued' | 'processing' | 'handled' | 'error' | 'no_handlers' | 'skipped';
/**
 * ProcessingTask
 */
export type ProcessingTask = {
    /**
     * Id
     */
    id: string;
    /**
     * Status
     */
    status: string;
};
/**
 * ProcessorCreate
 */
export type ProcessorCreate = {
    /**
     * Code
     *
     * Python defining def process(event: dict) -> list[dict] | None. Each returned dict is {stream, kind, data, key?}: stream is an output stream's id or name, kind the new event's kind, data its body. Return None or [] to write nothing. No secrets: the code gets none and every reader of the stream sees it.
     */
    code: string;
    /**
     * Which events the code runs on; empty runs it on every event.
     */
    event_filter?: EventFilter;
    /**
     * Output Stream Ids
     *
     * Streams the code may write to; never the input.
     */
    output_stream_ids: Array<string>;
};
/**
 * ProcessorUpdate
 */
export type ProcessorUpdate = {
    /**
     * Code
     *
     * Python defining def process(event: dict) -> list[dict] | None. Each returned dict is {stream, kind, data, key?}: stream is an output stream's id or name, kind the new event's kind, data its body. Return None or [] to write nothing. No secrets: the code gets none and every reader of the stream sees it.
     */
    code?: string | null;
    /**
     * New filter; null keeps it.
     */
    event_filter?: EventFilter | null;
    /**
     * Output Stream Ids
     *
     * New output streams; null keeps them.
     */
    output_stream_ids?: Array<string> | null;
};
/**
 * ProjectAgentRef
 */
export type ProjectAgentRef = {
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
};
/**
 * ProjectCreate
 *
 * Payload for creating a project.
 *
 * A project is a workspace-scoped container that groups skills, agents,
 * MCP server instances, and uploaded files under a shared identity and
 * optional parent project.
 */
export type ProjectCreate = {
    /**
     * Description
     *
     * Short summary of the project's purpose.
     */
    description?: string | null;
    /**
     * Instructions
     *
     * System-level instructions or notes shared across the project's agents.
     */
    instructions?: string | null;
    /**
     * Name
     *
     * Human-readable project name (unique per workspace).
     */
    name: string;
    /**
     * Parent Project Id
     *
     * UUID of the parent project, if this is a sub-project.
     */
    parent_project_id?: string | null;
};
/**
 * ProjectFileDownloadResponse
 */
export type ProjectFileDownloadResponse = {
    /**
     * Path
     */
    path: string;
    /**
     * Url
     */
    url: string;
};
/**
 * ProjectFileInfo
 */
export type ProjectFileInfo = {
    /**
     * Last Modified
     */
    last_modified?: string | null;
    /**
     * Path
     */
    path: string;
    /**
     * Size
     */
    size: number;
};
/**
 * ProjectFileListResponse
 */
export type ProjectFileListResponse = {
    /**
     * Files
     */
    files: Array<ProjectFileInfo>;
    /**
     * Directories
     */
    directories: Array<string>;
};
/**
 * ProjectMcpInstanceRef
 */
export type ProjectMcpInstanceRef = {
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
    /**
     * Shared
     *
     * Shared into this folder: whoever holds an app role here may open it. Set on GET of one project.
     */
    shared?: boolean;
    /**
     * Access
     *
     * What the caller may do with it: none, read-only tools, or every tool. Set on GET of one project.
     */
    access?: 'none' | 'read_only' | 'full';
};
/**
 * ProjectResponse
 */
export type ProjectResponse = {
    /**
     * Agents
     */
    agents?: Array<ProjectAgentRef>;
    /**
     * Can Manage
     */
    can_manage?: boolean;
    /**
     * Can Write
     */
    can_write?: boolean;
    /**
     * Created By
     */
    created_by: string;
    /**
     * Description
     */
    description: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Instructions
     */
    instructions: string | null;
    /**
     * Last Activity At
     *
     * When a file of the folder last changed; null when none has.
     */
    last_activity_at?: string | null;
    /**
     * Mcp Instances
     */
    mcp_instances?: Array<ProjectMcpInstanceRef>;
    /**
     * Connections
     *
     * Every connection linked to the folder, whatever its kind.
     */
    connections?: Array<ProjectConnectionRef>;
    /**
     * Name
     */
    name: string;
    /**
     * Parent Project Id
     */
    parent_project_id: string | null;
    /**
     * Skills
     */
    skills?: Array<ProjectSkillRef>;
    /**
     * Workspace Id
     */
    workspace_id: string;
};
/**
 * ProjectSkillRef
 */
export type ProjectSkillRef = {
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
};
/**
 * ProjectUpdate
 *
 * Patch payload for a project. All fields optional — unset = unchanged.
 */
export type ProjectUpdate = {
    /**
     * Description
     *
     * New project description.
     */
    description?: string | null;
    /**
     * Instructions
     *
     * New project-level instructions.
     */
    instructions?: string | null;
    /**
     * Name
     *
     * New project name.
     */
    name?: string;
    /**
     * Parent Project Id
     *
     * New parent project UUID, or null to detach.
     */
    parent_project_id?: string | null;
};
/**
 * ProviderConfigCreate
 *
 * Payload for creating an LLM provider configuration.
 */
export type ProviderConfigCreate = {
    /**
     * Api Key
     *
     * Secret API key for the provider. Stored encrypted in the secret manager; never returned in responses. May be empty for proxies that accept keyless traffic — the backend suppresses the Authorization header when this is empty.
     */
    api_key?: string | null;
    /**
     * Api Key Secret Id
     *
     * Use an existing workspace secret as the API key instead of supplying one here. Mutually exclusive with api_key. The secret keeps its own lifecycle: several configurations may share it, and it cannot be deleted while any of them still points at it.
     */
    api_key_secret_id?: string | null;
    /**
     * Description
     *
     * Optional human-readable description of this configuration.
     */
    description?: string | null;
    /**
     * Endpoint Url
     *
     * Optional custom endpoint URL (e.g. for self-hosted or proxied providers). Leave unset to use the provider's default.
     */
    endpoint_url?: string | null;
    /**
     * Is Public
     *
     * If True, the configuration is visible to all workspace members; otherwise it is scoped to the creator.
     */
    is_public?: boolean;
    /**
     * Name
     *
     * Human-readable label for this provider configuration.
     */
    name: string;
    /**
     * Provider Spec Id
     *
     * UUID of the provider specification (e.g. OpenAI, Anthropic) this configuration targets. Look up via list_specs.
     */
    provider_spec_id: string;
};
/**
 * ProviderConfigResponse
 */
export type ProviderConfigResponse = {
    /**
     * Created At
     */
    created_at: string;
    /**
     * Created By
     */
    created_by: string;
    /**
     * Endpoint Url
     */
    endpoint_url: string | null;
    /**
     * Has Credential
     *
     * The configuration holds a stored key or sign-in. Never the credential itself.
     */
    has_credential: boolean;
    /**
     * Id
     */
    id: string;
    /**
     * Is Active
     */
    is_active: boolean;
    /**
     * Is Public
     */
    is_public: boolean;
    /**
     * Managed By
     */
    managed_by?: string | null;
    /**
     * Model Instance Ids
     */
    model_instance_ids?: Array<string>;
    /**
     * Name
     */
    name: string;
    /**
     * Provider Spec Id
     */
    provider_spec_id: string;
    /**
     * Provider Spec Key
     */
    provider_spec_key?: string | null;
    /**
     * Provider Spec Name
     */
    provider_spec_name?: string | null;
    /**
     * Requires Api Key
     */
    requires_api_key?: boolean;
    /**
     * Updated At
     */
    updated_at: string;
    /**
     * Workspace Id
     */
    workspace_id: string;
};
/**
 * ProviderConfigUpdate
 *
 * Patch payload for an existing provider configuration. Unset = unchanged.
 */
export type ProviderConfigUpdate = {
    /**
     * Api Key
     *
     * New API key. Replaces the previously stored secret. Send an empty string to clear the key for keyless custom endpoints.
     */
    api_key?: string | null;
    /**
     * Api Key Secret Id
     *
     * Point this configuration at an existing workspace secret instead. Mutually exclusive with api_key.
     */
    api_key_secret_id?: string | null;
    /**
     * Description
     *
     * New description for the configuration.
     */
    description?: string | null;
    /**
     * Endpoint Url
     *
     * New endpoint URL, or empty string to clear.
     */
    endpoint_url?: string | null;
    /**
     * Is Active
     *
     * Activate or deactivate the configuration.
     */
    is_active?: boolean | null;
    /**
     * Is Public
     *
     * Toggle workspace-wide visibility.
     */
    is_public?: boolean | null;
    /**
     * Name
     *
     * New human-readable label for the configuration.
     */
    name?: string | null;
};
/**
 * ProviderSpecResponse
 */
export type ProviderSpecResponse = {
    /**
     * Auth
     *
     * How a configuration authenticates: bearer, api_key_header, none, or chatgpt (a ChatGPT sign-in instead of a key)
     */
    auth: string;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Description
     */
    description: string | null;
    /**
     * Icon
     */
    icon: string | null;
    /**
     * Icon Url
     */
    icon_url: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Is Builtin
     */
    is_builtin: boolean;
    /**
     * Is First Party
     */
    is_first_party: boolean;
    /**
     * Name
     */
    name: string;
    /**
     * Provider Key
     */
    provider_key: string;
    /**
     * Provider Type
     */
    provider_type: string;
    /**
     * Updated At
     */
    updated_at: string;
};
/**
 * ProviderSpecWithModelsResponse
 */
export type ProviderSpecWithModelsResponse = {
    /**
     * Auth
     *
     * How a configuration authenticates: bearer, api_key_header, none, or chatgpt (a ChatGPT sign-in instead of a key)
     */
    auth: string;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Description
     */
    description: string | null;
    /**
     * Icon
     */
    icon: string | null;
    /**
     * Icon Url
     */
    icon_url: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Is Builtin
     */
    is_builtin: boolean;
    /**
     * Is First Party
     */
    is_first_party: boolean;
    /**
     * Models
     */
    models: Array<AgentareaApiApiV1ProviderSpecsModelSpecResponse>;
    /**
     * Name
     */
    name: string;
    /**
     * Provider Key
     */
    provider_key: string;
    /**
     * Provider Type
     */
    provider_type: string;
    /**
     * Updated At
     */
    updated_at: string;
};
/**
 * QueryParamInput
 *
 * One query parameter sent with every request of an OpenAPI connection.
 *
 * A secret value (an API key the upstream takes as ``?api_key=``) is stored
 * encrypted in the secret manager and never returned. A configured parameter
 * wins over a same-named one the agent passes.
 */
export type QueryParamInput = {
    /**
     * Name
     *
     * Query parameter name. Allowed characters: letters, digits, '-', '_', '.', '[', ']'.
     */
    name: string;
    /**
     * Secret
     *
     * Store the value encrypted and never return it. Set false for plain values.
     */
    secret?: boolean;
    /**
     * Value
     *
     * Parameter value, URL-encoded when sent. On update, an empty value for a secret parameter keeps the value already stored under that name.
     */
    value?: string;
};
/**
 * QueryParamOutput
 *
 * Query parameter metadata returned in API responses (secret values are masked).
 */
export type QueryParamOutput = {
    /**
     * Name
     */
    name: string;
    /**
     * Secret
     */
    secret: boolean;
    /**
     * Value
     */
    value?: string | null;
};
/**
 * RegistryCreate
 */
export type RegistryCreate = {
    /**
     * Description
     */
    description?: string | null;
    /**
     * Mode
     *
     * 'mirror' copies content at sync; 'upstream' keeps only the index
     */
    mode?: 'mirror' | 'upstream';
    /**
     * Name
     *
     * Human-readable registry name
     */
    name: string;
    /**
     * Recommendation Priority
     *
     * Ordering weight for the 'recommended' catalog sort; lower comes first. Keeps a curated system catalog ahead of a bulk/community mirror. Omit to take the platform default.
     */
    recommendation_priority?: number | null;
    /**
     * Registry Type
     *
     * Catalog entity type: one of ('mcp_servers', 'skills', 'llm_providers', 'llm_models', 'agents', 'bundles', 'source_types')
     */
    registry_type: string;
    /**
     * Source Path
     *
     * GitHub sources: the folder whose skill folders are indexed
     */
    source_path?: string | null;
    /**
     * Source Ref
     *
     * GitHub sources: branch, tag or commit to read
     */
    source_ref?: string | null;
    /**
     * Source Type
     *
     * Source mode: 'url', 'github', 'api', or platform-managed 'managed'
     */
    source_type: string;
    /**
     * Source Url
     *
     * Registry source URL; omitted when source_type is 'managed'
     */
    source_url?: string | null;
    /**
     * Trust
     *
     * Trust label on every catalog card
     */
    trust?: 'official' | 'verified' | 'community' | 'private';
};
/**
 * RegistryItemResponse
 */
export type RegistryItemResponse = {
    /**
     * Category
     */
    category?: string | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Description
     */
    description: string | null;
    /**
     * External Id
     */
    external_id: string;
    /**
     * Featured
     */
    featured?: boolean;
    /**
     * Hosting
     */
    hosting?: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Installed Entity Id
     */
    installed_entity_id: string | null;
    /**
     * Installed Version
     */
    installed_version: string | null;
    /**
     * Name
     */
    name: string;
    pricing?: CatalogItemPricingResponse | null;
    /**
     * Registry Id
     */
    registry_id: string;
    /**
     * Registry Mode
     */
    registry_mode?: 'mirror' | 'upstream' | null;
    /**
     * Registry Name
     */
    registry_name?: string | null;
    /**
     * Registry Scope
     */
    registry_scope?: 'platform' | 'workspace' | null;
    /**
     * Registry Trust
     */
    registry_trust: 'official' | 'verified' | 'community' | 'private';
    /**
     * Spec
     */
    spec: {
        [key: string]: unknown;
    };
    /**
     * Tags
     */
    tags: Array<string>;
    /**
     * Update Available
     */
    update_available: boolean;
    /**
     * Updated At
     */
    updated_at: string;
    /**
     * Version
     */
    version: string | null;
    /**
     * Workspace Connections
     */
    workspace_connections?: Array<CatalogConnection> | null;
};
/**
 * RegistryResponse
 */
export type RegistryResponse = {
    /**
     * Created At
     */
    created_at: string;
    /**
     * Credentials Secret Id
     */
    credentials_secret_id?: string | null;
    /**
     * Description
     */
    description: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Is Active
     */
    is_active: boolean;
    /**
     * Item Count
     */
    item_count: number;
    /**
     * Last Sync Error
     */
    last_sync_error: string | null;
    /**
     * Last Synced At
     */
    last_synced_at: string | null;
    /**
     * Mode
     */
    mode: 'mirror' | 'upstream';
    /**
     * Name
     */
    name: string;
    /**
     * Recommendation Priority
     */
    recommendation_priority: number;
    /**
     * Registry Type
     */
    registry_type: string;
    /**
     * Scope
     */
    scope: 'platform' | 'workspace';
    /**
     * Source Path
     */
    source_path?: string | null;
    /**
     * Source Ref
     */
    source_ref?: string | null;
    /**
     * Source Type
     */
    source_type: string;
    /**
     * Source Url
     */
    source_url: string;
    /**
     * Trust
     */
    trust: 'official' | 'verified' | 'community' | 'private';
    /**
     * Updated At
     */
    updated_at: string;
    /**
     * Workspace Id
     */
    workspace_id?: string | null;
};
/**
 * RegistryUpdate
 */
export type RegistryUpdate = {
    /**
     * Description
     */
    description?: string | null;
    /**
     * Is Active
     */
    is_active?: boolean | null;
    /**
     * Mode
     */
    mode?: 'mirror' | 'upstream' | null;
    /**
     * Name
     */
    name?: string | null;
    /**
     * Recommendation Priority
     */
    recommendation_priority?: number | null;
    /**
     * Source Url
     */
    source_url?: string | null;
    /**
     * Trust
     */
    trust?: 'official' | 'verified' | 'community' | 'private' | null;
};
/**
 * RelationshipItem
 */
export type RelationshipItem = {
    /**
     * Direct
     */
    direct: boolean;
    /**
     * Fanout
     */
    fanout?: number | null;
    /**
     * Namespace
     */
    namespace: string;
    /**
     * Object
     */
    object: string;
    /**
     * Object Name
     */
    object_name: string;
    /**
     * Relation
     */
    relation: string;
    /**
     * Subject
     */
    subject: string;
    /**
     * Subject Kind
     */
    subject_kind: 'agent' | 'user' | 'workspace';
    /**
     * Subject Name
     */
    subject_name: string;
};
/**
 * RelationshipWriteRequest
 */
export type RelationshipWriteRequest = {
    /**
     * Namespace
     */
    namespace: string;
    /**
     * Object
     */
    object: string;
    /**
     * Relation
     */
    relation: string;
    /**
     * Subject Id
     */
    subject_id?: string | null;
    subject_set?: SubjectSetBody | null;
};
/**
 * RelationshipsResponse
 */
export type RelationshipsResponse = {
    /**
     * Count
     */
    count: number;
    /**
     * Relationships
     */
    relationships: Array<RelationshipItem>;
};
/**
 * ResolveHop
 */
export type ResolveHop = {
    /**
     * Color
     */
    color: string;
    /**
     * Id
     */
    id: string;
    /**
     * Kind
     */
    kind: string;
    /**
     * Name
     */
    name: string;
};
/**
 * ResolvePath
 */
export type ResolvePath = {
    /**
     * Hops
     */
    hops: Array<ResolveHop>;
    /**
     * Relation
     */
    relation: string;
    /**
     * Rels
     */
    rels: Array<string>;
};
/**
 * ResolveRequest
 */
export type ResolveRequest = {
    /**
     * Resource Id
     */
    resource_id: string;
    /**
     * Resource Kind
     */
    resource_kind: 'skill' | 'collection' | 'mcp' | 'agent';
    /**
     * Subject Id
     */
    subject_id: string;
};
/**
 * ResolveResponse
 */
export type ResolveResponse = {
    /**
     * Allowed
     */
    allowed: boolean;
    /**
     * Effective Relation
     */
    effective_relation: string | null;
    /**
     * Paths
     */
    paths: Array<ResolvePath>;
    /**
     * Verb
     */
    verb: string;
};
/**
 * RestoredFileResponse
 */
export type RestoredFileResponse = {
    /**
     * Archived Current
     *
     * Trash path of the file that occupied `path` and was archived to make room for the restore; null when the path was free.
     */
    archived_current?: string | null;
    /**
     * Path
     */
    path: string;
    /**
     * Restored From
     */
    restored_from: string;
};
/**
 * RunExecutionConfig
 *
 * Caller-requested execution ceiling; governance may only tighten it.
 */
export type RunExecutionConfig = {
    /**
     * Max Model Turns
     *
     * Maximum LLM/model turns requested for this run.
     */
    max_model_turns: number;
};
/**
 * RuntimeUsage
 *
 * What the workspace's runtime used this month; quantities, never a price.
 */
export type RuntimeUsage = {
    /**
     * Cpu Core Hours
     */
    cpu_core_hours: string;
    /**
     * Memory Gib Hours
     */
    memory_gib_hours: string;
    /**
     * Storage Gib
     */
    storage_gib: string;
};
/**
 * SandboxFileItem
 */
export type SandboxFileItem = {
    /**
     * Path
     */
    path: string;
};
/**
 * SandboxFileListResponse
 */
export type SandboxFileListResponse = {
    /**
     * Items
     */
    items: Array<SandboxFileItem>;
    /**
     * Total
     */
    total: number;
};
/**
 * SandboxListResponse
 */
export type SandboxListResponse = {
    /**
     * Items
     */
    items: Array<SandboxSummary>;
    /**
     * Total
     */
    total: number;
};
/**
 * SandboxResources
 */
export type SandboxResources = {
    /**
     * Cpu
     */
    cpu: string;
    /**
     * Memory
     */
    memory: string;
};
/**
 * SandboxSummary
 */
export type SandboxSummary = {
    /**
     * Created At
     */
    created_at: string;
    /**
     * Expires At
     */
    expires_at: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Isolation
     */
    isolation: string;
    /**
     * Provider
     */
    provider: string;
    resources: SandboxResources;
    /**
     * State
     */
    state: string;
    /**
     * Task Id
     */
    task_id: string;
};
/**
 * Schedule
 */
export type Schedule = {
    /**
     * Frequent
     */
    frequent: Array<FrequentSchedule>;
    /**
     * Horizon Days
     */
    horizon_days: number;
    /**
     * Runs
     */
    runs: Array<ScheduledRun>;
};
/**
 * ScheduleTaskCreate
 *
 * A task to run once, at a time the caller picks.
 */
export type ScheduleTaskCreate = {
    /**
     * Attachments
     */
    attachments?: Array<string> | null;
    /**
     * Description
     */
    description: string;
    /**
     * End User Id
     *
     * The caller's own id for the end user this task runs for. Only API keys and service clients may set it.
     */
    end_user_id?: string | null;
    execution?: RunExecutionConfig | null;
    /**
     * Metadata
     *
     * Trusted task metadata for tool servers, e.g. {"chatId": "..."}. At most 4096 bytes of JSON. Only API keys and service clients may set it.
     */
    metadata?: {
        [key: string]: unknown;
    } | null;
    /**
     * Parameters
     */
    parameters?: {
        [key: string]: unknown;
    };
    /**
     * Project Id
     */
    project_id?: string | null;
    /**
     * Requires Human Approval
     */
    requires_human_approval?: boolean | null;
    /**
     * Scheduled At
     */
    scheduled_at: string;
    /**
     * Steps
     *
     * The steps this task is made of, done by the agents they name; what the last ones give is the task's result. The task's agent then does none of the work: it revises a result the task's check sent back and answers messages into the task.
     */
    steps?: Array<TaskStep> | null;
    task_policy?: PolicyDocument | null;
    /**
     * POSTed on task.completed, task.failed and task.cancelled with the task's total_cost, tokens_used, end_user_id and metadata. Only API keys and service clients may set it.
     */
    webhook?: TaskWebhook | null;
    /**
     * Connection Accounts
     *
     * Which of the end user's connected accounts the task works through, where they connected several. Needs end_user_id; only API keys and service clients may set it.
     */
    connection_accounts?: Array<string> | null;
};
/**
 * ScheduledRun
 *
 * One upcoming run: a cron trigger firing or a task booked for later.
 *
 * Exactly one of `trigger_id` and `task_id` is set.
 */
export type ScheduledRun = {
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * Agent Name
     */
    agent_name?: string | null;
    /**
     * Fires At
     */
    fires_at: string;
    /**
     * Task Id
     */
    task_id?: string | null;
    /**
     * Title
     */
    title: string;
    /**
     * Trigger Id
     */
    trigger_id?: string | null;
};
/**
 * ScopedSpendCap
 *
 * A cap on part of the spend: one kind, client, connection, tool of a connection or of agentarea/llm, or model.
 *
 * ``model`` counts only the lines of the model of that name. ``category`` counts only model (``llm``) or tool (``tools``) lines. ``period``
 * ``run`` sums the run's own lines; absent, the calendar month's. ``own_agent``
 * narrows it further to the calling agent's lines: the rule was bound to that
 * agent; ``own_user`` to those of the person the run runs as. ``currency`` is the cap's currency, the billing currency when absent; it
 * sums only lines in it. Absent fields are left out of the snapshot, so a cap
 * that sets none serializes as it did before they existed.
 */
export type ScopedSpendCapInput = {
    /**
     * Amount Usd
     */
    amount_usd: number | string;
    /**
     * Category
     */
    category?: 'llm' | 'tools' | null;
    /**
     * Client Id
     */
    client_id?: string | null;
    /**
     * Connection Id
     */
    connection_id?: string | null;
    /**
     * Currency
     */
    currency?: string | null;
    /**
     * Model
     */
    model?: string | null;
    /**
     * Own Agent
     */
    own_agent?: boolean;
    /**
     * Own User
     */
    own_user?: boolean;
    /**
     * Period
     */
    period?: 'run' | null;
    /**
     * Tool
     */
    tool?: string | null;
};
/**
 * ScopedSpendCap
 *
 * A cap on part of the spend: one kind, client, connection, tool of a connection or of agentarea/llm, or model.
 *
 * ``model`` counts only the lines of the model of that name. ``category`` counts only model (``llm``) or tool (``tools``) lines. ``period``
 * ``run`` sums the run's own lines; absent, the calendar month's. ``own_agent``
 * narrows it further to the calling agent's lines: the rule was bound to that
 * agent; ``own_user`` to those of the person the run runs as. ``currency`` is the cap's currency, the billing currency when absent; it
 * sums only lines in it. Absent fields are left out of the snapshot, so a cap
 * that sets none serializes as it did before they existed.
 */
export type ScopedSpendCapOutput = {
    /**
     * Amount Usd
     */
    amount_usd: string;
    /**
     * Category
     */
    category?: 'llm' | 'tools' | null;
    /**
     * Client Id
     */
    client_id?: string | null;
    /**
     * Connection Id
     */
    connection_id?: string | null;
    /**
     * Currency
     */
    currency?: string | null;
    /**
     * Model
     */
    model?: string | null;
    /**
     * Own Agent
     */
    own_agent?: boolean;
    /**
     * Own User
     */
    own_user?: boolean;
    /**
     * Period
     */
    period?: 'run' | null;
    /**
     * Tool
     */
    tool?: string | null;
};
/**
 * SecretConsumer
 */
export type SecretConsumer = {
    /**
     * Consumer Id
     *
     * Id of the using entity.
     */
    consumer_id: string;
    /**
     * Consumer Type
     *
     * Kind of thing using the secret, e.g. provider_config.
     */
    consumer_type: string;
    /**
     * Field
     *
     * Which slot on that entity — a header name, an env var.
     */
    field: string;
};
/**
 * SecretCreate
 */
export type SecretCreate = {
    /**
     * Description
     */
    description?: string | null;
    /**
     * Name
     *
     * 2-64 characters: lowercase letters, digits, '-' and '_', starting and ending with a letter or digit. Prefixes the platform uses for its own secrets are rejected.
     */
    name: string;
    /**
     * Value
     *
     * Stored encrypted; never returned.
     */
    value: string;
};
/**
 * SecretDescriptionUpdate
 */
export type SecretDescriptionUpdate = {
    /**
     * Description
     */
    description?: string | null;
};
/**
 * SecretOwner
 *
 * The connection a managed secret belongs to.
 */
export type SecretOwner = {
    /**
     * Field
     *
     * Which slot on the owner this fills — an env var, a header name.
     */
    field?: string | null;
    /**
     * Id
     *
     * Its id, for deep-linking to it.
     */
    id: string;
    /**
     * Name
     *
     * Its display name, or null when the owner no longer exists.
     */
    name?: string | null;
    /**
     * Type
     *
     * Kind of owner, e.g. mcp_instance or provider_config.
     */
    type: string;
};
/**
 * SecretRef
 *
 * A workspace secret named instead of its value; the value stays where it is.
 */
export type SecretRef = {
    /**
     * Secret Id
     */
    secret_id: string;
};
/**
 * SecretResponse
 *
 * A secret's metadata. The value is never part of this.
 */
export type SecretResponse = {
    /**
     * Created At
     */
    created_at?: string | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Name
     *
     * Unique within the workspace.
     */
    name: string;
    /**
     * Set when a connection holds this secret on the user's behalf. Such a secret is read-only here and is changed through its owner.
     */
    owner?: SecretOwner | null;
    /**
     * Updated At
     */
    updated_at?: string | null;
    /**
     * Used By
     */
    used_by?: Array<SecretConsumer>;
};
/**
 * SecretValueUpdate
 */
export type SecretValueUpdate = {
    /**
     * Value
     *
     * Replaces the stored value.
     */
    value: string;
};
/**
 * Senders
 *
 * Which senders a source with an ``admission`` lets through to its agent.
 *
 * ``owner``: only whoever added the source, once their account is linked.
 * ``members``: anyone linked whom the graph lets run the agent.
 * ``ids``: exactly these accounts at the provider, linked or not; the owner
 * answers for them, so their runs are the owner's.
 * ``anyone``: anyone who can write to the bot, linked or not.
 *
 * Outside a private chat a run is always the agent's, never the sender's own.
 */
export type Senders = {
    /**
     * Allow
     */
    allow: 'owner' | 'members' | 'ids' | 'anyone';
    /**
     * Ids
     */
    ids?: Array<string>;
};
/**
 * SetupField
 *
 * A single value the user must provide before the package can run.
 *
 * This is the generalized analogue of a Claude plugin ``userConfig`` entry
 * and mirrors the existing MCP ``env_schema`` (KeyValueInput) shape.
 */
export type SetupField = {
    /**
     * Default
     */
    default?: unknown | null;
    /**
     * Help
     *
     * Help text shown beneath the field.
     */
    help?: string | null;
    /**
     * Key
     *
     * Stable identifier referenced via ${setup.key}.
     */
    key: string;
    /**
     * Label
     *
     * Human-readable label rendered in the form.
     */
    label: string;
    /**
     * Max
     *
     * Upper bound for type='number'.
     */
    max?: number | null;
    /**
     * Min
     *
     * Lower bound for type='number'.
     */
    min?: number | null;
    /**
     * Options
     *
     * Choices for type='select'.
     */
    options?: Array<string> | null;
    /**
     * Required
     */
    required?: boolean;
    type?: SetupFieldType;
};
/**
 * SetupFieldType
 *
 * Input widget / storage hint for a setup field.
 */
export type SetupFieldType = 'secret' | 'string' | 'number' | 'boolean' | 'select';
/**
 * SkillContentResponse
 *
 * Skill content response model.
 */
export type SkillContentResponse = {
    /**
     * Content
     */
    content: string;
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
};
/**
 * SkillCreateRequest
 *
 * Request to create a skill.
 */
export type SkillCreateRequest = {
    /**
     * Content
     *
     * Raw markdown content
     */
    content?: string | null;
    /**
     * Description
     *
     * Optional description override
     */
    description?: string | null;
    /**
     * Github Url
     *
     * GitHub repository URL
     */
    github_url?: string | null;
    /**
     * Name
     *
     * Optional name override
     */
    name?: string | null;
};
/**
 * SkillFileResponse
 *
 * Skill file info response model.
 */
export type SkillFileResponse = {
    /**
     * Path
     */
    path: string;
    /**
     * Size
     */
    size: number;
    /**
     * Url
     */
    url?: string | null;
};
/**
 * SkillFilesResponse
 *
 * Skill files list response model.
 */
export type SkillFilesResponse = {
    /**
     * Files
     */
    files: Array<SkillFileResponse>;
    /**
     * Skill Id
     */
    skill_id: string;
};
/**
 * SkillMemberAddRequest
 *
 * Request to add a child skill member.
 */
export type SkillMemberAddRequest = {
    /**
     * Child Skill Id
     *
     * ID of the child skill to add
     */
    child_skill_id: string;
    /**
     * Dependencies
     *
     * IDs of sibling children that must run before this one
     */
    dependencies?: Array<string>;
    /**
     * Is Required
     *
     * Whether this child is required
     */
    is_required?: boolean;
    /**
     * Order
     *
     * Execution order hint (a 32-bit integer)
     */
    order?: number;
};
/**
 * SkillMemberResponse
 *
 * Skill member response model.
 */
export type SkillMemberResponse = {
    /**
     * Child Skill Id
     */
    child_skill_id: string;
    /**
     * Dependencies
     */
    dependencies: Array<string>;
    /**
     * Is Required
     */
    is_required: boolean;
    /**
     * Order
     */
    order: number;
    /**
     * Parent Skill Id
     */
    parent_skill_id: string;
};
/**
 * SkillRef
 */
export type SkillRef = {
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
};
/**
 * SkillResponse
 *
 * Skill response model.
 */
export type SkillResponse = {
    /**
     * Agent Count
     *
     * Live agents the skill is attached to.
     */
    agent_count?: number;
    /**
     * Bundle
     *
     * Name of the bundle install that manages the skill; such a skill is edited in the bundle and redeployed, not here.
     */
    bundle?: string | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Customized
     */
    customized?: boolean;
    /**
     * Description
     */
    description: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Is Catalog
     */
    is_catalog?: boolean;
    /**
     * Latest Version
     *
     * The catalog item's current version; an update waits when it differs from version.
     */
    latest_version?: string | null;
    /**
     * Name
     */
    name: string;
    /**
     * Network Scope
     */
    network_scope: string;
    /**
     * Registry Item Id
     */
    registry_item_id?: string | null;
    /**
     * Registry Name
     */
    registry_name?: string | null;
    /**
     * Registry Scope
     */
    registry_scope?: 'platform' | 'workspace' | null;
    /**
     * Registry Trust
     */
    registry_trust?: 'official' | 'verified' | 'community' | 'private' | null;
    /**
     * Removed Upstream
     */
    removed_upstream?: boolean;
    /**
     * Revision
     *
     * Versions the skill has saved, the current one included.
     */
    revision?: number;
    /**
     * Slug
     */
    slug: string;
    /**
     * Source Type
     */
    source_type: string;
    /**
     * Source Url
     */
    source_url: string | null;
    /**
     * Update Available
     */
    update_available?: boolean;
    /**
     * Updated At
     */
    updated_at: string;
    /**
     * Version
     *
     * Catalog version this install runs; null for a skill that did not come from the catalog.
     */
    version?: string | null;
    /**
     * Workspace Id
     */
    workspace_id: string;
};
/**
 * SkillUpdateAllResponse
 *
 * One result per installed skill that had an update.
 */
export type SkillUpdateAllResponse = {
    /**
     * Results
     */
    results: Array<SkillUpdateResultResponse>;
};
/**
 * SkillUpdateRequest
 *
 * Request to update a skill.
 */
export type SkillUpdateRequest = {
    /**
     * Content
     *
     * New content (only for content-type skills)
     */
    content?: string | null;
    /**
     * Description
     *
     * New description
     */
    description?: string | null;
    /**
     * Name
     *
     * New name
     */
    name?: string | null;
};
/**
 * SkillUpdateResultResponse
 *
 * What updating one installed skill did.
 */
export type SkillUpdateResultResponse = {
    /**
     * Error
     */
    error?: string | null;
    /**
     * Name
     */
    name: string;
    skill?: SkillResponse | null;
    /**
     * Skill Id
     */
    skill_id: string;
    /**
     * Status
     */
    status: 'updated' | 'up_to_date' | 'customized' | 'failed';
};
/**
 * SkillVersionResponse
 *
 * One package a skill pointed at; the last is what it runs now.
 */
export type SkillVersionResponse = {
    /**
     * Catalog Version
     */
    catalog_version?: string | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Created By
     */
    created_by: string;
    /**
     * Current
     */
    current: boolean;
    /**
     * Digest
     */
    digest: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Reason
     */
    reason: 'create' | 'edit' | 'install' | 'update' | 'rollback' | 'migrate' | 'refresh' | 'repin';
};
/**
 * SkippedItem
 */
export type SkippedItem = {
    /**
     * External Id
     */
    external_id: string;
    /**
     * Reason
     */
    reason: string;
};
/**
 * SkippedModelResponse
 */
export type SkippedModelResponse = {
    /**
     * Missing
     */
    missing: Array<string>;
    /**
     * Model Name
     */
    model_name: string;
};
/**
 * SourceCreate
 *
 * A webhook or poll source of a catalog entry on an existing stream.
 */
export type SourceCreate = {
    /**
     * Config
     *
     * The type's plain settings, e.g. shop_id.
     */
    config?: {
        [key: string]: string;
    };
    /**
     * Credentials
     *
     * The type's credential fields, each a value or {secret_id} of a workspace secret. Write-only: never returned.
     */
    credentials?: {
        [key: string]: string | SecretRef;
    };
    /**
     * This source's own kind, key and session_key templates ({body:a.b}, {header:x}, {first_key:a|b}), in place of the type's. Without a key nothing is deduplicated.
     */
    event_templates?: EventOverrides | null;
    /**
     * webhook: the provider posts to the source's URL; poll: the platform fetches.
     */
    kind?: SourceKind;
    /**
     * Who may write, for a type that admits senders (Telegram): owner, the one adding it (the default); members, linked people who may run the agent; ids, these account ids. Other types take none.
     */
    senders?: Senders | null;
    /**
     * Source Type
     *
     * A slug of GET /streams/source-types.
     */
    source_type: string;
};
/**
 * SourceCreated
 */
export type SourceCreated = {
    /**
     * Created At
     */
    created_at: string;
    /**
     * Event Templates
     *
     * This source's own kind / key / session_key templates.
     */
    event_templates?: {
        [key: string]: unknown;
    } | null;
    /**
     * Id
     */
    id: string;
    /**
     * Issued
     *
     * Credentials generated because they were left out; shown this once only.
     */
    issued?: {
        [key: string]: string;
    };
    /**
     * Kind
     *
     * webhook or poll
     */
    kind: string;
    /**
     * Poll Error
     */
    poll_error?: string | null;
    /**
     * Polled At
     */
    polled_at?: string | null;
    /**
     * Registered
     *
     * The provider was pointed at webhook_url (entries with a registration).
     */
    registered?: boolean;
    /**
     * Who may write, on a type that admits senders; null there means members (added before it could be chosen), and null on every other type.
     */
    senders?: Senders | null;
    /**
     * Senders Set By
     *
     * The user who chose senders: 'owner' admits them, listed senders run as them.
     */
    senders_set_by?: string | null;
    /**
     * Source Type
     *
     * The catalog slug of GET /streams/source-types.
     */
    source_type: string | null;
    /**
     * Stopped At
     *
     * When removing the member who added it stopped it: it polls no more and refuses webhooks.
     */
    stopped_at?: string | null;
    /**
     * Webhook Id
     */
    webhook_id: string | null;
    /**
     * Webhook Url
     *
     * Public URL the provider posts to; null for a poll source.
     */
    webhook_url: string | null;
};
/**
 * SourceField
 *
 * A credential or setting a member fills in for a source of this type.
 */
export type SourceField = {
    /**
     * Format
     */
    format?: 'token' | 'whsec';
    /**
     * Issued
     */
    issued?: boolean;
    /**
     * Key
     */
    key: string;
    /**
     * Label
     */
    label: string;
    /**
     * Placeholder
     */
    placeholder?: string;
    /**
     * Required
     */
    required?: boolean;
};
/**
 * SourceKind
 */
export type SourceKind = 'webhook' | 'poll' | 'platform';
/**
 * SourceTypeResponse
 */
export type SourceTypeResponse = {
    /**
     * Admits Senders
     *
     * Its sources choose who may write (see a source's senders).
     */
    admits_senders?: boolean;
    /**
     * Config
     */
    config: Array<SourceField>;
    /**
     * Continues Sessions
     *
     * Default of a trigger's session.continue for this type.
     */
    continues_sessions: boolean;
    /**
     * Credentials
     *
     * Secret fields: write-only, held by reference, never returned.
     */
    credentials: Array<SourceField>;
    /**
     * Delivery
     *
     * webhook, poll or both; platform for the platform stream, which no member adds
     */
    delivery: string;
    /**
     * Description
     */
    description: string;
    event: SourceTypeTemplates;
    /**
     * Events
     *
     * What the provider can send, to enable at the provider; not a filter.
     */
    events: Array<string>;
    /**
     * Icon
     */
    icon: string;
    /**
     * Icon Url
     */
    icon_url: string | null;
    /**
     * Name
     */
    name: string;
    /**
     * Registers Webhook
     *
     * The platform registers a webhook source's URL with the provider itself.
     */
    registers_webhook?: boolean;
    /**
     * Replies
     *
     * A task started by its event can answer where it came from.
     */
    replies: boolean;
    /**
     * Slug
     */
    slug: string;
    /**
     * Verification Header
     */
    verification_header: string | null;
    /**
     * Verification Scheme
     */
    verification_scheme: string | null;
};
/**
 * SourceTypeTemplates
 */
export type SourceTypeTemplates = {
    /**
     * Key
     */
    key: string | Array<string> | null;
    /**
     * Kind
     */
    kind: string | Array<string>;
    /**
     * Occurred At
     */
    occurred_at: string | Array<string> | null;
    /**
     * Sender
     */
    sender: string | Array<string> | null;
    /**
     * Session Key
     */
    session_key: string | Array<string> | null;
};
/**
 * SourceUpdate
 *
 * What can change on a source once added: who may write to it.
 */
export type SourceUpdate = {
    senders: Senders;
};
/**
 * SpecPreviewRequest
 */
export type SpecPreviewRequest = {
    /**
     * Spec Content
     */
    spec_content?: {
        [key: string]: unknown;
    } | null;
    /**
     * Spec Url
     */
    spec_url?: string | null;
};
/**
 * SpecPreviewResponse
 */
export type SpecPreviewResponse = {
    /**
     * Base Url
     */
    base_url?: string | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Title
     */
    title?: string | null;
    /**
     * Tools
     */
    tools?: Array<{
        [key: string]: string;
    }>;
    /**
     * Version
     */
    version?: string | null;
};
/**
 * SpendCard
 */
export type SpendCard = {
    /**
     * Cap Usd
     */
    cap_usd: string | null;
    /**
     * Mtd Estimate Usd
     */
    mtd_estimate_usd?: string;
    /**
     * Mtd Usd
     */
    mtd_usd: string;
    /**
     * Not Covered
     */
    not_covered?: Array<CurrencySpend>;
    /**
     * Pct Of Cap
     */
    pct_of_cap: number | null;
    /**
     * Projected Eom Usd
     */
    projected_eom_usd: string | null;
    /**
     * Projection Method
     */
    projection_method?: string;
    /**
     * Today Usd
     */
    today_usd: string;
};
/**
 * StreamCreate
 */
export type StreamCreate = {
    /**
     * Description
     */
    description?: string;
    /**
     * Name
     *
     * Name, unique in the workspace.
     */
    name: string;
};
/**
 * StreamEventDetailResponse
 */
export type StreamEventDetailResponse = {
    /**
     * Attachments
     */
    attachments: Array<EventAttachmentResponse>;
    /**
     * Body Url
     *
     * Download link for data.body_ref; null without one.
     */
    body_url: string | null;
    /**
     * Causation Id
     */
    causation_id: string | null;
    /**
     * Correlation Id
     */
    correlation_id: string | null;
    /**
     * Data
     *
     * {headers, body, body_ref}: the request as sent.
     */
    data: {
        [key: string]: unknown;
    };
    /**
     * Depth
     */
    depth: number;
    /**
     * Event Id
     */
    event_id: string;
    /**
     * Handlers
     *
     * One per subscription that reacted so far; the rest are still to come.
     */
    handlers: Array<HandlerResponse>;
    /**
     * Key
     */
    key: string;
    /**
     * Kind
     */
    kind: string;
    /**
     * Occurred At
     */
    occurred_at: string;
    /**
     * Outcomes
     *
     * One per subscription that took the event; empty means nobody listened.
     */
    outcomes: Array<OutcomeResponse>;
    /**
     * What the platform did with it; on the workspace feed.
     */
    processing?: Processing | null;
    /**
     * Received At
     */
    received_at: string;
    /**
     * Sender
     */
    sender: string | null;
    /**
     * Sequence
     */
    sequence: number;
    /**
     * Session Key
     */
    session_key: string | null;
    /**
     * Source Id
     */
    source_id: string | null;
    /**
     * Source Type
     */
    source_type: string | null;
    /**
     * Stream Id
     */
    stream_id: string;
    /**
     * Summary
     */
    summary: string | null;
    /**
     * V
     */
    v?: number;
};
/**
 * StreamEventPage
 */
export type StreamEventPage = {
    /**
     * Events
     */
    events: Array<StreamEventResponse>;
    /**
     * Next After
     *
     * With ?after=: pass as ?after= for the next page; null at the end.
     */
    next_after?: number | null;
    /**
     * Next Before
     *
     * Without ?after=: pass as ?before= for older events; null at the start.
     */
    next_before?: number | null;
};
/**
 * StreamEventResponse
 *
 * The event envelope (ADR-0040 §2) and how each subscription reacted.
 */
export type StreamEventResponse = {
    /**
     * Attachments
     */
    attachments: Array<EventAttachmentResponse>;
    /**
     * Body Url
     *
     * Download link for data.body_ref; null without one.
     */
    body_url: string | null;
    /**
     * Causation Id
     */
    causation_id: string | null;
    /**
     * Correlation Id
     */
    correlation_id: string | null;
    /**
     * Data
     *
     * {headers, body, body_ref}: the request as sent.
     */
    data: {
        [key: string]: unknown;
    };
    /**
     * Depth
     */
    depth: number;
    /**
     * Event Id
     */
    event_id: string;
    /**
     * Key
     */
    key: string;
    /**
     * Kind
     */
    kind: string;
    /**
     * Occurred At
     */
    occurred_at: string;
    /**
     * Outcomes
     *
     * One per subscription that took the event; empty means nobody listened.
     */
    outcomes: Array<OutcomeResponse>;
    /**
     * What the platform did with it; on the workspace feed.
     */
    processing?: Processing | null;
    /**
     * Received At
     */
    received_at: string;
    /**
     * Sender
     */
    sender: string | null;
    /**
     * Sequence
     */
    sequence: number;
    /**
     * Session Key
     */
    session_key: string | null;
    /**
     * Source Id
     */
    source_id: string | null;
    /**
     * Source Type
     */
    source_type: string | null;
    /**
     * Stream Id
     */
    stream_id: string;
    /**
     * Summary
     */
    summary: string | null;
    /**
     * V
     */
    v?: number;
};
/**
 * StreamResponse
 */
export type StreamResponse = {
    /**
     * Created At
     */
    created_at: string;
    /**
     * Created By
     */
    created_by: string;
    /**
     * Description
     */
    description: string;
    /**
     * Id
     */
    id: string;
    /**
     * Kind
     */
    kind: string;
    /**
     * Name
     */
    name: string;
    /**
     * Source Types
     *
     * The source types of the stream's sources, the first added first.
     */
    source_types: Array<string>;
    /**
     * Last Event At
     *
     * When the stream's newest event arrived; null when it has none.
     */
    last_event_at?: string | null;
    /**
     * Last Event Summary
     *
     * The newest event's one line, as the feed writes it; null when it has none or its source type gives no line.
     */
    last_event_summary?: string | null;
};
/**
 * StreamSourceResponse
 */
export type StreamSourceResponse = {
    /**
     * Config
     *
     * The source's settings, one per config field of its type (a feed URL, an MCP server, tool and arguments); credentials are not among them.
     */
    config: {
        [key: string]: unknown;
    };
    /**
     * Created At
     */
    created_at: string;
    /**
     * Event Templates
     *
     * This source's own kind / key / session_key templates.
     */
    event_templates?: {
        [key: string]: unknown;
    } | null;
    /**
     * Id
     */
    id: string;
    /**
     * Kind
     *
     * webhook or poll
     */
    kind: string;
    /**
     * Poll Error
     */
    poll_error?: string | null;
    /**
     * Polled At
     */
    polled_at?: string | null;
    /**
     * Registered
     *
     * The provider was pointed at webhook_url (entries with a registration).
     */
    registered?: boolean;
    /**
     * Who may write, on a type that admits senders; null there means members (added before it could be chosen), and null on every other type.
     */
    senders?: Senders | null;
    /**
     * Senders Set By
     *
     * The user who chose senders: 'owner' admits them, listed senders run as them.
     */
    senders_set_by?: string | null;
    /**
     * Source Type
     *
     * The catalog slug of GET /streams/source-types.
     */
    source_type: string | null;
    /**
     * Stopped At
     *
     * When removing the member who added it stopped it: it polls no more and refuses webhooks.
     */
    stopped_at?: string | null;
    /**
     * Webhook Id
     */
    webhook_id: string | null;
    /**
     * Webhook Url
     *
     * Public URL the provider posts to; null for a poll source.
     */
    webhook_url: string | null;
};
/**
 * SubjectSetBody
 */
export type SubjectSetBody = {
    /**
     * Namespace
     */
    namespace: string;
    /**
     * Object
     */
    object: string;
    /**
     * Relation
     */
    relation: string;
};
/**
 * SubscriptionResponse
 */
export type SubscriptionResponse = {
    /**
     * Code
     *
     * A processor's Python (def process(event)); null otherwise.
     */
    code?: string | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Filter
     */
    filter: {
        [key: string]: unknown;
    };
    /**
     * Id
     */
    id: string;
    /**
     * Kind
     */
    kind: string;
    /**
     * Output Stream Ids
     */
    output_stream_ids: Array<string>;
    /**
     * Status
     */
    status: string;
    /**
     * Trigger Id
     */
    trigger_id: string | null;
};
/**
 * TaskArtifactItem
 *
 * A file explicitly published from a live task sandbox.
 */
export type TaskArtifactItem = {
    /**
     * Content Type
     */
    content_type: string | null;
    /**
     * Created At
     */
    created_at: string | null;
    /**
     * Download Url
     */
    download_url: string;
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
    /**
     * Path
     */
    path: string;
    /**
     * Sha256
     */
    sha256: string | null;
    /**
     * Size
     */
    size: number;
};
/**
 * TaskCommandPayload
 */
export type TaskCommandPayload = {
    /**
     * Attachments
     *
     * queue_message only: staging refs of uploaded files to attach to the running task; they are named under the message.
     */
    attachments?: Array<string> | null;
    /**
     * Budget Usd
     */
    budget_usd?: number | string | null;
    /**
     * Command
     */
    command: string;
    /**
     * Message
     */
    message?: string | null;
    /**
     * Message Id
     */
    message_id?: string | null;
    /**
     * Model Instance Id
     */
    model_instance_id?: string | null;
};
/**
 * TaskCost
 *
 * What a task cost, from the spend ledger and its tool calls: its own models and tools, and each direct subtask. Totals include the subtasks.
 */
export type TaskCost = {
    /**
     * Task Id
     */
    task_id: string;
    /**
     * Currency
     */
    currency: string;
    /**
     * Total
     *
     * Everything, whoever paid.
     */
    total: number;
    /**
     * Charged
     *
     * Charged to the workspace balance (payer platform).
     */
    charged: number;
    /**
     * Own Keys
     *
     * Billed to the workspace's own provider keys (payer workspace).
     */
    own_keys: number;
    /**
     * Models
     */
    models: Array<TaskCostModel>;
    /**
     * Tools
     */
    tools: Array<TaskCostTool>;
    /**
     * Subtasks
     */
    subtasks: Array<TaskCostSubtask>;
};
/**
 * TaskCostModel
 *
 * What one model cost, by who paid.
 */
export type TaskCostModel = {
    /**
     * Name
     */
    name: string;
    /**
     * Model Instance Id
     *
     * The model instance the calls went to.
     */
    model_instance_id: string | null;
    /**
     * Payer
     *
     * platform: charged to the balance; workspace: the workspace's own key, billed by its provider.
     */
    payer: string;
    /**
     * Calls
     */
    calls: number;
    /**
     * Tokens
     */
    tokens: number;
    /**
     * Amount
     *
     * In the task cost's currency.
     */
    amount: number;
};
/**
 * TaskCostSubtask
 *
 * A direct subtask with everything under it.
 */
export type TaskCostSubtask = {
    /**
     * Task Id
     */
    task_id: string;
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * Agent Name
     *
     * Null when the agent is gone.
     */
    agent_name: string | null;
    /**
     * Status
     */
    status: string;
    /**
     * Total
     *
     * Everything, whoever paid.
     */
    total: number;
    /**
     * Charged
     *
     * Charged to the workspace balance (payer platform).
     */
    charged: number;
    /**
     * Own Keys
     *
     * Billed to the workspace's own provider keys (payer workspace).
     */
    own_keys: number;
    /**
     * Models
     */
    models: Array<TaskCostModel>;
    /**
     * Tools
     */
    tools: Array<TaskCostTool>;
};
/**
 * TaskCostTool
 *
 * A tool the task called: every call from its events, and what the paid ones cost from the ledger.
 */
export type TaskCostTool = {
    /**
     * Name
     */
    name: string;
    /**
     * Server
     *
     * The MCP server or connection the tool belongs to.
     */
    server: string | null;
    /**
     * Connection Id
     *
     * The connection the calls went through.
     */
    connection_id: string | null;
    /**
     * Calls
     */
    calls: number;
    /**
     * Failed
     */
    failed: number;
    /**
     * Amount
     *
     * 0 for a free tool.
     */
    amount: number;
};
/**
 * TaskCreate
 */
export type TaskCreate = {
    /**
     * Attachments
     */
    attachments?: Array<string> | null;
    /**
     * Description
     */
    description: string;
    /**
     * End User Id
     *
     * The caller's own id for the end user this task runs for. Only API keys and service clients may set it.
     */
    end_user_id?: string | null;
    execution?: RunExecutionConfig | null;
    /**
     * Metadata
     *
     * Trusted task metadata for tool servers, e.g. {"chatId": "..."}. At most 4096 bytes of JSON. Only API keys and service clients may set it.
     */
    metadata?: {
        [key: string]: unknown;
    } | null;
    /**
     * Parameters
     */
    parameters?: {
        [key: string]: unknown;
    };
    /**
     * Project Id
     */
    project_id?: string | null;
    /**
     * Requires Human Approval
     */
    requires_human_approval?: boolean | null;
    /**
     * Steps
     *
     * The steps this task is made of, done by the agents they name; what the last ones give is the task's result. The task's agent then does none of the work: it revises a result the task's check sent back and answers messages into the task.
     */
    steps?: Array<TaskStep> | null;
    task_policy?: PolicyDocument | null;
    /**
     * POSTed on task.completed, task.failed and task.cancelled with the task's total_cost, tokens_used, end_user_id and metadata. Only API keys and service clients may set it.
     */
    webhook?: TaskWebhook | null;
    /**
     * Connection Accounts
     *
     * Which of the end user's connected accounts the task works through, where they connected several. Needs end_user_id; only API keys and service clients may set it.
     */
    connection_accounts?: Array<string> | null;
};
/**
 * TaskAcceptance
 *
 * A check on a run's result: another agent reads the task's files and answers pass or fail; failing notes go back to the executor.
 */
export type TaskAcceptance = {
    /**
     * Agent Id
     *
     * UUID of the agent that checks the result.
     */
    agent_id: string;
    /**
     * Repairs
     *
     * How many times the executor may continue after a failed check before the task goes to a human.
     */
    repairs?: number;
};
/**
 * TaskDefinitionCreate
 *
 * A saved task: the agent, what to ask it, and the parameters to ask with.
 */
export type TaskDefinitionCreate = {
    /**
     * Acceptance
     *
     * Optional check of each run's result.
     */
    acceptance?: TaskAcceptance | null;
    /**
     * Agent Id
     *
     * UUID of the agent that runs the task.
     */
    agent_id: string;
    /**
     * Description
     *
     * What the agent is asked to do each time the task runs.
     */
    description: string;
    /**
     * Name
     *
     * What the saved task is called.
     */
    name: string;
    /**
     * Parameters
     *
     * Task parameters every run of it starts with, as on a run.
     */
    parameters?: {
        [key: string]: unknown;
    };
    /**
     * Steps
     *
     * The steps this task is made of, done by the agents they name; what the last ones give is the task's result. The task's agent then does none of the work: it revises a result the task's check sent back and answers messages into the task.
     */
    steps?: Array<TaskStep> | null;
};
/**
 * TaskDefinitionResponse
 */
export type TaskDefinitionResponse = {
    /**
     * Acceptance
     */
    acceptance?: TaskAcceptance | null;
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Created By
     */
    created_by: string;
    /**
     * Description
     */
    description: string;
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
    /**
     * Parameters
     */
    parameters: {
        [key: string]: unknown;
    };
    /**
     * Steps
     */
    steps?: Array<TaskStep> | null;
    /**
     * Updated At
     */
    updated_at: string;
};
/**
 * TaskDefinitionRun
 *
 * One run of a saved task.
 */
export type TaskDefinitionRun = {
    /**
     * Parameters
     *
     * Merged over the saved task's own parameters for this run only.
     */
    parameters?: {
        [key: string]: unknown;
    } | null;
};
/**
 * TaskDefinitionUpdate
 *
 * Changes to a saved task; a field left out stays as it is.
 */
export type TaskDefinitionUpdate = {
    /**
     * Acceptance
     *
     * Null removes the check.
     */
    acceptance?: TaskAcceptance | null;
    /**
     * Agent Id
     */
    agent_id?: string | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Name
     */
    name?: string | null;
    /**
     * Parameters
     */
    parameters?: {
        [key: string]: unknown;
    } | null;
    /**
     * Steps
     *
     * Null or an empty list removes the steps.
     */
    steps?: Array<TaskStep> | null;
};
/**
 * TaskEvent
 *
 * Model for task execution events.
 */
export type TaskEvent = {
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * Data
     */
    data?: {
        [key: string]: unknown;
    };
    /**
     * Event Id
     */
    event_id?: string | null;
    /**
     * Event Type
     */
    event_type: string;
    /**
     * Execution Id
     */
    execution_id?: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Message
     */
    message?: string | null;
    /**
     * Metadata
     */
    metadata?: {
        [key: string]: unknown;
    };
    /**
     * Seq
     */
    seq?: number | null;
    /**
     * Task Id
     */
    task_id: string;
    /**
     * Timestamp
     */
    timestamp: string;
};
/**
 * TaskEventResponse
 *
 * Response model for paginated task events.
 */
export type TaskEventResponse = {
    /**
     * Events
     */
    events: Array<TaskEvent>;
    /**
     * Has Next
     */
    has_next: boolean;
    /**
     * Page
     */
    page: number;
    /**
     * Page Size
     */
    page_size: number;
    /**
     * Total
     */
    total: number;
};
/**
 * TaskInputSubmission
 *
 * Structured user input submission for a pending workflow input request.
 */
export type TaskInputSubmission = {
    /**
     * Answers
     */
    answers?: {
        [key: string]: unknown;
    };
    /**
     * Input Request Id
     */
    input_request_id: string;
    /**
     * Secrets
     */
    secrets?: {
        [key: string]: string | InputSecretValue;
    };
};
/**
 * TaskProvenance
 *
 * Why a task exists: who or what started it, and the event that caused it.
 */
export type TaskProvenance = {
    /**
     * Causation Id
     */
    causation_id?: string | null;
    /**
     * Correlation Id
     */
    correlation_id?: string | null;
    /**
     * Depth
     */
    depth?: number;
    /**
     * Origin Id
     */
    origin_id?: string | null;
    /**
     * Origin Type
     */
    origin_type?: 'user' | 'trigger' | 'agent' | 'api' | 'a2a' | null;
    /**
     * Parent Task Id
     */
    parent_task_id?: string | null;
    /**
     * Source Identity
     */
    source_identity?: string | null;
    /**
     * Task Definition Id
     */
    task_definition_id?: string | null;
};
/**
 * TaskResponse
 */
export type TaskResponse = {
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Created By
     */
    created_by?: string | null;
    /**
     * Description
     */
    description: string;
    /**
     * End User Id
     */
    end_user_id?: string | null;
    /**
     * Error
     */
    error?: string | null;
    /**
     * Execution Id
     */
    execution_id?: string | null;
    /**
     * Failure Reason
     */
    failure_reason?: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Metadata
     */
    metadata?: {
        [key: string]: unknown;
    } | null;
    /**
     * Parameters
     */
    parameters: {
        [key: string]: unknown;
    };
    provenance?: TaskProvenance;
    /**
     * Result
     */
    result?: {
        [key: string]: unknown;
    } | string | null;
    /**
     * Scheduled At
     */
    scheduled_at?: string | null;
    /**
     * Status
     */
    status: string;
    /**
     * Total Cost
     */
    total_cost?: number | null;
    /**
     * Total Tokens
     */
    total_tokens?: number | null;
    /**
     * Agent Version
     *
     * Version of the agent the task last started on; null when it was not recorded.
     */
    agent_version?: number | null;
};
/**
 * TaskSummary
 *
 * Headline rollup for a single task: its run times, answer, error and spend.
 *
 * Read from the task row and the spend ledger. ``cost`` sums the task's current
 * ledger lines in ``currency``, the billing currency. ``duration_ms`` runs from the
 * task's first start to its last end, idle waits between turns included.
 */
export type TaskSummary = {
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * Cost
     */
    cost?: number;
    /**
     * Currency
     */
    currency: string;
    /**
     * Duration Ms
     */
    duration_ms?: number | null;
    /**
     * Ended At
     */
    ended_at?: string | null;
    /**
     * Final Response
     */
    final_response?: string | null;
    /**
     * Last Error
     */
    last_error?: string | null;
    /**
     * Started At
     */
    started_at?: string | null;
    /**
     * Status
     */
    status: string;
    /**
     * Task Id
     */
    task_id: string;
    /**
     * Workspace Id
     */
    workspace_id: string;
};
/**
 * TaskWebhook
 *
 * Where to POST the task's events: the terminal ones, with the task's cost, unless events names others.
 */
export type TaskWebhook = {
    /**
     * Events
     *
     * Event types to POST. Omitted or null: task.completed, task.failed and task.cancelled. A list replaces that default, so name the terminal types in it to keep receiving them. A terminal event keeps its flat body; any other type is sent as an envelope with the event's data under data.
     */
    events?: Array<'task.started' | 'task.completed' | 'task.failed' | 'task.cancelled' | 'delegation.started' | 'delegation.completed' | 'delegation.failed' | 'approval.requested' | 'approval.decided' | 'input.request' | 'input.response' | 'budget.warning' | 'budget.exceeded'> | null;
    /**
     * Secret
     *
     * Signs each delivery as X-AgentArea-Signature: t=<unix>,v1=<hex HMAC-SHA256 of "<t>.<body>">. Write-only: stored in the secret manager.
     */
    secret?: string | null;
    /**
     * Url
     *
     * http(s) URL to POST to.
     */
    url: string;
};
/**
 * TaskWithAgent
 *
 * Task response with agent information for global task listing.
 */
export type TaskWithAgent = {
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * Agent Name
     */
    agent_name?: string | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Created By
     */
    created_by?: string | null;
    /**
     * Description
     */
    description: string;
    /**
     * End User Id
     */
    end_user_id?: string | null;
    /**
     * Error
     */
    error?: string | null;
    /**
     * Escalation Id
     */
    escalation_id?: string | null;
    /**
     * Escalation Tool Name
     */
    escalation_tool_name?: string | null;
    /**
     * Execution Id
     */
    execution_id?: string | null;
    /**
     * Failure Reason
     */
    failure_reason?: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Metadata
     */
    metadata?: {
        [key: string]: unknown;
    } | null;
    /**
     * Parameters
     */
    parameters: {
        [key: string]: unknown;
    };
    provenance?: TaskProvenance;
    /**
     * Result
     */
    result?: {
        [key: string]: unknown;
    } | string | null;
    /**
     * Scheduled At
     */
    scheduled_at?: string | null;
    /**
     * Status
     */
    status: string;
    /**
     * Total Cost
     */
    total_cost?: number | null;
    /**
     * Total Tokens
     */
    total_tokens?: number | null;
    /**
     * Agent Version
     *
     * Version of the agent the task last started on; null when it was not recorded.
     */
    agent_version?: number | null;
};
/**
 * TelegramLinkRequest
 */
export type TelegramLinkRequest = {
    /**
     * Bot
     *
     * The bot to open the link in
     */
    bot: string;
};
/**
 * LinkOfferRequest
 */
export type LinkOfferRequest = {
    /**
     * Code
     */
    code: string;
};
/**
 * LinkOfferResponse
 *
 * The messenger account a bot offered a link for, as the messenger named it when the bot
 * answered, and the workspace whose bot offered it; only a member of that workspace
 * sees or accepts it. linked_to is who already holds it: "you", "another_account", or null.
 */
export type LinkOfferResponse = {
    /**
     * Bot
     */
    bot: string | null;
    /**
     * Display Name
     */
    display_name: string | null;
    /**
     * External Id
     */
    external_id: string;
    /**
     * Linked To
     */
    linked_to: 'you' | 'another_account' | null;
    /**
     * Provider
     */
    provider: string;
    /**
     * Username
     */
    username: string | null;
    /**
     * Workspace Name
     */
    workspace_name: string;
};
/**
 * TelegramLinkResponse
 */
export type TelegramLinkResponse = {
    /**
     * Expires In
     */
    expires_in: number;
    /**
     * Url
     */
    url: string;
};
/**
 * TokenPolicy
 *
 * Token-related ceilings.
 */
export type TokenPolicy = {
    /**
     * Max Tokens
     */
    max_tokens?: number | null;
    /**
     * Max Tokens Per Call
     */
    max_tokens_per_call?: number | null;
};
/**
 * ToolCallApprovalDecision
 */
export type ToolCallApprovalDecision = {
    /**
     * Approved
     */
    approved: boolean;
    /**
     * Comment
     */
    comment?: string | null;
};
/**
 * ToolCallApprovalListResponse
 */
export type ToolCallApprovalListResponse = {
    /**
     * Items
     */
    items: Array<ToolCallApprovalResponse>;
    /**
     * Page
     */
    page: number;
    /**
     * Page Size
     */
    page_size: number;
    /**
     * Total
     */
    total: number;
};
/**
 * ToolCallApprovalResponse
 */
export type ToolCallApprovalResponse = {
    /**
     * Arguments
     */
    arguments: {
        [key: string]: unknown;
    } | null;
    /**
     * Can Decide
     */
    can_decide: boolean;
    /**
     * Client Id
     */
    client_id: string | null;
    /**
     * Client Name
     */
    client_name: string | null;
    /**
     * Comment
     */
    comment: string | null;
    /**
     * Connector
     */
    connector: string;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Decided At
     */
    decided_at: string | null;
    /**
     * Decided By
     */
    decided_by: string | null;
    /**
     * Expires At
     */
    expires_at: string;
    /**
     * Hint
     */
    hint: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Mcp Instance Id
     */
    mcp_instance_id: string | null;
    /**
     * Policy Name
     */
    policy_name: string;
    /**
     * Reason
     */
    reason: string;
    /**
     * Requested By
     */
    requested_by: string;
    status: ToolCallApprovalStatus;
    /**
     * Tool
     */
    tool: string;
    /**
     * Url
     */
    url: string;
};
/**
 * ToolCallApprovalStatus
 */
export type ToolCallApprovalStatus = 'pending' | 'approved' | 'rejected' | 'consumed' | 'expired';
/**
 * ToolMethodResponse
 *
 * One callable method of a code toolset.
 */
export type ToolMethodResponse = {
    /**
     * Description
     */
    description: string;
    /**
     * Display Name
     */
    display_name: string;
    /**
     * Effect
     */
    effect?: 'read' | 'write' | 'destructive' | 'privileged' | null;
    /**
     * Name
     */
    name: string;
    /**
     * Requires User Confirmation
     */
    requires_user_confirmation?: boolean;
};
/**
 * ToolResponse
 *
 * Unified tool response format.
 *
 * Code tools carry the catalog metadata the UI needs to group and label them:
 * ``plane`` separates the agent's own runtime from the platform surface, and
 * ``effect`` on each method says what a call can break. Without these on the
 * wire a client has to hand-maintain a mirror of the toolset registry.
 */
export type ToolResponse = {
    /**
     * Available Methods
     */
    available_methods?: Array<ToolMethodResponse>;
    /**
     * Category
     */
    category?: string;
    /**
     * Description
     */
    description: string;
    /**
     * Display Name
     */
    display_name?: string;
    /**
     * Group
     */
    group?: 'sandbox' | 'web' | 'library' | 'media' | 'tasks' | 'platform' | 'access' | null;
    /**
     * Input Schema
     */
    input_schema?: {
        [key: string]: unknown;
    };
    /**
     * Mcp Instance Id
     */
    mcp_instance_id?: string | null;
    /**
     * Mcp Instance Name
     */
    mcp_instance_name?: string | null;
    /**
     * Name
     */
    name: string;
    /**
     * Plane
     */
    plane?: 'runtime' | 'build' | 'operate' | 'observe' | 'govern' | 'federate' | null;
    /**
     * Requires User Confirmation
     */
    requires_user_confirmation?: boolean;
    /**
     * Type
     */
    type: 'code' | 'mcp';
};
/**
 * ToolsPolicy
 *
 * MCP tool capability restrictions.
 */
export type ToolsPolicy = {
    /**
     * Allowed
     */
    allowed?: Array<string> | null;
    /**
     * Denied
     */
    denied?: Array<string>;
};
/**
 * TriggerBatchWindow
 *
 * A stream trigger that fires once for the events of a batch (ADR-0040 §4).
 *
 * The batch opens with its first event and fires when ``window`` has passed or
 * ``max_events`` have joined, whichever comes first. Either may be left out;
 * a batch never holds more than the deployment's cap.
 */
export type TriggerBatchWindow = {
    /**
     * Max Events
     *
     * Fire as soon as this many events have joined.
     */
    max_events?: number | null;
    /**
     * Window
     *
     * How long a batch stays open after its first event, e.g. '1h'.
     */
    window?: string | null;
};
/**
 * TriggerCreate
 *
 * Payload for creating a trigger on an existing agent.
 */
export type TriggerCreate = {
    /**
     * Agent Id
     *
     * UUID of the agent to invoke when the trigger fires.
     */
    agent_id: string;
    /**
     * The window a 'digest' trigger fires per: {"window": "1h", "max_events": 50} fires when the hour has passed or 50 events joined, whichever comes first. Null for mode 'each'.
     */
    batch?: TriggerBatchWindow | null;
    /**
     * Conditions
     *
     * Optional conditions evaluated against event data before firing. An LLM condition ({"type": "llm", "description": ...}) must name the chat or decision model instance that evaluates it in "model_id"; each sub-condition of a combined condition names its own.
     */
    conditions?: {
        [key: string]: unknown;
    };
    /**
     * Cron Expression
     *
     * 5- or 6-field cron expression (required when trigger_type='cron').
     */
    cron_expression?: string | null;
    /**
     * Description
     *
     * Short summary of what this trigger does.
     */
    description?: string;
    /**
     * Enabled
     *
     * Whether the trigger is active immediately on creation.
     */
    enabled?: boolean;
    /**
     * Event Filter
     *
     * Which events of the stream fire it: {"kinds": ["push"], "fields": {"body.action": "opened"}}. Empty means every event.
     */
    event_filter?: {
        [key: string]: unknown;
    } | null;
    /**
     * Failure Threshold
     *
     * Auto-disable after this many consecutive failed executions.
     */
    failure_threshold?: number;
    /**
     * Mode
     *
     * How a stream trigger fires; every stream trigger states it, a cron trigger takes none. 'each' runs once per event: a reaction to each event, with no batch. 'digest' runs once per batch window and needs batch: a summary of the events of a period (a summary at fixed times is a cron trigger).
     */
    mode?: 'each' | 'digest' | null;
    /**
     * Name
     *
     * Human-readable trigger name.
     */
    name: string;
    /**
     * What the next event of the same session does: {"continue": true, "idle_timeout": "30m"} joins the running task. Null takes the source type's default.
     */
    session?: TriggerSession | null;
    /**
     * Stream Id
     *
     * Stream whose events fire this trigger (required when trigger_type='stream').
     */
    stream_id?: string | null;
    /**
     * Task Definition Id
     *
     * Saved task the trigger runs, of the same agent: its text and parameters are what each firing asks, in place of task_parameters.
     */
    task_definition_id?: string | null;
    /**
     * Task Parameters
     *
     * Parameters merged into the task created when the trigger fires.
     */
    task_parameters?: {
        [key: string]: unknown;
    };
    /**
     * Timezone
     *
     * IANA timezone for cron evaluation (e.g. 'UTC', 'America/New_York').
     */
    timezone?: string;
    /**
     * Trigger Type
     *
     * 'cron' for scheduled, 'stream' to run on the events of a stream (a webhook or a polled provider is a source of a stream).
     */
    trigger_type: 'cron' | 'stream';
};
/**
 * TriggerExecuteRequest
 *
 * Request model for executing a trigger via the event service.
 */
export type TriggerExecuteRequest = {
    /**
     * Events
     */
    events?: Array<{
        [key: string]: unknown;
    }>;
};
/**
 * TriggerExecutionResponse
 *
 * Response model for trigger execution data.
 */
export type TriggerExecutionResponse = {
    /**
     * Cost Usd
     *
     * What the task this run created has spent so far. Null when the run created no task, or the task has not reported a cost yet.
     */
    cost_usd?: number | null;
    /**
     * Error Message
     */
    error_message?: string | null;
    /**
     * Executed At
     */
    executed_at: string;
    /**
     * Execution Time Ms
     */
    execution_time_ms: number;
    /**
     * Fired By
     *
     * Principal who asked for this run, when a person did. Null means the trigger fired itself. Resolve the name through GET /v1/principals.
     */
    fired_by?: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Run Id
     */
    run_id?: string | null;
    /**
     * Status
     */
    status: string;
    /**
     * Task Id
     */
    task_id?: string | null;
    /**
     * Trigger Data
     */
    trigger_data: {
        [key: string]: unknown;
    };
    /**
     * Trigger Id
     */
    trigger_id: string;
    /**
     * Workflow Id
     */
    workflow_id?: string | null;
    /**
     * Event Id
     *
     * The stream event that fired this run; null for a schedule or a manual run.
     */
    event_id?: string | null;
    /**
     * Reason
     *
     * Why the run created no task, when a trigger's filter or condition decided so.
     */
    reason?: string | null;
};
/**
 * TriggerResponse
 *
 * Response model for trigger data.
 */
export type TriggerResponse = {
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * The batch window it fires per; null fires on every event.
     */
    batch?: TriggerBatchWindow | null;
    /**
     * Conditions
     */
    conditions: {
        [key: string]: unknown;
    };
    /**
     * Consecutive Failures
     */
    consecutive_failures: number;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Created By
     */
    created_by: string;
    /**
     * Cron Expression
     */
    cron_expression?: string | null;
    /**
     * Description
     */
    description: string;
    /**
     * Event Filter
     *
     * Which events fire it.
     */
    event_filter?: {
        [key: string]: unknown;
    } | null;
    /**
     * Failure Threshold
     */
    failure_threshold: number;
    /**
     * Id
     */
    id: string;
    /**
     * Is Active
     */
    is_active: boolean;
    /**
     * Last Event At
     *
     * When the trigger's stream last recorded an event.
     */
    last_event_at?: string | null;
    /**
     * Last Execution At
     */
    last_execution_at?: string | null;
    /**
     * Mode
     *
     * How a stream trigger fires: 'each' once per event, 'digest' once per batch window; null for a cron trigger.
     */
    mode?: 'each' | 'digest' | null;
    /**
     * Name
     */
    name: string;
    /**
     * Needs New Owner At
     */
    needs_new_owner_at?: string | null;
    /**
     * Next Run Time
     */
    next_run_time?: string | null;
    /**
     * What the next event of the same session does; null takes the defaults.
     */
    session?: TriggerSession | null;
    /**
     * Status
     *
     * 'needs_owner' when the person who configured it can no longer run its agent; the trigger stays stopped until it is enabled again, and the next event re-checks that person's access.
     */
    status: 'active' | 'inactive' | 'needs_owner';
    /**
     * Stream Id
     *
     * Stream whose events fire this trigger.
     */
    stream_id?: string | null;
    /**
     * Task Definition Id
     *
     * Saved task each firing asks, in place of task_parameters.
     */
    task_definition_id?: string | null;
    /**
     * Task Parameters
     */
    task_parameters: {
        [key: string]: unknown;
    };
    /**
     * Timezone
     */
    timezone?: string | null;
    /**
     * Trigger Type
     */
    trigger_type: string;
    /**
     * Updated At
     */
    updated_at: string;
};
/**
 * TriggerRunResponse
 *
 * Result of firing a trigger once by hand.
 */
export type TriggerRunResponse = {
    /**
     * Execution Id
     */
    execution_id: string;
    /**
     * Reason
     *
     * Why the run was skipped, when it was.
     */
    reason?: string | null;
    /**
     * Status
     *
     * 'started' when a task was created and is now running. 'skipped' when the trigger's own conditions rejected the run -- a real answer about the trigger, not an error.
     */
    status: 'started' | 'skipped';
    /**
     * Task Id
     *
     * The task to watch. Absent when the run was skipped.
     */
    task_id?: string | null;
    /**
     * Trigger Id
     */
    trigger_id: string;
};
/**
 * TriggerSession
 *
 * What happens to the next event of the same session (ADR-0040 §4).
 */
export type TriggerSession = {
    /**
     * Continue
     *
     * The next event with the same session_key joins the same task; null takes the source type's default (continue when it has sessions).
     */
    continue?: boolean | null;
    /**
     * Idle Timeout
     *
     * How long the task waits for the next event, e.g. '30m'.
     */
    idle_timeout?: string | null;
};
/**
 * TriggerSpec
 *
 * Everything about a trigger except the agent it fires.
 *
 * A trigger fires an agent — on a cron schedule (``trigger_type='cron'``) or on
 * the events of a stream (``trigger_type='stream'``). A webhook or a polled
 * provider is a source of a stream (``streams_create_source``) with a stream
 * trigger on it. Creating an agent takes a list of these, because the agent
 * does not exist yet when they are written.
 */
export type TriggerSpec = {
    /**
     * The window a 'digest' trigger fires per: {"window": "1h", "max_events": 50} fires when the hour has passed or 50 events joined, whichever comes first. Null for mode 'each'.
     */
    batch?: TriggerBatchWindow | null;
    /**
     * Conditions
     *
     * Optional conditions evaluated against event data before firing. An LLM condition ({"type": "llm", "description": ...}) must name the chat or decision model instance that evaluates it in "model_id"; each sub-condition of a combined condition names its own.
     */
    conditions?: {
        [key: string]: unknown;
    };
    /**
     * Cron Expression
     *
     * 5- or 6-field cron expression (required when trigger_type='cron').
     */
    cron_expression?: string | null;
    /**
     * Description
     *
     * Short summary of what this trigger does.
     */
    description?: string;
    /**
     * Enabled
     *
     * Whether the trigger is active immediately on creation.
     */
    enabled?: boolean;
    /**
     * Event Filter
     *
     * Which events of the stream fire it: {"kinds": ["push"], "fields": {"body.action": "opened"}}. Empty means every event.
     */
    event_filter?: {
        [key: string]: unknown;
    } | null;
    /**
     * Failure Threshold
     *
     * Auto-disable after this many consecutive failed executions.
     */
    failure_threshold?: number;
    /**
     * Mode
     *
     * How a stream trigger fires; every stream trigger states it, a cron trigger takes none. 'each' runs once per event: a reaction to each event, with no batch. 'digest' runs once per batch window and needs batch: a summary of the events of a period (a summary at fixed times is a cron trigger).
     */
    mode?: 'each' | 'digest' | null;
    /**
     * Name
     *
     * Human-readable trigger name.
     */
    name: string;
    /**
     * What the next event of the same session does: {"continue": true, "idle_timeout": "30m"} joins the running task. Null takes the source type's default.
     */
    session?: TriggerSession | null;
    /**
     * Stream Id
     *
     * Stream whose events fire this trigger (required when trigger_type='stream').
     */
    stream_id?: string | null;
    /**
     * Task Definition Id
     *
     * Saved task the trigger runs, of the same agent: its text and parameters are what each firing asks, in place of task_parameters.
     */
    task_definition_id?: string | null;
    /**
     * Task Parameters
     *
     * Parameters merged into the task created when the trigger fires.
     */
    task_parameters?: {
        [key: string]: unknown;
    };
    /**
     * Timezone
     *
     * IANA timezone for cron evaluation (e.g. 'UTC', 'America/New_York').
     */
    timezone?: string;
    /**
     * Trigger Type
     *
     * 'cron' for scheduled, 'stream' to run on the events of a stream (a webhook or a polled provider is a source of a stream).
     */
    trigger_type: 'cron' | 'stream';
};
/**
 * TriggerStatusResponse
 *
 * Response model for trigger status information.
 */
export type TriggerStatusResponse = {
    /**
     * Consecutive Failures
     */
    consecutive_failures: number;
    /**
     * Is Active
     */
    is_active: boolean;
    /**
     * Last Execution At
     */
    last_execution_at?: string | null;
    /**
     * Schedule Info
     */
    schedule_info?: {
        [key: string]: unknown;
    } | null;
    /**
     * Should Disable Due To Failures
     */
    should_disable_due_to_failures: boolean;
    /**
     * Trigger Id
     */
    trigger_id: string;
};
/**
 * TriggerType
 *
 * Types of triggers supported by the system.
 */
export type TriggerType = 'cron' | 'stream';
/**
 * TriggerUpdate
 *
 * Patch payload for a trigger. All fields optional — unset = unchanged.
 */
export type TriggerUpdate = {
    /**
     * Agent Id
     */
    agent_id?: string | null;
    /**
     * Sent as null, the trigger fires on every event again.
     */
    batch?: TriggerBatchWindow | null;
    /**
     * Conditions
     */
    conditions?: {
        [key: string]: unknown;
    } | null;
    /**
     * Cron Expression
     */
    cron_expression?: string | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Enabled
     *
     * Toggle the trigger active state. Maps to ``is_active`` server-side. REST clients may pass either ``enabled`` (canonical) or ``is_active`` (alias).
     */
    enabled?: boolean | null;
    /**
     * Event Filter
     */
    event_filter?: {
        [key: string]: unknown;
    } | null;
    /**
     * Failure Threshold
     */
    failure_threshold?: number | null;
    /**
     * Name
     */
    name?: string | null;
    session?: TriggerSession | null;
    /**
     * Task Definition Id
     *
     * Sent as null, the trigger asks its own task_parameters text again.
     */
    task_definition_id?: string | null;
    /**
     * Task Parameters
     */
    task_parameters?: {
        [key: string]: unknown;
    } | null;
    /**
     * Timezone
     */
    timezone?: string | null;
};
/**
 * UpcomingItem
 */
export type UpcomingItem = {
    /**
     * Cron Expression
     */
    cron_expression?: string | null;
    /**
     * Fires At
     */
    fires_at: string;
    /**
     * Kind
     */
    kind: string;
    /**
     * Task Id
     */
    task_id?: string | null;
    /**
     * Title
     */
    title: string;
    /**
     * Trigger Id
     */
    trigger_id?: string | null;
};
/**
 * UpdateAllResponse
 */
export type UpdateAllResponse = {
    /**
     * Errors
     */
    errors: number;
    /**
     * Updated
     */
    updated: number;
};
/**
 * UpdateWalletRequest
 */
export type UpdateWalletRequest = {
    credentials?: WalletCredentialsSchema | null;
    mpp_config?: MppConfigSchema | null;
    service_budget_period?: BudgetPeriod | null;
    /**
     * Service Budget Usd
     */
    service_budget_usd?: number | string | null;
    status?: WalletStatus | null;
    wallet_type?: WalletType | null;
    x402_config?: X402ConfigSchema | null;
};
/**
 * UploadPlanEntry
 */
export type UploadPlanEntry = {
    /**
     * Content Type
     */
    content_type?: string | null;
    /**
     * Path
     */
    path: string;
    /**
     * Sha256
     */
    sha256: string;
};
/**
 * UploadPlanRequest
 */
export type UploadPlanRequest = {
    /**
     * Files
     */
    files: Array<UploadPlanEntry>;
};
/**
 * UploadPlanResponse
 */
export type UploadPlanResponse = {
    /**
     * Uploads
     */
    uploads: Array<PlannedUpload>;
};
/**
 * UrlVariableInput
 *
 * A secret value substituted into a ``{name}`` placeholder in the base URL path.
 *
 * The value is stored encrypted in the secret manager; it is never returned.
 */
export type UrlVariableInput = {
    /**
     * Name
     *
     * Placeholder name as written in base_url, e.g. 'token' for '{token}'.
     */
    name: string;
    /**
     * Value
     *
     * Secret value. URL-encoded when substituted into the request URL.
     */
    value: string;
};
/**
 * ValidateRequest
 */
export type ValidateRequest = {
    /**
     * Endpoint Url
     *
     * For type=url: the MCP endpoint URL
     */
    endpoint_url?: string | null;
    /**
     * Headers
     */
    headers?: {
        [key: string]: string;
    };
    /**
     * Name
     */
    name?: string | null;
    /**
     * Type
     *
     * Instance type: url, docker, command
     */
    type: string;
};
/**
 * ValidationError
 */
export type ValidationError = {
    /**
     * Context
     */
    ctx?: {
        [key: string]: unknown;
    };
    /**
     * Input
     */
    input?: unknown;
    /**
     * Location
     */
    loc: Array<string | number>;
    /**
     * Message
     */
    msg: string;
    /**
     * Error Type
     */
    type: string;
};
/**
 * WalletBalanceResponse
 */
export type WalletBalanceResponse = {
    /**
     * Remaining
     */
    remaining: string;
    /**
     * Service Budget Period
     */
    service_budget_period: string;
    /**
     * Service Budget Usd
     */
    service_budget_usd: string;
    /**
     * Total Spent Current Period
     */
    total_spent_current_period: string;
};
/**
 * WalletCredentialsSchema
 */
export type WalletCredentialsSchema = {
    /**
     * Mpp Tempo Key
     */
    mpp_tempo_key?: string | null;
    /**
     * X402 Private Key
     */
    x402_private_key?: string | null;
};
/**
 * WalletExhaustedBlocker
 */
export type WalletExhaustedBlocker = {
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * Agent Name
     */
    agent_name?: string | null;
    /**
     * Budget Usd
     */
    budget_usd: string;
    /**
     * Period
     */
    period: string;
};
/**
 * WalletResponse
 */
export type WalletResponse = {
    /**
     * Agent Id
     */
    agent_id: string;
    /**
     * Created At
     */
    created_at?: string | null;
    /**
     * Has Credentials
     */
    has_credentials?: boolean;
    /**
     * Id
     */
    id: string;
    /**
     * Mpp Config
     */
    mpp_config?: {
        [key: string]: unknown;
    } | null;
    /**
     * Service Budget Period
     */
    service_budget_period: string;
    /**
     * Service Budget Usd
     */
    service_budget_usd: string;
    /**
     * Status
     */
    status: string;
    /**
     * Updated At
     */
    updated_at?: string | null;
    /**
     * Wallet Type
     */
    wallet_type: string;
    /**
     * X402 Config
     */
    x402_config?: {
        [key: string]: unknown;
    } | null;
};
/**
 * WalletStatus
 *
 * Wallet operational status.
 */
export type WalletStatus = 'active' | 'disabled';
/**
 * WalletType
 *
 * Supported wallet types.
 */
export type WalletType = 'x402' | 'mpp' | 'dual';
/**
 * WorkspaceDirectoryResponse
 */
export type WorkspaceDirectoryResponse = {
    /**
     * Path
     */
    path: string;
};
/**
 * WorkspaceEventPage
 */
export type WorkspaceEventPage = {
    /**
     * Events
     */
    events: Array<FeedEventResponse>;
    /**
     * On the first page only (no ?before=).
     */
    facets?: FeedFacetsResponse | null;
    /**
     * Next Before
     *
     * Pass as ?before= for older events; null at the start.
     */
    next_before?: number | null;
};
/**
 * WorkspaceFileDownloadResponse
 */
export type WorkspaceFileDownloadResponse = {
    /**
     * Path
     */
    path: string;
    /**
     * Url
     */
    url: string;
};
/**
 * WorkspaceFileInfo
 */
export type WorkspaceFileInfo = {
    /**
     * Content Type
     */
    content_type?: string | null;
    /**
     * Last Modified
     */
    last_modified?: string | null;
    /**
     * Path
     */
    path: string;
    /**
     * Size
     */
    size: number;
};
/**
 * WorkspaceFileListResponse
 */
export type WorkspaceFileListResponse = {
    /**
     * Directories
     */
    directories?: Array<string>;
    /**
     * Files
     */
    files: Array<WorkspaceFileInfo>;
    /**
     * Truncated
     *
     * True when the workspace holds more than 10000 objects and only the first 10000 are listed.
     */
    truncated?: boolean;
};
/**
 * WorkspaceRegistryCreate
 */
export type WorkspaceRegistryCreate = {
    /**
     * Credentials Secret Id
     *
     * A workspace secret holding the token a private source is read with
     */
    credentials_secret_id?: string | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Mode
     *
     * 'mirror' stores every skill's content when the registry syncs, so an install needs no network; 'upstream' fetches it on first install. A source read with credentials is mirrored.
     */
    mode?: 'mirror' | 'upstream';
    /**
     * Name
     */
    name: string;
    /**
     * Registry Type
     */
    registry_type?: 'skills' | 'agents';
    /**
     * Source Path
     *
     * GitHub: the folder whose skill folders are indexed; the root if unset
     */
    source_path?: string | null;
    /**
     * Source Ref
     *
     * GitHub: branch, tag or commit; the default branch if unset
     */
    source_ref?: string | null;
    /**
     * Source Type
     *
     * 'url': an index in the platform format; 'github': a repository
     */
    source_type: 'url' | 'github';
    /**
     * Source Url
     *
     * The index URL, or the repository as owner/repo
     */
    source_url: string;
    /**
     * Trust
     */
    trust?: 'private' | 'community';
};
/**
 * WorkspaceRegistryRemoved
 */
export type WorkspaceRegistryRemoved = {
    /**
     * Kept Items
     */
    kept_items: number;
    /**
     * Status
     */
    status: 'deleted' | 'retired';
};
/**
 * WorkspaceRegistryUpdate
 */
export type WorkspaceRegistryUpdate = {
    /**
     * Credentials Secret Id
     */
    credentials_secret_id?: string | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Is Active
     */
    is_active?: boolean | null;
    /**
     * Mode
     */
    mode?: 'mirror' | 'upstream' | null;
    /**
     * Name
     */
    name?: string | null;
    /**
     * Source Path
     */
    source_path?: string | null;
    /**
     * Source Ref
     */
    source_ref?: string | null;
    /**
     * Source Url
     */
    source_url?: string | null;
    /**
     * Trust
     */
    trust?: 'private' | 'community' | null;
};
/**
 * WorkspaceResponse
 */
export type WorkspaceResponse = {
    /**
     * Access
     *
     * all: the person reads every folder of the workspace; selected: only the folders shared with them.
     */
    access?: 'all' | 'selected';
    /**
     * Archived At
     *
     * When the workspace was archived; null for one in use.
     */
    archived_at?: string | null;
    /**
     * Can Administer
     */
    can_administer: boolean;
    /**
     * Id
     */
    id: string;
    /**
     * Logo Url
     */
    logo_url?: string | null;
    /**
     * Name
     */
    name: string;
    /**
     * Owner User Id
     */
    owner_user_id: string;
    /**
     * Slug
     */
    slug: string;
};
/**
 * WorkspaceSettingsResponse
 */
export type WorkspaceSettingsResponse = {
    /**
     * Monthly Cap Usd
     */
    monthly_cap_usd: string | null;
};
/**
 * WorkspaceSettingsUpdate
 */
export type WorkspaceSettingsUpdate = {
    /**
     * Monthly Cap Usd
     */
    monthly_cap_usd: number | string | null;
};
/**
 * X402ConfigSchema
 */
export type X402ConfigSchema = {
    /**
     * Facilitator Url
     */
    facilitator_url?: string;
    /**
     * Network
     */
    network?: string;
    /**
     * Scheme
     */
    scheme?: string;
    /**
     * Signer Type
     */
    signer_type?: string;
};
/**
 * SyncResponse
 */
export type AgentareaApiApiV1AccessControlSyncResponse = {
    /**
     * Collections
     */
    collections: number;
    /**
     * Written
     */
    written: number;
};
/**
 * ModelSpecResponse
 */
export type AgentareaApiApiV1ModelSpecsModelSpecResponse = {
    /**
     * Cache Creation Input Cost Per Token
     */
    cache_creation_input_cost_per_token?: string | null;
    /**
     * Cached Input Cost Per Token
     */
    cached_input_cost_per_token?: string | null;
    /**
     * Context Window
     */
    context_window: number | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Default Context Strategy
     */
    default_context_strategy: string | null;
    /**
     * Description
     */
    description: string | null;
    /**
     * Display Name
     */
    display_name: string;
    /**
     * Id
     */
    id: string;
    /**
     * Input Cost Per Token
     */
    input_cost_per_token?: string | null;
    /**
     * Is Active
     */
    is_active: boolean;
    kind?: ModelKind;
    /**
     * Max Output Tokens
     */
    max_output_tokens?: number | null;
    /**
     * Model Name
     */
    model_name: string;
    /**
     * Output Cost Per Image
     */
    output_cost_per_image?: string | null;
    /**
     * Output Cost Per Token
     */
    output_cost_per_token?: string | null;
    /**
     * Output Cost Per Video Per Second
     */
    output_cost_per_video_per_second?: string | null;
    /**
     * Provider Key
     */
    provider_key?: string | null;
    /**
     * Provider Name
     */
    provider_name?: string | null;
    /**
     * Provider Spec Id
     */
    provider_spec_id: string;
    /**
     * Supports Function Calling
     */
    supports_function_calling?: boolean | null;
    /**
     * Supports Reasoning
     */
    supports_reasoning?: boolean | null;
    /**
     * Supports Vision
     */
    supports_vision?: boolean | null;
    /**
     * Updated At
     */
    updated_at: string;
};
/**
 * ModelSpecResponse
 */
export type AgentareaApiApiV1ProviderSpecsModelSpecResponse = {
    /**
     * Cache Creation Input Cost Per Token
     */
    cache_creation_input_cost_per_token?: string | null;
    /**
     * Cached Input Cost Per Token
     */
    cached_input_cost_per_token?: string | null;
    /**
     * Context Window
     */
    context_window: number | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Description
     */
    description: string | null;
    /**
     * Display Name
     */
    display_name: string;
    /**
     * Id
     */
    id: string;
    /**
     * Input Cost Per Token
     */
    input_cost_per_token?: string | null;
    /**
     * Is Active
     */
    is_active: boolean;
    kind?: ModelKind;
    /**
     * Max Output Tokens
     */
    max_output_tokens?: number | null;
    /**
     * Model Name
     */
    model_name: string;
    /**
     * Output Cost Per Image
     */
    output_cost_per_image?: string | null;
    /**
     * Output Cost Per Token
     */
    output_cost_per_token?: string | null;
    /**
     * Output Cost Per Video Per Second
     */
    output_cost_per_video_per_second?: string | null;
    /**
     * Provider Spec Id
     */
    provider_spec_id: string;
    /**
     * Supports Function Calling
     */
    supports_function_calling?: boolean | null;
    /**
     * Supports Reasoning
     */
    supports_reasoning?: boolean | null;
    /**
     * Supports Vision
     */
    supports_vision?: boolean | null;
    /**
     * Updated At
     */
    updated_at: string;
};
/**
 * SyncResponse
 */
export type AgentareaApiApiV1RegistriesSyncResponse = {
    /**
     * New Specs
     */
    new_specs: number;
    /**
     * Skipped
     */
    skipped?: number;
    /**
     * Skipped Items
     */
    skipped_items?: Array<SkippedItem>;
    /**
     * Total
     */
    total: number;
    /**
     * Unchanged
     */
    unchanged: number;
    /**
     * Updates Flagged
     */
    updates_flagged: number;
};
/**
 * OAuthConsentClient
 */
export type OAuthConsentClient = {
    /**
     * Client Id
     */
    client_id: string;
    /**
     * Client Name
     */
    client_name: string;
    /**
     * Client Uri
     */
    client_uri: string;
    /**
     * Logo Uri
     */
    logo_uri: string;
    /**
     * Redirect Uris
     */
    redirect_uris: Array<string>;
};
/**
 * OAuthConsentResponse
 *
 * A consent request of this API's authorization server: the client, and what accepting grants it. `api` reaches the whole account and is granted only to first-party clients; `mcp` reaches MCP in one workspace the user picks.
 */
export type OAuthConsentResponse = {
    client: OAuthConsentClient;
    /**
     * Redirect Uri
     *
     * Where accepting sends the authorization code; empty when the request names none and the client registered several.
     */
    redirect_uri: string;
    /**
     * First Party
     */
    first_party: boolean;
    /**
     * Access
     */
    access: 'mcp' | 'api';
    /**
     * Scopes
     */
    scopes: Array<string>;
    /**
     * Resource
     *
     * The MCP address the client asked a token for
     */
    resource: string | null;
};
/**
 * OAuthConsentDecision
 */
export type OAuthConsentDecision = {
    /**
     * Challenge
     */
    challenge: string;
    /**
     * Action
     */
    action: 'accept' | 'reject';
    /**
     * Workspaces
     *
     * Slugs or ids of the workspaces an `mcp` grant reaches; at least one to accept one.
     */
    workspaces?: Array<string> | null;
};
/**
 * OAuthConsentRedirect
 */
export type OAuthConsentRedirect = {
    /**
     * Redirect To
     */
    redirect_to: string;
};
/**
 * MemberWorkResponse
 *
 * What a member owns in a workspace that removing them keeps running or stops.
 */
export type MemberWorkResponse = {
    /**
     * Lent Connections
     *
     * Their personal connections lent to at least one agent.
     */
    lent_connections: number;
    /**
     * Runs
     *
     * Runs they started that have not finished.
     */
    runs: number;
    /**
     * Stream Sources
     *
     * Stream sources they added that run.
     */
    stream_sources: number;
    /**
     * Triggers
     *
     * Their active triggers.
     */
    triggers: number;
    /**
     * User Id
     */
    user_id: string;
};
/**
 * InvitationGrant
 */
export type InvitationGrant = {
    /**
     * Project Id
     */
    project_id: string;
    /**
     * Role
     */
    role: 'viewer' | 'editor';
};
/**
 * FolderPermissionSubject
 */
export type FolderPermissionSubject = {
    /**
     * Email
     */
    email: string | null;
    /**
     * Id
     */
    id: string | null;
    /**
     * Name
     */
    name: string | null;
    /**
     * Picture
     *
     * The http(s) address of the person's photo, from their sign-in provider.
     */
    picture?: string | null;
};
/**
 * FolderPermissionSource
 */
export type FolderPermissionSource = {
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name?: string | null;
    /**
     * Type
     */
    type: 'folder' | 'workspace';
};
/**
 * FolderPermissionResponse
 */
export type FolderPermissionResponse = {
    /**
     * Id
     *
     * u_<user id> for a person in the workspace, i_<invitation id> for one invited.
     */
    id: string;
    /**
     * Inherited
     *
     * Inherited permissions come from a folder above or from the workspace and are read-only here.
     */
    inherited: boolean;
    /**
     * Inherited From
     */
    inherited_from: FolderPermissionSource | null;
    /**
     * Role
     */
    role: 'viewer' | 'editor' | 'manager';
    /**
     * Status
     */
    status: 'active' | 'pending';
    subject: FolderPermissionSubject;
    /**
     * Type
     */
    type: 'user';
    /**
     * App Role
     *
     * Role over the apps shared into the folder; null for none.
     */
    app_role: 'apps.viewer' | 'apps.operator' | null;
};
/**
 * FolderPermissionSubjectInput
 *
 * A member by id, or a person by email (an invitation is made when they are not in the workspace).
 */
export type FolderPermissionSubjectInput = {
    /**
     * Email
     */
    email?: string | null;
    /**
     * Id
     */
    id?: string | null;
};
/**
 * FolderPermissionCreate
 */
export type FolderPermissionCreate = {
    /**
     * Role
     */
    role: 'viewer' | 'editor' | 'manager';
    subject: FolderPermissionSubjectInput;
    /**
     * App Role
     *
     * Role over the apps shared into the folder; null takes it, absent keeps it. Given to members only.
     */
    app_role?: 'apps.viewer' | 'apps.operator' | null;
};
/**
 * FolderPermissionUpdate
 */
export type FolderPermissionUpdate = {
    /**
     * Role
     */
    role: 'viewer' | 'editor' | 'manager';
    /**
     * App Role
     *
     * Role over the apps shared into the folder; null takes it, absent keeps it. Given to members only.
     */
    app_role?: 'apps.viewer' | 'apps.operator' | null;
};
/**
 * FolderAppVerification
 */
export type FolderAppVerification = {
    /**
     * Status
     */
    status: string;
};
/**
 * FolderAppResponse
 *
 * An MCP instance linked to a folder, as its app page renders it.
 */
export type FolderAppResponse = {
    /**
     * Access
     */
    access: 'none' | 'read_only' | 'full';
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
    /**
     * Tools
     */
    tools: Array<{
        [key: string]: unknown;
    }>;
    /**
     * Transport
     */
    transport: string;
    verification: FolderAppVerification;
};
/**
 * FolderLinkResponse
 *
 * A folder's link: whoever signs in through its MCP address joins the folder with its roles.
 */
export type FolderLinkResponse = {
    /**
     * Id
     */
    id: string;
    /**
     * Project Id
     */
    project_id: string;
    /**
     * Mcp Url
     */
    mcp_url: string;
    /**
     * Role
     */
    role: 'viewer' | 'editor';
    /**
     * App Role
     */
    app_role: string | null;
    /**
     * Email Domain
     */
    email_domain: string | null;
    /**
     * Created At
     */
    created_at: string;
};
/**
 * FolderLinkState
 */
export type FolderLinkState = {
    link: FolderLinkResponse | null;
};
/**
 * FolderLinkSet
 */
export type FolderLinkSet = {
    /**
     * Role
     */
    role: 'viewer' | 'editor';
    /**
     * App Role
     */
    app_role?: 'apps.viewer' | 'apps.operator' | null;
    /**
     * Email Domain
     *
     * Admit only addresses at this domain that the person verified
     */
    email_domain?: string | null;
    /**
     * Reset
     *
     * Turn the current link off first, so the link gets a new address
     */
    reset?: boolean;
};
/**
 * FolderLinkJoin
 *
 * What joining a folder link gives, and where.
 */
export type FolderLinkJoin = {
    /**
     * Workspace
     */
    workspace: {
        /**
         * Slug
         */
        slug: string;
        /**
         * Name
         */
        name: string;
    };
    /**
     * Folder
     */
    folder: {
        /**
         * Id
         */
        id: string;
        /**
         * Name
         */
        name: string;
    };
    /**
     * Role
     */
    role: 'viewer' | 'editor';
    /**
     * App Role
     */
    app_role: string | null;
    /**
     * Email Domain
     */
    email_domain: string | null;
};
/**
 * WorkspaceTask
 *
 * A task, with the workspace it runs in.
 */
export type WorkspaceTask = {
    /**
     * Workspace Id
     *
     * Id of the workspace it belongs to
     */
    workspace_id: string;
    /**
     * Workspace Slug
     *
     * Slug of the workspace it belongs to
     */
    workspace_slug: string;
    task: TaskWithAgent;
};
/**
 * WorkspaceToolCallApproval
 *
 * A tool call approval, with the workspace it was asked in.
 */
export type WorkspaceToolCallApproval = {
    /**
     * Workspace Id
     *
     * Id of the workspace it belongs to
     */
    workspace_id: string;
    /**
     * Workspace Slug
     *
     * Slug of the workspace it belongs to
     */
    workspace_slug: string;
    approval: ToolCallApprovalResponse;
};
/**
 * MyInboxResponse
 *
 * What waits on the caller across every workspace they read.
 */
export type MyInboxResponse = {
    /**
     * Tasks
     */
    tasks: Array<WorkspaceTask>;
    /**
     * Tool Calls
     */
    tool_calls: Array<WorkspaceToolCallApproval>;
};
/**
 * SidebarPin
 *
 * Something kept at hand: an app, a page or a tile, in one place.
 */
export type SidebarPin = {
    /**
     * Kind
     */
    kind: 'app' | 'page' | 'tile' | 'block';
    /**
     * Ref
     *
     * For an app: <MCP connection id>/<tool name>. For a page: the path of an .html file in the workspace files. For a tile of an app, on the dashboard or the overview: <MCP connection id>/<tile name>. For a block, one of the platform's own tiles, on the dashboard only: attention, agents, spend or schedule, a slash and its size, such as spend/small.
     */
    ref: string;
    /**
     * Place
     *
     * Where it is shown: the sidebar, the workspace's dashboard, or the overview of all of a person's workspaces.
     */
    place?: 'sidebar' | 'dashboard' | 'overview';
};
/**
 * SidebarPins
 */
export type SidebarPins = {
    /**
     * Pins
     */
    pins: Array<SidebarPin>;
};
/**
 * CreateProjectDirectoryRequest
 */
export type CreateProjectDirectoryRequest = {
    /**
     * Path
     */
    path: string;
};
/**
 * ProjectDirectoryResponse
 */
export type ProjectDirectoryResponse = {
    /**
     * Path
     */
    path: string;
};
/**
 * ConnectionList
 *
 * One page of connections and how many the caller may read.
 */
export type ConnectionList = {
    /**
     * Items
     */
    items: Array<ConnectionResponse>;
    /**
     * Total
     *
     * Every connection the caller may read, of the kind asked for.
     */
    total: number;
};
/**
 * ConnectionResponse
 *
 * A connection of either kind (ADR-0071): its own fields, the caller's rights on it, and its kind's fields in the object named by its kind; the other kind's object is null.
 */
export type ConnectionResponse = {
    /**
     * Id
     */
    id: string;
    /**
     * Kind
     */
    kind: 'mcp' | 'openapi';
    /**
     * Name
     */
    name: string;
    /**
     * Description
     */
    description: string | null;
    /**
     * Auth Config Id
     */
    auth_config_id: string | null;
    /**
     * Managed By
     */
    managed_by: string | null;
    /**
     * Cost
     */
    cost: {
        [key: string]: unknown;
    } | null;
    /**
     * Last Dispatch
     */
    last_dispatch: {
        [key: string]: unknown;
    } | null;
    /**
     * Personal
     */
    personal: boolean;
    /**
     * Is Owner
     */
    is_owner: boolean;
    /**
     * Can Edit
     *
     * Whether the caller may change the connection; never for one the platform manages.
     */
    can_edit: boolean;
    /**
     * Can Manage
     *
     * Whether the caller may delete the connection; never for one the platform manages.
     */
    can_manage: boolean;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Updated At
     */
    updated_at: string;
    /**
     * Mcp
     *
     * An MCP server's own fields, as MCPServerInstanceResponse has them; null for an API connection.
     */
    mcp: {
        [key: string]: unknown;
    } | null;
    /**
     * Openapi
     *
     * An API connection's own fields, as OpenAPIConnectionResponse has them; null for an MCP server.
     */
    openapi: {
        [key: string]: unknown;
    } | null;
};
/**
 * ConnectionCreate
 */
export type ConnectionCreate = {
    /**
     * Kind
     */
    kind: 'mcp' | 'openapi';
    /**
     * Name
     */
    name: string;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Mcp
     *
     * For kind mcp: MCPServerInstanceCreate's fields other than name and description.
     */
    mcp?: {
        [key: string]: unknown;
    } | null;
    /**
     * Openapi
     *
     * For kind openapi: OpenAPIConnectionCreate's fields other than name and description.
     */
    openapi?: {
        [key: string]: unknown;
    } | null;
};
/**
 * ConnectionUpdate
 */
export type ConnectionUpdate = {
    /**
     * Name
     */
    name?: string;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Cost
     */
    cost?: {
        [key: string]: unknown;
    } | null;
    /**
     * Mcp
     *
     * For an MCP server: MCPServerInstanceUpdate's other fields.
     */
    mcp?: {
        [key: string]: unknown;
    } | null;
    /**
     * Openapi
     *
     * For an API connection: OpenAPIConnectionUpdate's other fields.
     */
    openapi?: {
        [key: string]: unknown;
    } | null;
};
/**
 * ProjectConnectionRef
 *
 * A connection linked to the folder, of either kind (ADR-0071).
 */
export type ProjectConnectionRef = {
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
    /**
     * Kind
     */
    kind: 'mcp' | 'openapi';
    /**
     * Shared
     *
     * Shared into this folder: whoever holds an app role here may open it. Set on GET of one project.
     */
    shared?: boolean;
    /**
     * Access
     *
     * What the caller may do with it: none, read-only tools, or every tool. Set on GET of one project.
     */
    access?: 'none' | 'read_only' | 'full';
};
/**
 * DataplaneJoinTokenCreate
 */
export type DataplaneJoinTokenCreate = {
    /**
     * Expires At
     *
     * When the token stops admitting machines; null never.
     */
    expires_at?: string | null;
    /**
     * Max Uses
     *
     * The most machines the token admits; null: no limit but the workspace's.
     */
    max_uses?: number | null;
    /**
     * Name
     */
    name: string;
};
/**
 * DataplaneJoinTokenResponse
 */
export type DataplaneJoinTokenResponse = {
    /**
     * Created At
     */
    created_at: string;
    /**
     * Created By
     */
    created_by: string;
    /**
     * Expires At
     */
    expires_at: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Max Uses
     */
    max_uses: number | null;
    /**
     * Name
     */
    name: string;
    /**
     * Prefix
     *
     * The token's first characters, to recognise it by.
     */
    prefix: string;
    /**
     * Revoked At
     */
    revoked_at: string | null;
    /**
     * Uses
     *
     * The machines the token has admitted.
     */
    uses: number;
};
/**
 * DataplaneJoinTokenCreated
 */
export type DataplaneJoinTokenCreated = {
    /**
     * Created At
     */
    created_at: string;
    /**
     * Created By
     */
    created_by: string;
    /**
     * Expires At
     */
    expires_at: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Max Uses
     */
    max_uses: number | null;
    /**
     * Name
     */
    name: string;
    /**
     * Prefix
     */
    prefix: string;
    /**
     * Revoked At
     */
    revoked_at: string | null;
    /**
     * Token
     *
     * The join token. It is shown once.
     */
    token: string;
    /**
     * Uses
     *
     * The machines the token has admitted.
     */
    uses: number;
};
/**
 * DataplaneResponse
 */
export type DataplaneResponse = {
    /**
     * Backend
     *
     * docker or kubernetes, as the machine reported.
     */
    backend: string;
    /**
     * Connected
     *
     * The machine holds a socket to the control plane now.
     */
    connected: boolean;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Id
     */
    id: string;
    /**
     * Join Token Id
     */
    join_token_id: string | null;
    /**
     * Last Seen At
     */
    last_seen_at: string | null;
    /**
     * Name
     */
    name: string;
    /**
     * Revoked At
     */
    revoked_at: string | null;
    /**
     * Version
     */
    version: string;
    /**
     * Roles
     *
     * What the machine does, as it reported: mcp (it hosts MCP workloads), harness (it runs harness turns).
     */
    roles: Array<string>;
    /**
     * Harnesses
     *
     * The harnesses the machine can run turns with, as it reported: codex, claude, or an ACP command.
     */
    harnesses: Array<string>;
};
/**
 * DataplaneRegistryCredentialCreate
 */
export type DataplaneRegistryCredentialCreate = {
    /**
     * Registry
     *
     * The registry's host, with a port when it has one, as images name it: ghcr.io, registry.example.com:5000. docker.io for Docker Hub.
     */
    registry: string;
    /**
     * Secret Id
     *
     * The workspace secret holding the password or access token.
     */
    secret_id: string;
    /**
     * Username
     */
    username: string;
};
/**
 * DataplaneRegistryCredentialResponse
 */
export type DataplaneRegistryCredentialResponse = {
    /**
     * Created At
     */
    created_at: string;
    /**
     * Created By
     */
    created_by: string;
    /**
     * Id
     */
    id: string;
    /**
     * Registry
     */
    registry: string;
    /**
     * Secret Id
     */
    secret_id: string;
    /**
     * Username
     */
    username: string;
};
/**
 * TaskStep
 *
 * One step of a task, run once the steps it comes after are done: either a saved task (task_definition_id), or an agent (agent_id) and what it is asked (description).
 */
export type TaskStep = {
    /**
     * Key
     *
     * The step's name within this task.
     */
    key: string;
    /**
     * Task Definition Id
     *
     * UUID of the saved task the step runs; one without steps of its own. It brings its own agent, description, parameters and acceptance.
     */
    task_definition_id?: string | null;
    /**
     * Agent Id
     *
     * UUID of the agent that does the step.
     */
    agent_id?: string | null;
    /**
     * Description
     *
     * What that agent is asked.
     */
    description?: string | null;
    /**
     * Parameters
     *
     * The step's task parameters, as on a run.
     */
    parameters?: {
        [key: string]: unknown;
    } | null;
    /**
     * Acceptance
     *
     * Optional check of the step's result; the steps after it wait until it passes.
     */
    acceptance?: TaskAcceptance | null;
    /**
     * After
     *
     * Keys of the steps that must finish first. Steps waiting for nothing unfinished run at the same time.
     */
    after?: Array<string>;
};
/**
 * ClientDataplane
 */
export type ClientDataplane = {
    /**
     * Dataplane Id
     *
     * The machine the client's turns run on; null unbinds the client.
     */
    dataplane_id: string | null;
};
/**
 * TaskToolSettings
 *
 * Settings of a saved task an agent runs as a tool.
 */
export type TaskToolSettings = {
    /**
     * Agent Id
     *
     * The agent the saved task runs; filled in when the tool is saved.
     */
    agent_id?: string | null;
    /**
     * Description Override
     *
     * When to run the task, told to the model in place of the task's own text.
     */
    description_override?: string | null;
    /**
     * Requires User Confirmation
     */
    requires_user_confirmation?: boolean | null;
    /**
     * Task Definition Id
     *
     * The saved task.
     */
    task_definition_id: string;
};
/**
 * TaskToolConfig
 *
 * A saved task as a tool: the agent runs it with a message of its own and waits for its result.
 */
export type TaskToolConfig = {
    /**
     * Name
     */
    name: string;
    settings: TaskToolSettings;
    /**
     * Type
     */
    type?: 'task';
};
/**
 * ConnectionAccountsRequest
 */
export type ConnectionAccountsRequest = {
    /**
     * Accounts
     */
    accounts: 'workspace' | 'end_user';
};
/**
 * ConnectionAccountsModeResponse
 */
export type ConnectionAccountsModeResponse = {
    /**
     * Accounts
     */
    accounts: 'workspace' | 'end_user';
};
/**
 * ConnectionAccountResponse
 *
 * An end user's own account behind a connection.
 */
export type ConnectionAccountResponse = {
    /**
     * Id
     */
    id: string;
    /**
     * Connection Id
     */
    connection_id: string;
    /**
     * End User Id
     */
    end_user_id: string;
    /**
     * Label
     *
     * The account's name at the service; null when it could not be read.
     */
    label: string | null;
    /**
     * Status
     *
     * pending: signed in, not confirmed yet, nothing calls through it. reauth_required: the service no longer accepts the sign-in.
     */
    status: 'pending' | 'active' | 'reauth_required';
    /**
     * Created At
     */
    created_at: string;
    /**
     * Updated At
     */
    updated_at: string;
};
/**
 * ConnectionAccountListResponse
 */
export type ConnectionAccountListResponse = {
    /**
     * Items
     */
    items: Array<ConnectionAccountResponse>;
    /**
     * Connect Host
     *
     * The app's own host its customers connect on; null when they do on AgentArea's.
     */
    connect_host: string | null;
    /**
     * Redirect Uri
     *
     * The redirect URI the connection's OAuth app must allow for its customers.
     */
    redirect_uri: string;
};
/**
 * ConnectionAccountConfirmRequest
 */
export type ConnectionAccountConfirmRequest = {
    /**
     * End User Id
     *
     * Who your own session says came back.
     */
    end_user_id: string;
    /**
     * Connect Code
     *
     * The code the browser returned with. An API key needs it; a signed-in member may confirm without one.
     */
    connect_code?: string | null;
};
/**
 * ConnectSessionRequest
 */
export type ConnectSessionRequest = {
    /**
     * End User Id
     *
     * Your own id for the person who will connect their account.
     */
    end_user_id: string;
    /**
     * App Name
     *
     * The name the page shows; the workspace's when omitted.
     */
    app_name?: string | null;
    /**
     * Return Url
     *
     * An https address the browser returns to with account_id and connect_code.
     */
    return_url?: string | null;
    /**
     * Expires In
     *
     * Seconds the link lives; 900 when omitted.
     */
    expires_in?: number | null;
};
/**
 * ConnectSessionResponse
 */
export type ConnectSessionResponse = {
    /**
     * Url
     */
    url: string;
    /**
     * Expires At
     */
    expires_at: string;
};
/**
 * ConnectPageResponse
 */
export type ConnectPageResponse = {
    /**
     * App Name
     */
    app_name: string;
    /**
     * Connection Name
     */
    connection_name: string;
    /**
     * Icon Url
     *
     * The service's logo.
     */
    icon_url: string | null;
    /**
     * Own Address
     *
     * The page is on the app's own host and does not name AgentArea.
     */
    own_address: boolean;
};
/**
 * ConnectStartResponse
 */
export type ConnectStartResponse = {
    /**
     * Authorize Url
     */
    authorize_url: string;
    /**
     * Browser Secret
     *
     * Kept by the browser that started; the finish needs it.
     */
    browser_secret: string;
};
/**
 * ConnectFinishRequest
 */
export type ConnectFinishRequest = {
    /**
     * Token
     */
    token: string;
    /**
     * Browser Secret
     */
    browser_secret: string;
};
/**
 * ConnectFinishResponse
 */
export type ConnectFinishResponse = {
    /**
     * App Name
     */
    app_name: string;
    /**
     * Connection Name
     */
    connection_name: string;
    /**
     * Icon Url
     *
     * The service's logo.
     */
    icon_url: string | null;
    /**
     * Location
     *
     * Where the app wants the browser back; null when the link named nowhere.
     */
    location: string | null;
    /**
     * Own Address
     *
     * The page is on the app's own host and does not name AgentArea.
     */
    own_address: boolean;
};
/**
 * MyEventLine
 *
 * An event as a list shows it: its envelope, no body, and what a row says of it.
 */
export type MyEventLine = {
    /**
     * Sequence
     */
    sequence: number;
    /**
     * Event Id
     */
    event_id: string;
    /**
     * Stream Id
     */
    stream_id: string;
    /**
     * Source Id
     */
    source_id?: string | null;
    /**
     * Source Type
     */
    source_type?: string | null;
    /**
     * Kind
     */
    kind: string;
    /**
     * Session Key
     */
    session_key?: string | null;
    /**
     * Sender
     */
    sender?: string | null;
    /**
     * Summary
     */
    summary?: string | null;
    /**
     * Received At
     */
    received_at: string;
    /**
     * Occurred At
     */
    occurred_at: string;
    /**
     * Attachments
     *
     * How many files the event carries.
     */
    attachments: number;
    /**
     * Title
     *
     * What it is about, in the sender's words; null when it does not say.
     */
    title?: string | null;
    /**
     * Text
     *
     * One line of what else it says; null when that is nothing.
     */
    text?: string | null;
    /**
     * Sender Name
     *
     * Who wrote it, where the sender is an id and the event names them.
     */
    sender_name?: string | null;
    /**
     * Source Host
     *
     * The host its poll source reads.
     */
    source_host?: string | null;
};
/**
 * MyEventStream
 */
export type MyEventStream = {
    /**
     * Id
     */
    id: string;
    /**
     * Name
     */
    name: string;
    /**
     * Kind
     */
    kind: string;
    /**
     * Source Types
     *
     * The source types of the stream's sources, the first added first.
     */
    source_types: Array<string>;
};
/**
 * MissingWorkspace
 *
 * A workspace the answer says nothing about.
 */
export type MissingWorkspace = {
    /**
     * Workspace Id
     */
    workspace_id: string;
    /**
     * Reason
     *
     * no_access: the caller belongs to it and does not read its events. unavailable: it could not be read now.
     */
    reason: 'no_access' | 'unavailable';
};
/**
 * MyEvent
 */
export type MyEvent = {
    /**
     * Workspace Id
     */
    workspace_id: string;
    /**
     * Workspace Slug
     */
    workspace_slug: string;
    stream: MyEventStream;
    event: MyEventLine;
};
/**
 * MyEventPage
 */
export type MyEventPage = {
    /**
     * Events
     */
    events: Array<MyEvent>;
    /**
     * Next Before
     *
     * Pass as ?before= for older events; null at the start.
     */
    next_before?: number | null;
    /**
     * Missing
     *
     * Workspaces the answer says nothing about; the others are complete.
     */
    missing: Array<MissingWorkspace>;
};
/**
 * MyAlert
 */
export type MyAlert = {
    /**
     * Workspace Id
     */
    workspace_id: string;
    /**
     * Workspace Slug
     */
    workspace_slug: string;
    stream: MyEventStream;
    event: MyEventLine;
    /**
     * Times
     *
     * How often it came since it was last resolved.
     */
    times: number;
    /**
     * First At
     */
    first_at: string;
    /**
     * Last At
     */
    last_at: string;
    /**
     * Resolved Sequence
     *
     * The sequence of the resolution before it; 0 when there was none since ?since=.
     */
    resolved_sequence: number;
};
/**
 * MyAlertList
 */
export type MyAlertList = {
    /**
     * Alerts
     */
    alerts: Array<MyAlert>;
    /**
     * Truncated
     *
     * More are open than ?limit=.
     */
    truncated: boolean;
    /**
     * Missing
     *
     * Workspaces the answer says nothing about; the others are complete.
     */
    missing: Array<MissingWorkspace>;
};
/**
 * FreeComputeResponse
 */
export type FreeComputeResponse = {
    /**
     * Left
     */
    left: string;
    /**
     * Monthly
     */
    monthly: string;
    /**
     * Renews At
     */
    renews_at: string;
};
/**
 * AgentCreateRequest
 *
 * ``AgentCreate`` plus the triggers created with the agent.
 */
export type AgentCreateRequestWritable = {
    /**
     * A2Ui Enabled
     *
     * Expose this agent over the A2UI protocol.
     */
    a2ui_enabled?: boolean | null;
    /**
     * Agent Type
     *
     * DEPRECATED — stored and echoed back, but the runtime never reads it, so every agent behaves as 'stateless' regardless of this value. Conversation history does not currently survive across runs. Do not branch on this field.
     *
     * @deprecated
     */
    agent_type?: 'stateless' | 'stateful';
    /**
     * Check the agent's final answer for leaks (other scripts, tool names, codes, JSON, stack traces) and have the model rewrite it once before the person sees it. Null leaves it off. A governance safety rule that sets answer_check overrides this setting.
     */
    answer_check?: AnswerCheckPolicy | null;
    /**
     * Client Id
     *
     * A Codex or Claude Code client of this workspace whose runner runs the agent's tasks on the CLI's subscription; null runs them on the platform's own loop and model.
     */
    client_id?: string | null;
    /**
     * Description
     *
     * Short summary of what the agent does.
     */
    description?: string;
    /**
     * Instruction
     *
     * System prompt / behavioural instructions for the agent.
     */
    instruction?: string;
    /**
     * Model Id
     *
     * UUID of a model instance in this workspace (see GET /v1/model-instances). Null means no model is bound yet and the agent cannot be run.
     */
    model_id?: string | null;
    /**
     * Name
     *
     * Human-readable agent name (unique per workspace).
     */
    name: string;
    /**
     * Planning
     *
     * Enable explicit planning step before execution.
     */
    planning?: boolean | null;
    /**
     * Reasoning Effort
     *
     * A reasoning level the model takes, e.g. low or high; the catalog lists each model's levels. Unset keeps the model's default. Not together with reasoning_max_tokens.
     */
    reasoning_effort?: string | null;
    /**
     * Reasoning Max Tokens
     *
     * A token budget for the model's reasoning, a positive integer. Unset keeps the model's default. Not together with reasoning_effort.
     */
    reasoning_max_tokens?: number | null;
    /**
     * Skill Ids
     *
     * UUIDs of skills to attach to the agent.
     */
    skill_ids?: Array<string> | null;
    /**
     * Tools
     *
     * Tools attached to the agent (code/connection/agent). Required: pass [] for an agent with no tools. Built-in toolsets and their groups are listed by GET /v1/agents/tools.
     */
    tools: Array<CodeToolConfig | AgentToolConfig | ConnectionToolConfigWritable | TaskToolConfig>;
    /**
     * Triggers
     *
     * Triggers that start the agent: cron schedules, or stream triggers on a stream whose sources are webhooks and polled providers. Created with the agent; if any cannot be created, neither the agent nor any trigger is kept.
     */
    triggers?: Array<TriggerSpec>;
};
/**
 * AgentPresetResponse
 *
 * A starting point for a new agent: applying it fills the create form.
 */
export type AgentPresetResponseWritable = {
    /**
     * Description
     */
    description?: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Instruction
     */
    instruction?: string;
    /**
     * Name
     */
    name: string;
    /**
     * Preferred Models
     */
    preferred_models?: Array<string>;
    /**
     * Skills
     */
    skills: Array<PresetSkillResponse>;
    /**
     * Tools
     */
    tools: Array<CodeToolConfig | AgentToolConfig | ConnectionToolConfigWritable | TaskToolConfig>;
    /**
     * Triggers
     */
    triggers: Array<TriggerSpec>;
    /**
     * Unavailable Skills
     */
    unavailable_skills?: Array<string>;
};
/**
 * AgentResponse
 */
export type AgentResponseWritable = {
    /**
     * A2A Url
     */
    a2a_url?: string | null;
    /**
     * A2Ui Enabled
     */
    a2ui_enabled?: boolean | null;
    /**
     * Agent Type
     */
    agent_type?: string;
    answer_check?: AnswerCheckPolicy | null;
    /**
     * Can Invoke
     *
     * Whether the caller may run the agent.
     */
    can_invoke?: boolean;
    client?: AgentClientSummary | null;
    /**
     * Client Id
     */
    client_id?: string | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Id
     */
    id: string;
    /**
     * Instruction
     */
    instruction?: string | null;
    /**
     * Is Catalog
     */
    is_catalog?: boolean;
    /**
     * Is Platform
     *
     * The workspace's built-in AgentArea agent: it answers a chat that names no agent and is never archived.
     */
    is_platform?: boolean;
    /**
     * Model Id
     */
    model_id?: string | null;
    /**
     * Name
     */
    name: string;
    /**
     * Planning
     */
    planning?: boolean | null;
    /**
     * Reasoning Effort
     */
    reasoning_effort?: string | null;
    /**
     * Reasoning Max Tokens
     */
    reasoning_max_tokens?: number | null;
    /**
     * Registry Item Id
     */
    registry_item_id?: string | null;
    /**
     * Skills
     */
    skills?: Array<{
        [key: string]: unknown;
    }> | null;
    /**
     * Slug
     */
    slug: string;
    /**
     * Status
     */
    status: string;
    /**
     * Tools
     */
    tools?: Array<CodeToolConfig | AgentToolConfig | ConnectionToolConfigWritable | TaskToolConfig> | null;
    /**
     * Update Available
     */
    update_available?: boolean;
    /**
     * Bundle
     *
     * Name of the bundle install that manages the agent; such an agent is changed in the bundle and redeployed.
     */
    bundle?: string | null;
};
/**
 * AgentUpdate
 *
 * Patch payload for an agent. All fields optional — unset = unchanged.
 */
export type AgentUpdateWritable = {
    /**
     * A2Ui Enabled
     */
    a2ui_enabled?: boolean | null;
    /**
     * Agent Type
     */
    agent_type?: 'stateless' | 'stateful';
    answer_check?: AnswerCheckPolicy | null;
    /**
     * Capabilities
     */
    capabilities?: Array<string> | null;
    /**
     * Client Id
     *
     * A Codex or Claude Code client of this workspace whose runner runs the agent's tasks on the CLI's subscription; null runs them on the platform's own loop and model.
     */
    client_id?: string | null;
    /**
     * Description
     */
    description?: string | null;
    /**
     * Instruction
     */
    instruction?: string | null;
    /**
     * Model Id
     */
    model_id?: string | null;
    /**
     * Name
     */
    name?: string;
    /**
     * Planning
     */
    planning?: boolean | null;
    /**
     * Reasoning Effort
     *
     * A reasoning level the model takes, e.g. low or high; the catalog lists each model's levels. Unset keeps the model's default. Not together with reasoning_max_tokens.
     */
    reasoning_effort?: string | null;
    /**
     * Reasoning Max Tokens
     *
     * A token budget for the model's reasoning, a positive integer. Unset keeps the model's default. Not together with reasoning_effort.
     */
    reasoning_max_tokens?: number | null;
    /**
     * Skill Ids
     */
    skill_ids?: Array<string> | null;
    /**
     * Tools
     */
    tools?: Array<CodeToolConfig | AgentToolConfig | ConnectionToolConfigWritable | TaskToolConfig> | null;
};
/**
 * AgentVersionDetail
 *
 * A version with everything a run on it acted on.
 */
export type AgentVersionDetailWritable = {
    /**
     * Number
     */
    number: number;
    /**
     * Current
     */
    current: boolean;
    /**
     * Origin
     *
     * What made the version: a save, a new version of an attached skill, a restore, or the start of version history (migration).
     */
    origin: 'create' | 'edit' | 'skill' | 'restore' | 'migration';
    /**
     * Changes
     *
     * What differs from the version before.
     */
    changes: Array<'instruction' | 'model' | 'reasoning' | 'tools' | 'approvals' | 'skills' | 'behaviour'>;
    /**
     * Restored From
     */
    restored_from?: number | null;
    /**
     * Created By
     */
    created_by: string;
    /**
     * Acting Agent Id
     *
     * The agent that made the change on the user's behalf.
     */
    acting_agent_id?: string | null;
    /**
     * Created At
     */
    created_at: string;
    /**
     * Instruction
     */
    instruction?: string | null;
    /**
     * Model Id
     */
    model_id?: string | null;
    /**
     * Client Id
     */
    client_id?: string | null;
    /**
     * Agent Type
     */
    agent_type: string;
    /**
     * Planning
     */
    planning: boolean;
    /**
     * A2Ui Enabled
     */
    a2ui_enabled: boolean;
    /**
     * Reasoning Effort
     */
    reasoning_effort?: string | null;
    /**
     * Reasoning Max Tokens
     */
    reasoning_max_tokens?: number | null;
    answer_check?: AnswerCheckPolicy | null;
    /**
     * Tools
     */
    tools: Array<CodeToolConfig | AgentToolConfig | ConnectionToolConfigWritable | TaskToolConfig>;
    /**
     * Skills
     */
    skills: Array<AgentVersionSkill>;
    /**
     * Missing
     */
    missing: Array<AgentVersionMissing>;
};
/**
 * ConnectionToolConfig
 *
 * A connection entry: an MCP server or an API connection, named by the connection's id. An agent's response gives the connection's kind, or missing when the workspace does not see it: the run skips that entry. A preset names connections as its spec does. A request may send an entry back as it came.
 */
export type ConnectionToolConfigWritable = {
    /**
     * Name
     */
    name: string;
    settings?: ConnectionToolSettings | null;
    /**
     * Type
     */
    type?: 'connection';
};
export type HydraJwksProxyWellKnownJwksJsonGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/.well-known/jwks.json';
};
export type HydraJwksProxyWellKnownJwksJsonGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type OauthAuthorizationServerMetadataWellKnownOauthAuthorizationServerGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/.well-known/oauth-authorization-server';
};
export type OauthAuthorizationServerMetadataWellKnownOauthAuthorizationServerGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type OauthProtectedResourceMetadataWellKnownOauthProtectedResourceGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/.well-known/oauth-protected-resource';
};
export type OauthProtectedResourceMetadataWellKnownOauthProtectedResourceGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type OauthProtectedResourceMetadataByPathWellKnownOauthProtectedResourceResourcePathGetData = {
    body?: never;
    path: {
        /**
         * Resource Path
         */
        resource_path: string;
    };
    query?: never;
    url: '/.well-known/oauth-protected-resource/{resource_path}';
};
export type OauthProtectedResourceMetadataByPathWellKnownOauthProtectedResourceResourcePathGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type OauthProtectedResourceMetadataByPathWellKnownOauthProtectedResourceResourcePathGetError = OauthProtectedResourceMetadataByPathWellKnownOauthProtectedResourceResourcePathGetErrors[keyof OauthProtectedResourceMetadataByPathWellKnownOauthProtectedResourceResourcePathGetErrors];
export type OauthProtectedResourceMetadataByPathWellKnownOauthProtectedResourceResourcePathGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type HealthHealthGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/health';
};
export type HealthHealthGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type HydraAuthRedirectOauth2AuthGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/oauth2/auth';
};
export type HydraAuthRedirectOauth2AuthGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type HydraDcrProxyOauth2RegisterPostData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/oauth2/register';
};
export type HydraDcrProxyOauth2RegisterPostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type HydraOauth2ProxyOauth2PathDeleteData = {
    body?: never;
    path: {
        /**
         * Path
         */
        path: string;
    };
    query?: never;
    url: '/oauth2/{path}';
};
export type HydraOauth2ProxyOauth2PathDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type HydraOauth2ProxyOauth2PathDeleteError = HydraOauth2ProxyOauth2PathDeleteErrors[keyof HydraOauth2ProxyOauth2PathDeleteErrors];
export type HydraOauth2ProxyOauth2PathDeleteResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type HydraOauth2ProxyOauth2PathGetData = {
    body?: never;
    path: {
        /**
         * Path
         */
        path: string;
    };
    query?: never;
    url: '/oauth2/{path}';
};
export type HydraOauth2ProxyOauth2PathGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type HydraOauth2ProxyOauth2PathGetError = HydraOauth2ProxyOauth2PathGetErrors[keyof HydraOauth2ProxyOauth2PathGetErrors];
export type HydraOauth2ProxyOauth2PathGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type HydraOauth2ProxyOauth2PathPatchData = {
    body?: never;
    path: {
        /**
         * Path
         */
        path: string;
    };
    query?: never;
    url: '/oauth2/{path}';
};
export type HydraOauth2ProxyOauth2PathPatchErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type HydraOauth2ProxyOauth2PathPatchError = HydraOauth2ProxyOauth2PathPatchErrors[keyof HydraOauth2ProxyOauth2PathPatchErrors];
export type HydraOauth2ProxyOauth2PathPatchResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type HydraOauth2ProxyOauth2PathPostData = {
    body?: never;
    path: {
        /**
         * Path
         */
        path: string;
    };
    query?: never;
    url: '/oauth2/{path}';
};
export type HydraOauth2ProxyOauth2PathPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type HydraOauth2ProxyOauth2PathPostError = HydraOauth2ProxyOauth2PathPostErrors[keyof HydraOauth2ProxyOauth2PathPostErrors];
export type HydraOauth2ProxyOauth2PathPostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type HydraOauth2ProxyOauth2PathPutData = {
    body?: never;
    path: {
        /**
         * Path
         */
        path: string;
    };
    query?: never;
    url: '/oauth2/{path}';
};
export type HydraOauth2ProxyOauth2PathPutErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type HydraOauth2ProxyOauth2PathPutError = HydraOauth2ProxyOauth2PathPutErrors[keyof HydraOauth2ProxyOauth2PathPutErrors];
export type HydraOauth2ProxyOauth2PathPutResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type GetAgentWellKnownIndexV1AgentsAgentIdWellKnownGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/agents/{agent_id}/.well-known/';
};
export type GetAgentWellKnownIndexV1AgentsAgentIdWellKnownGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetAgentWellKnownIndexV1AgentsAgentIdWellKnownGetError = GetAgentWellKnownIndexV1AgentsAgentIdWellKnownGetErrors[keyof GetAgentWellKnownIndexV1AgentsAgentIdWellKnownGetErrors];
export type GetAgentWellKnownIndexV1AgentsAgentIdWellKnownGetResponses = {
    /**
     * Response Get Agent Well Known Index V1 Agents  Agent Id   Well Known  Get
     *
     * Successful Response
     */
    200: {
        [key: string]: unknown;
    };
};
export type GetAgentWellKnownIndexV1AgentsAgentIdWellKnownGetResponse = GetAgentWellKnownIndexV1AgentsAgentIdWellKnownGetResponses[keyof GetAgentWellKnownIndexV1AgentsAgentIdWellKnownGetResponses];
export type GetAgentA2aInfoV1AgentsAgentIdWellKnownA2aInfoJsonGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/agents/{agent_id}/.well-known/a2a-info.json';
};
export type GetAgentA2aInfoV1AgentsAgentIdWellKnownA2aInfoJsonGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetAgentA2aInfoV1AgentsAgentIdWellKnownA2aInfoJsonGetError = GetAgentA2aInfoV1AgentsAgentIdWellKnownA2aInfoJsonGetErrors[keyof GetAgentA2aInfoV1AgentsAgentIdWellKnownA2aInfoJsonGetErrors];
export type GetAgentA2aInfoV1AgentsAgentIdWellKnownA2aInfoJsonGetResponses = {
    /**
     * Response Get Agent A2A Info V1 Agents  Agent Id   Well Known A2A Info Json Get
     *
     * Successful Response
     */
    200: {
        [key: string]: unknown;
    };
};
export type GetAgentA2aInfoV1AgentsAgentIdWellKnownA2aInfoJsonGetResponse = GetAgentA2aInfoV1AgentsAgentIdWellKnownA2aInfoJsonGetResponses[keyof GetAgentA2aInfoV1AgentsAgentIdWellKnownA2aInfoJsonGetResponses];
export type GetAgentWellKnownCardV1AgentsAgentIdWellKnownAgentCardJsonGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/agents/{agent_id}/.well-known/agent-card.json';
};
export type GetAgentWellKnownCardV1AgentsAgentIdWellKnownAgentCardJsonGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetAgentWellKnownCardV1AgentsAgentIdWellKnownAgentCardJsonGetError = GetAgentWellKnownCardV1AgentsAgentIdWellKnownAgentCardJsonGetErrors[keyof GetAgentWellKnownCardV1AgentsAgentIdWellKnownAgentCardJsonGetErrors];
export type GetAgentWellKnownCardV1AgentsAgentIdWellKnownAgentCardJsonGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type HandleAgentJsonrpcV1AgentsAgentIdA2aRpcPostData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/agents/{agent_id}/a2a/rpc';
};
export type HandleAgentJsonrpcV1AgentsAgentIdA2aRpcPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type HandleAgentJsonrpcV1AgentsAgentIdA2aRpcPostError = HandleAgentJsonrpcV1AgentsAgentIdA2aRpcPostErrors[keyof HandleAgentJsonrpcV1AgentsAgentIdA2aRpcPostErrors];
export type HandleAgentJsonrpcV1AgentsAgentIdA2aRpcPostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type GetAgentWellKnownV1AgentsAgentIdA2aWellKnownGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/agents/{agent_id}/a2a/well-known';
};
export type GetAgentWellKnownV1AgentsAgentIdA2aWellKnownGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetAgentWellKnownV1AgentsAgentIdA2aWellKnownGetError = GetAgentWellKnownV1AgentsAgentIdA2aWellKnownGetErrors[keyof GetAgentWellKnownV1AgentsAgentIdA2aWellKnownGetErrors];
export type GetAgentWellKnownV1AgentsAgentIdA2aWellKnownGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type GetAnalyticsV1AnalyticsGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/analytics';
};
export type GetAnalyticsV1AnalyticsGetResponses = {
    /**
     * Successful Response
     */
    200: AnalyticsResponse;
};
export type GetAnalyticsV1AnalyticsGetResponse = GetAnalyticsV1AnalyticsGetResponses[keyof GetAnalyticsV1AnalyticsGetResponses];
export type AcceptInvitationV1InvitationsAcceptPostData = {
    body: AcceptInvitationBody;
    path?: never;
    query?: never;
    url: '/v1/invitations/accept';
};
export type AcceptInvitationV1InvitationsAcceptPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type AcceptInvitationV1InvitationsAcceptPostError = AcceptInvitationV1InvitationsAcceptPostErrors[keyof AcceptInvitationV1InvitationsAcceptPostErrors];
export type AcceptInvitationV1InvitationsAcceptPostResponses = {
    /**
     * Successful Response
     */
    200: AcceptInvitationResponse;
};
export type AcceptInvitationV1InvitationsAcceptPostResponse = AcceptInvitationV1InvitationsAcceptPostResponses[keyof AcceptInvitationV1InvitationsAcceptPostResponses];
export type PreviewInvitationV1InvitationsPreviewPostData = {
    body: InvitationPreviewBody;
    path?: never;
    query?: never;
    url: '/v1/invitations/preview';
};
export type PreviewInvitationV1InvitationsPreviewPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type PreviewInvitationV1InvitationsPreviewPostError = PreviewInvitationV1InvitationsPreviewPostErrors[keyof PreviewInvitationV1InvitationsPreviewPostErrors];
export type PreviewInvitationV1InvitationsPreviewPostResponses = {
    /**
     * Successful Response
     */
    200: InvitationPreviewResponse;
};
export type PreviewInvitationV1InvitationsPreviewPostResponse = PreviewInvitationV1InvitationsPreviewPostResponses[keyof PreviewInvitationV1InvitationsPreviewPostResponses];
export type ProxyInstanceV1McpInstanceIdMcpDeleteData = {
    body?: never;
    path: {
        /**
         * Instance Id
         */
        instance_id: string;
    };
    query?: never;
    url: '/v1/mcp/{instance_id}/mcp';
};
export type ProxyInstanceV1McpInstanceIdMcpDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ProxyInstanceV1McpInstanceIdMcpDeleteError = ProxyInstanceV1McpInstanceIdMcpDeleteErrors[keyof ProxyInstanceV1McpInstanceIdMcpDeleteErrors];
export type ProxyInstanceV1McpInstanceIdMcpDeleteResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type ProxyInstanceV1McpInstanceIdMcpGetData = {
    body?: never;
    path: {
        /**
         * Instance Id
         */
        instance_id: string;
    };
    query?: never;
    url: '/v1/mcp/{instance_id}/mcp';
};
export type ProxyInstanceV1McpInstanceIdMcpGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ProxyInstanceV1McpInstanceIdMcpGetError = ProxyInstanceV1McpInstanceIdMcpGetErrors[keyof ProxyInstanceV1McpInstanceIdMcpGetErrors];
export type ProxyInstanceV1McpInstanceIdMcpGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type ProxyInstanceV1McpInstanceIdMcpPostData = {
    body?: never;
    path: {
        /**
         * Instance Id
         */
        instance_id: string;
    };
    query?: never;
    url: '/v1/mcp/{instance_id}/mcp';
};
export type ProxyInstanceV1McpInstanceIdMcpPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ProxyInstanceV1McpInstanceIdMcpPostError = ProxyInstanceV1McpInstanceIdMcpPostErrors[keyof ProxyInstanceV1McpInstanceIdMcpPostErrors];
export type ProxyInstanceV1McpInstanceIdMcpPostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type ListExternalIdentitiesV1MeExternalIdentitiesGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/me/external-identities';
};
export type ListExternalIdentitiesV1MeExternalIdentitiesGetResponses = {
    /**
     * Response List External Identities V1 Me External Identities Get
     *
     * Successful Response
     */
    200: Array<ExternalIdentityResponse>;
};
export type ListExternalIdentitiesV1MeExternalIdentitiesGetResponse = ListExternalIdentitiesV1MeExternalIdentitiesGetResponses[keyof ListExternalIdentitiesV1MeExternalIdentitiesGetResponses];
export type StartTelegramLinkV1MeExternalIdentitiesTelegramLinkPostData = {
    body: TelegramLinkRequest;
    path?: never;
    query?: never;
    url: '/v1/me/external-identities/telegram/link';
};
export type StartTelegramLinkV1MeExternalIdentitiesTelegramLinkPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type StartTelegramLinkV1MeExternalIdentitiesTelegramLinkPostError = StartTelegramLinkV1MeExternalIdentitiesTelegramLinkPostErrors[keyof StartTelegramLinkV1MeExternalIdentitiesTelegramLinkPostErrors];
export type StartTelegramLinkV1MeExternalIdentitiesTelegramLinkPostResponses = {
    /**
     * Successful Response
     */
    200: TelegramLinkResponse;
};
export type StartTelegramLinkV1MeExternalIdentitiesTelegramLinkPostResponse = StartTelegramLinkV1MeExternalIdentitiesTelegramLinkPostResponses[keyof StartTelegramLinkV1MeExternalIdentitiesTelegramLinkPostResponses];
export type AcceptLinkOfferV1MeExternalIdentitiesProviderOfferAcceptPostData = {
    body: LinkOfferRequest;
    path: {
        /**
         * Provider
         *
         * The messenger the account is at (telegram, slack)
         */
        provider: string;
    };
    query?: never;
    url: '/v1/me/external-identities/{provider}/offer/accept';
};
export type AcceptLinkOfferV1MeExternalIdentitiesProviderOfferAcceptPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type AcceptLinkOfferV1MeExternalIdentitiesProviderOfferAcceptPostError = AcceptLinkOfferV1MeExternalIdentitiesProviderOfferAcceptPostErrors[keyof AcceptLinkOfferV1MeExternalIdentitiesProviderOfferAcceptPostErrors];
export type AcceptLinkOfferV1MeExternalIdentitiesProviderOfferAcceptPostResponses = {
    /**
     * Successful Response
     */
    200: ExternalIdentityResponse;
};
export type AcceptLinkOfferV1MeExternalIdentitiesProviderOfferAcceptPostResponse = AcceptLinkOfferV1MeExternalIdentitiesProviderOfferAcceptPostResponses[keyof AcceptLinkOfferV1MeExternalIdentitiesProviderOfferAcceptPostResponses];
export type PreviewLinkOfferV1MeExternalIdentitiesProviderOfferPreviewPostData = {
    body: LinkOfferRequest;
    path: {
        /**
         * Provider
         *
         * The messenger the account is at (telegram, slack)
         */
        provider: string;
    };
    query?: never;
    url: '/v1/me/external-identities/{provider}/offer/preview';
};
export type PreviewLinkOfferV1MeExternalIdentitiesProviderOfferPreviewPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type PreviewLinkOfferV1MeExternalIdentitiesProviderOfferPreviewPostError = PreviewLinkOfferV1MeExternalIdentitiesProviderOfferPreviewPostErrors[keyof PreviewLinkOfferV1MeExternalIdentitiesProviderOfferPreviewPostErrors];
export type PreviewLinkOfferV1MeExternalIdentitiesProviderOfferPreviewPostResponses = {
    /**
     * Successful Response
     */
    200: LinkOfferResponse;
};
export type PreviewLinkOfferV1MeExternalIdentitiesProviderOfferPreviewPostResponse = PreviewLinkOfferV1MeExternalIdentitiesProviderOfferPreviewPostResponses[keyof PreviewLinkOfferV1MeExternalIdentitiesProviderOfferPreviewPostResponses];
export type UnlinkExternalIdentityV1MeExternalIdentitiesIdentityIdDeleteData = {
    body?: never;
    path: {
        /**
         * Identity Id
         */
        identity_id: string;
    };
    query?: never;
    url: '/v1/me/external-identities/{identity_id}';
};
export type UnlinkExternalIdentityV1MeExternalIdentitiesIdentityIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UnlinkExternalIdentityV1MeExternalIdentitiesIdentityIdDeleteError = UnlinkExternalIdentityV1MeExternalIdentitiesIdentityIdDeleteErrors[keyof UnlinkExternalIdentityV1MeExternalIdentitiesIdentityIdDeleteErrors];
export type UnlinkExternalIdentityV1MeExternalIdentitiesIdentityIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type UnlinkExternalIdentityV1MeExternalIdentitiesIdentityIdDeleteResponse = UnlinkExternalIdentityV1MeExternalIdentitiesIdentityIdDeleteResponses[keyof UnlinkExternalIdentityV1MeExternalIdentitiesIdentityIdDeleteResponses];
export type OauthCallbackV1OauthCallbackGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Code
         */
        code?: string | null;
        /**
         * State
         */
        state?: string | null;
        /**
         * Error
         */
        error?: string | null;
        /**
         * Error Description
         */
        error_description?: string | null;
    };
    url: '/v1/oauth/callback';
};
export type OauthCallbackV1OauthCallbackGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type OauthCallbackV1OauthCallbackGetError = OauthCallbackV1OauthCallbackGetErrors[keyof OauthCallbackV1OauthCallbackGetErrors];
export type OauthCallbackV1OauthCallbackGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type OauthFinishV1OauthFinishPostData = {
    body: OAuthFinishRequest;
    path?: never;
    query?: never;
    url: '/v1/oauth/finish';
};
export type OauthFinishV1OauthFinishPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type OauthFinishV1OauthFinishPostError = OauthFinishV1OauthFinishPostErrors[keyof OauthFinishV1OauthFinishPostErrors];
export type OauthFinishV1OauthFinishPostResponses = {
    /**
     * Successful Response
     */
    200: OAuthFinishResponse;
};
export type OauthFinishV1OauthFinishPostResponse = OauthFinishV1OauthFinishPostResponses[keyof OauthFinishV1OauthFinishPostResponses];
export type GetPricingCurrencyV1PricingCurrencyGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/pricing/currency';
};
export type GetPricingCurrencyV1PricingCurrencyGetResponses = {
    /**
     * Successful Response
     */
    200: PricingCurrencyResponse;
};
export type GetPricingCurrencyV1PricingCurrencyGetResponse = GetPricingCurrencyV1PricingCurrencyGetResponses[keyof GetPricingCurrencyV1PricingCurrencyGetResponses];
export type UploadTaskFileV1RunnerTasksTaskIdFilesFilePathPutData = {
    body?: never;
    path: {
        /**
         * Task Id
         */
        task_id: string;
        /**
         * File Path
         */
        file_path: string;
    };
    query?: never;
    url: '/v1/runner/tasks/{task_id}/files/{file_path}';
};
export type UploadTaskFileV1RunnerTasksTaskIdFilesFilePathPutErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UploadTaskFileV1RunnerTasksTaskIdFilesFilePathPutError = UploadTaskFileV1RunnerTasksTaskIdFilesFilePathPutErrors[keyof UploadTaskFileV1RunnerTasksTaskIdFilesFilePathPutErrors];
export type UploadTaskFileV1RunnerTasksTaskIdFilesFilePathPutResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type UploadTaskFileV1RunnerTasksTaskIdFilesFilePathPutResponse = UploadTaskFileV1RunnerTasksTaskIdFilesFilePathPutResponses[keyof UploadTaskFileV1RunnerTasksTaskIdFilesFilePathPutResponses];
export type ListWorkspacesV1WorkspacesGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Archived
         *
         * List the archived workspaces the user may restore instead of those in use.
         */
        archived?: boolean;
    };
    url: '/v1/workspaces';
};
export type ListWorkspacesV1WorkspacesGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListWorkspacesV1WorkspacesGetError = ListWorkspacesV1WorkspacesGetErrors[keyof ListWorkspacesV1WorkspacesGetErrors];
export type ListWorkspacesV1WorkspacesGetResponses = {
    /**
     * Response List Workspaces V1 Workspaces Get
     *
     * Successful Response
     */
    200: Array<WorkspaceResponse>;
};
export type ListWorkspacesV1WorkspacesGetResponse = ListWorkspacesV1WorkspacesGetResponses[keyof ListWorkspacesV1WorkspacesGetResponses];
export type CreateWorkspaceV1WorkspacesPostData = {
    body: CreateWorkspaceBody;
    path?: never;
    query?: never;
    url: '/v1/workspaces';
};
export type CreateWorkspaceV1WorkspacesPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateWorkspaceV1WorkspacesPostError = CreateWorkspaceV1WorkspacesPostErrors[keyof CreateWorkspaceV1WorkspacesPostErrors];
export type CreateWorkspaceV1WorkspacesPostResponses = {
    /**
     * Successful Response
     */
    201: WorkspaceResponse;
};
export type CreateWorkspaceV1WorkspacesPostResponse = CreateWorkspaceV1WorkspacesPostResponses[keyof CreateWorkspaceV1WorkspacesPostResponses];
export type ReadAgentCardV1A2aAgentCardsPostData = {
    body: AgentCardLookup;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/a2a/agent-cards';
};
export type ReadAgentCardV1A2aAgentCardsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ReadAgentCardV1A2aAgentCardsPostError = ReadAgentCardV1A2aAgentCardsPostErrors[keyof ReadAgentCardV1A2aAgentCardsPostErrors];
export type ReadAgentCardV1A2aAgentCardsPostResponses = {
    /**
     * Successful Response
     */
    200: AgentCardSummary;
};
export type ReadAgentCardV1A2aAgentCardsPostResponse = ReadAgentCardV1A2aAgentCardsPostResponses[keyof ReadAgentCardV1A2aAgentCardsPostResponses];
export type CheckPermissionV1AccessControlCheckPostData = {
    body: CheckRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/access-control/check';
};
export type CheckPermissionV1AccessControlCheckPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CheckPermissionV1AccessControlCheckPostError = CheckPermissionV1AccessControlCheckPostErrors[keyof CheckPermissionV1AccessControlCheckPostErrors];
export type CheckPermissionV1AccessControlCheckPostResponses = {
    /**
     * Successful Response
     */
    200: CheckResponse;
};
export type CheckPermissionV1AccessControlCheckPostResponse = CheckPermissionV1AccessControlCheckPostResponses[keyof CheckPermissionV1AccessControlCheckPostResponses];
export type GetGraphV1AccessControlGraphGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/access-control/graph';
};
export type GetGraphV1AccessControlGraphGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetGraphV1AccessControlGraphGetError = GetGraphV1AccessControlGraphGetErrors[keyof GetGraphV1AccessControlGraphGetErrors];
export type GetGraphV1AccessControlGraphGetResponses = {
    /**
     * Successful Response
     */
    200: GraphResponse;
};
export type GetGraphV1AccessControlGraphGetResponse = GetGraphV1AccessControlGraphGetResponses[keyof GetGraphV1AccessControlGraphGetResponses];
export type DeleteRelationshipV1AccessControlRelationshipsDeleteData = {
    body: RelationshipWriteRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/access-control/relationships';
};
export type DeleteRelationshipV1AccessControlRelationshipsDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteRelationshipV1AccessControlRelationshipsDeleteError = DeleteRelationshipV1AccessControlRelationshipsDeleteErrors[keyof DeleteRelationshipV1AccessControlRelationshipsDeleteErrors];
export type DeleteRelationshipV1AccessControlRelationshipsDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeleteRelationshipV1AccessControlRelationshipsDeleteResponse = DeleteRelationshipV1AccessControlRelationshipsDeleteResponses[keyof DeleteRelationshipV1AccessControlRelationshipsDeleteResponses];
export type ListRelationshipsV1AccessControlRelationshipsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Namespace
         */
        namespace?: string | null;
    };
    url: '/v1/workspaces/{workspace}/access-control/relationships';
};
export type ListRelationshipsV1AccessControlRelationshipsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListRelationshipsV1AccessControlRelationshipsGetError = ListRelationshipsV1AccessControlRelationshipsGetErrors[keyof ListRelationshipsV1AccessControlRelationshipsGetErrors];
export type ListRelationshipsV1AccessControlRelationshipsGetResponses = {
    /**
     * Successful Response
     */
    200: RelationshipsResponse;
};
export type ListRelationshipsV1AccessControlRelationshipsGetResponse = ListRelationshipsV1AccessControlRelationshipsGetResponses[keyof ListRelationshipsV1AccessControlRelationshipsGetResponses];
export type CreateRelationshipV1AccessControlRelationshipsPostData = {
    body: RelationshipWriteRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/access-control/relationships';
};
export type CreateRelationshipV1AccessControlRelationshipsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateRelationshipV1AccessControlRelationshipsPostError = CreateRelationshipV1AccessControlRelationshipsPostErrors[keyof CreateRelationshipV1AccessControlRelationshipsPostErrors];
export type CreateRelationshipV1AccessControlRelationshipsPostResponses = {
    /**
     * Response Create Relationship V1 Access Control Relationships Post
     *
     * Successful Response
     */
    201: {
        [key: string]: unknown;
    };
};
export type CreateRelationshipV1AccessControlRelationshipsPostResponse = CreateRelationshipV1AccessControlRelationshipsPostResponses[keyof CreateRelationshipV1AccessControlRelationshipsPostResponses];
export type ResolveAccessV1AccessControlResolvePostData = {
    body: ResolveRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/access-control/resolve';
};
export type ResolveAccessV1AccessControlResolvePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ResolveAccessV1AccessControlResolvePostError = ResolveAccessV1AccessControlResolvePostErrors[keyof ResolveAccessV1AccessControlResolvePostErrors];
export type ResolveAccessV1AccessControlResolvePostResponses = {
    /**
     * Successful Response
     */
    200: ResolveResponse;
};
export type ResolveAccessV1AccessControlResolvePostResponse = ResolveAccessV1AccessControlResolvePostResponses[keyof ResolveAccessV1AccessControlResolvePostResponses];
export type SyncGrantsV1AccessControlSyncPostData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/access-control/sync';
};
export type SyncGrantsV1AccessControlSyncPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type SyncGrantsV1AccessControlSyncPostError = SyncGrantsV1AccessControlSyncPostErrors[keyof SyncGrantsV1AccessControlSyncPostErrors];
export type SyncGrantsV1AccessControlSyncPostResponses = {
    /**
     * Successful Response
     */
    200: AgentareaApiApiV1AccessControlSyncResponse;
};
export type SyncGrantsV1AccessControlSyncPostResponse = SyncGrantsV1AccessControlSyncPostResponses[keyof SyncGrantsV1AccessControlSyncPostResponses];
export type ListAgentsV1AgentsGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/agents';
};
export type ListAgentsV1AgentsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListAgentsV1AgentsGetError = ListAgentsV1AgentsGetErrors[keyof ListAgentsV1AgentsGetErrors];
export type ListAgentsV1AgentsGetResponses = {
    /**
     * Response List Agents V1 Agents Get
     *
     * Successful Response
     */
    200: Array<AgentResponse>;
};
export type ListAgentsV1AgentsGetResponse = ListAgentsV1AgentsGetResponses[keyof ListAgentsV1AgentsGetResponses];
export type ListAgentsV1AgentsGet2Data = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/';
};
export type ListAgentsV1AgentsGet2Errors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListAgentsV1AgentsGet2Error = ListAgentsV1AgentsGet2Errors[keyof ListAgentsV1AgentsGet2Errors];
export type ListAgentsV1AgentsGet2Responses = {
    /**
     * Response List Agents V1 Agents  Get
     *
     * Successful Response
     */
    200: Array<AgentResponse>;
};
export type ListAgentsV1AgentsGet2Response = ListAgentsV1AgentsGet2Responses[keyof ListAgentsV1AgentsGet2Responses];
export type CreateAgentV1AgentsPostData = {
    body: AgentCreateRequestWritable;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/';
};
export type CreateAgentV1AgentsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateAgentV1AgentsPostError = CreateAgentV1AgentsPostErrors[keyof CreateAgentV1AgentsPostErrors];
export type CreateAgentV1AgentsPostResponses = {
    /**
     * Successful Response
     */
    200: AgentResponse;
};
export type CreateAgentV1AgentsPostResponse = CreateAgentV1AgentsPostResponses[keyof CreateAgentV1AgentsPostResponses];
export type ListAgentPresetsV1AgentsPresetsGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/presets';
};
export type ListAgentPresetsV1AgentsPresetsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListAgentPresetsV1AgentsPresetsGetError = ListAgentPresetsV1AgentsPresetsGetErrors[keyof ListAgentPresetsV1AgentsPresetsGetErrors];
export type ListAgentPresetsV1AgentsPresetsGetResponses = {
    /**
     * Response List Agent Presets V1 Agents Presets Get
     *
     * Successful Response
     */
    200: Array<AgentPresetResponse>;
};
export type ListAgentPresetsV1AgentsPresetsGetResponse = ListAgentPresetsV1AgentsPresetsGetResponses[keyof ListAgentPresetsV1AgentsPresetsGetResponses];
export type GetAllToolsV1AgentsToolsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Include
         *
         * Comma-separated list of tool types to include (code, mcp)
         */
        include?: string;
        /**
         * Mcp Instance Id
         *
         * Filter MCP tools by specific instance ID
         */
        mcp_instance_id?: string | null;
    };
    url: '/v1/workspaces/{workspace}/agents/tools';
};
export type GetAllToolsV1AgentsToolsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetAllToolsV1AgentsToolsGetError = GetAllToolsV1AgentsToolsGetErrors[keyof GetAllToolsV1AgentsToolsGetErrors];
export type GetAllToolsV1AgentsToolsGetResponses = {
    /**
     * Response Get All Tools V1 Agents Tools Get
     *
     * Successful Response
     */
    200: Array<ToolResponse>;
};
export type GetAllToolsV1AgentsToolsGetResponse = GetAllToolsV1AgentsToolsGetResponses[keyof GetAllToolsV1AgentsToolsGetResponses];
export type DeleteAgentV1AgentsAgentIdDeleteData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}';
};
export type DeleteAgentV1AgentsAgentIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteAgentV1AgentsAgentIdDeleteError = DeleteAgentV1AgentsAgentIdDeleteErrors[keyof DeleteAgentV1AgentsAgentIdDeleteErrors];
export type DeleteAgentV1AgentsAgentIdDeleteResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type GetAgentV1AgentsAgentIdGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}';
};
export type GetAgentV1AgentsAgentIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetAgentV1AgentsAgentIdGetError = GetAgentV1AgentsAgentIdGetErrors[keyof GetAgentV1AgentsAgentIdGetErrors];
export type GetAgentV1AgentsAgentIdGetResponses = {
    /**
     * Successful Response
     */
    200: AgentResponse;
};
export type GetAgentV1AgentsAgentIdGetResponse = GetAgentV1AgentsAgentIdGetResponses[keyof GetAgentV1AgentsAgentIdGetResponses];
export type UpdateAgentV1AgentsAgentIdPatchData = {
    body: AgentUpdateWritable;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}';
};
export type UpdateAgentV1AgentsAgentIdPatchErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateAgentV1AgentsAgentIdPatchError = UpdateAgentV1AgentsAgentIdPatchErrors[keyof UpdateAgentV1AgentsAgentIdPatchErrors];
export type UpdateAgentV1AgentsAgentIdPatchResponses = {
    /**
     * Successful Response
     */
    200: AgentResponse;
};
export type UpdateAgentV1AgentsAgentIdPatchResponse = UpdateAgentV1AgentsAgentIdPatchResponses[keyof UpdateAgentV1AgentsAgentIdPatchResponses];
export type InstallAgentV1AgentsAgentIdInstallPostData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/install';
};
export type InstallAgentV1AgentsAgentIdInstallPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type InstallAgentV1AgentsAgentIdInstallPostError = InstallAgentV1AgentsAgentIdInstallPostErrors[keyof InstallAgentV1AgentsAgentIdInstallPostErrors];
export type InstallAgentV1AgentsAgentIdInstallPostResponses = {
    /**
     * Successful Response
     */
    200: AgentResponse;
};
export type InstallAgentV1AgentsAgentIdInstallPostResponse = InstallAgentV1AgentsAgentIdInstallPostResponses[keyof InstallAgentV1AgentsAgentIdInstallPostResponses];
export type GetAgentOverviewV1AgentsAgentIdOverviewGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/overview';
};
export type GetAgentOverviewV1AgentsAgentIdOverviewGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetAgentOverviewV1AgentsAgentIdOverviewGetError = GetAgentOverviewV1AgentsAgentIdOverviewGetErrors[keyof GetAgentOverviewV1AgentsAgentIdOverviewGetErrors];
export type GetAgentOverviewV1AgentsAgentIdOverviewGetResponses = {
    /**
     * Successful Response
     */
    200: AgentOverviewResponse;
};
export type GetAgentOverviewV1AgentsAgentIdOverviewGetResponse = GetAgentOverviewV1AgentsAgentIdOverviewGetResponses[keyof GetAgentOverviewV1AgentsAgentIdOverviewGetResponses];
export type RestoreAgentV1AgentsAgentIdRestorePostData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/restore';
};
export type RestoreAgentV1AgentsAgentIdRestorePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RestoreAgentV1AgentsAgentIdRestorePostError = RestoreAgentV1AgentsAgentIdRestorePostErrors[keyof RestoreAgentV1AgentsAgentIdRestorePostErrors];
export type RestoreAgentV1AgentsAgentIdRestorePostResponses = {
    /**
     * Successful Response
     */
    200: AgentResponse;
};
export type RestoreAgentV1AgentsAgentIdRestorePostResponse = RestoreAgentV1AgentsAgentIdRestorePostResponses[keyof RestoreAgentV1AgentsAgentIdRestorePostResponses];
export type ListAgentVersionsV1AgentsAgentIdVersionsGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/versions';
};
export type ListAgentVersionsV1AgentsAgentIdVersionsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListAgentVersionsV1AgentsAgentIdVersionsGetError = ListAgentVersionsV1AgentsAgentIdVersionsGetErrors[keyof ListAgentVersionsV1AgentsAgentIdVersionsGetErrors];
export type ListAgentVersionsV1AgentsAgentIdVersionsGetResponses = {
    /**
     * Response List Agent Versions V1 Agents  Agent Id  Versions Get
     *
     * Successful Response
     */
    200: Array<AgentVersionSummary>;
};
export type ListAgentVersionsV1AgentsAgentIdVersionsGetResponse = ListAgentVersionsV1AgentsAgentIdVersionsGetResponses[keyof ListAgentVersionsV1AgentsAgentIdVersionsGetResponses];
export type GetAgentVersionV1AgentsAgentIdVersionsNumberGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Number
         */
        number: number;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/versions/{number}';
};
export type GetAgentVersionV1AgentsAgentIdVersionsNumberGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetAgentVersionV1AgentsAgentIdVersionsNumberGetError = GetAgentVersionV1AgentsAgentIdVersionsNumberGetErrors[keyof GetAgentVersionV1AgentsAgentIdVersionsNumberGetErrors];
export type GetAgentVersionV1AgentsAgentIdVersionsNumberGetResponses = {
    /**
     * Successful Response
     */
    200: AgentVersionDetail;
};
export type GetAgentVersionV1AgentsAgentIdVersionsNumberGetResponse = GetAgentVersionV1AgentsAgentIdVersionsNumberGetResponses[keyof GetAgentVersionV1AgentsAgentIdVersionsNumberGetResponses];
export type RestoreAgentVersionV1AgentsAgentIdVersionsNumberRestorePostData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Number
         */
        number: number;
    };
    query?: {
        /**
         * Skip Missing
         */
        skip_missing?: boolean;
    };
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/versions/{number}/restore';
};
export type RestoreAgentVersionV1AgentsAgentIdVersionsNumberRestorePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RestoreAgentVersionV1AgentsAgentIdVersionsNumberRestorePostError = RestoreAgentVersionV1AgentsAgentIdVersionsNumberRestorePostErrors[keyof RestoreAgentVersionV1AgentsAgentIdVersionsNumberRestorePostErrors];
export type RestoreAgentVersionV1AgentsAgentIdVersionsNumberRestorePostResponses = {
    /**
     * Successful Response
     */
    200: AgentResponse;
};
export type RestoreAgentVersionV1AgentsAgentIdVersionsNumberRestorePostResponse = RestoreAgentVersionV1AgentsAgentIdVersionsNumberRestorePostResponses[keyof RestoreAgentVersionV1AgentsAgentIdVersionsNumberRestorePostResponses];
export type ListAgentTasksV1AgentsAgentIdTasksGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: {
        /**
         * Status
         *
         * Filter by task status
         */
        status?: string | null;
        /**
         * Limit
         *
         * Maximum number of tasks to return
         */
        limit?: number;
        /**
         * Offset
         *
         * Number of tasks to skip
         */
        offset?: number;
    };
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/';
};
export type ListAgentTasksV1AgentsAgentIdTasksGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListAgentTasksV1AgentsAgentIdTasksGetError = ListAgentTasksV1AgentsAgentIdTasksGetErrors[keyof ListAgentTasksV1AgentsAgentIdTasksGetErrors];
export type ListAgentTasksV1AgentsAgentIdTasksGetResponses = {
    /**
     * Response List Agent Tasks V1 Agents  Agent Id  Tasks  Get
     *
     * Successful Response
     */
    200: Array<TaskResponse>;
};
export type ListAgentTasksV1AgentsAgentIdTasksGetResponse = ListAgentTasksV1AgentsAgentIdTasksGetResponses[keyof ListAgentTasksV1AgentsAgentIdTasksGetResponses];
export type CreateTaskForAgentWithStreamV1AgentsAgentIdTasksPostData = {
    body: TaskCreate;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: {
        /**
         * Follow
         *
         * Keep the stream open through the follow-up window (up to 30 minutes) and relay follow-up turns. By default the stream ends at the turn's terminal event (task.completed, task.failed, task.cancelled); read follow-ups from GET .../tasks/{task_id}/events/stream.
         */
        follow?: boolean;
    };
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/';
};
export type CreateTaskForAgentWithStreamV1AgentsAgentIdTasksPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateTaskForAgentWithStreamV1AgentsAgentIdTasksPostError = CreateTaskForAgentWithStreamV1AgentsAgentIdTasksPostErrors[keyof CreateTaskForAgentWithStreamV1AgentsAgentIdTasksPostErrors];
export type CreateTaskForAgentWithStreamV1AgentsAgentIdTasksPostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type ScheduleTaskForAgentV1AgentsAgentIdTasksSchedulePostData = {
    body: ScheduleTaskCreate;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/schedule';
};
export type ScheduleTaskForAgentV1AgentsAgentIdTasksSchedulePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ScheduleTaskForAgentV1AgentsAgentIdTasksSchedulePostError = ScheduleTaskForAgentV1AgentsAgentIdTasksSchedulePostErrors[keyof ScheduleTaskForAgentV1AgentsAgentIdTasksSchedulePostErrors];
export type ScheduleTaskForAgentV1AgentsAgentIdTasksSchedulePostResponses = {
    /**
     * Successful Response
     */
    201: TaskResponse;
};
export type ScheduleTaskForAgentV1AgentsAgentIdTasksSchedulePostResponse = ScheduleTaskForAgentV1AgentsAgentIdTasksSchedulePostResponses[keyof ScheduleTaskForAgentV1AgentsAgentIdTasksSchedulePostResponses];
export type CreateTaskForAgentSyncV1AgentsAgentIdTasksSyncPostData = {
    body: TaskCreate;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/sync';
};
export type CreateTaskForAgentSyncV1AgentsAgentIdTasksSyncPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateTaskForAgentSyncV1AgentsAgentIdTasksSyncPostError = CreateTaskForAgentSyncV1AgentsAgentIdTasksSyncPostErrors[keyof CreateTaskForAgentSyncV1AgentsAgentIdTasksSyncPostErrors];
export type CreateTaskForAgentSyncV1AgentsAgentIdTasksSyncPostResponses = {
    /**
     * Successful Response
     */
    200: TaskResponse;
};
export type CreateTaskForAgentSyncV1AgentsAgentIdTasksSyncPostResponse = CreateTaskForAgentSyncV1AgentsAgentIdTasksSyncPostResponses[keyof CreateTaskForAgentSyncV1AgentsAgentIdTasksSyncPostResponses];
export type CancelAgentTaskV1AgentsAgentIdTasksTaskIdDeleteData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}';
};
export type CancelAgentTaskV1AgentsAgentIdTasksTaskIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CancelAgentTaskV1AgentsAgentIdTasksTaskIdDeleteError = CancelAgentTaskV1AgentsAgentIdTasksTaskIdDeleteErrors[keyof CancelAgentTaskV1AgentsAgentIdTasksTaskIdDeleteErrors];
export type CancelAgentTaskV1AgentsAgentIdTasksTaskIdDeleteResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type GetAgentTaskV1AgentsAgentIdTasksTaskIdGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}';
};
export type GetAgentTaskV1AgentsAgentIdTasksTaskIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetAgentTaskV1AgentsAgentIdTasksTaskIdGetError = GetAgentTaskV1AgentsAgentIdTasksTaskIdGetErrors[keyof GetAgentTaskV1AgentsAgentIdTasksTaskIdGetErrors];
export type GetAgentTaskV1AgentsAgentIdTasksTaskIdGetResponses = {
    /**
     * Successful Response
     */
    200: TaskResponse;
};
export type GetAgentTaskV1AgentsAgentIdTasksTaskIdGetResponse = GetAgentTaskV1AgentsAgentIdTasksTaskIdGetResponses[keyof GetAgentTaskV1AgentsAgentIdTasksTaskIdGetResponses];
export type SendA2UiActionV1AgentsAgentIdTasksTaskIdA2UiActionPostData = {
    body: A2UiActionPayload;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/a2ui/action';
};
export type SendA2UiActionV1AgentsAgentIdTasksTaskIdA2UiActionPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type SendA2UiActionV1AgentsAgentIdTasksTaskIdA2UiActionPostError = SendA2UiActionV1AgentsAgentIdTasksTaskIdA2UiActionPostErrors[keyof SendA2UiActionV1AgentsAgentIdTasksTaskIdA2UiActionPostErrors];
export type SendA2UiActionV1AgentsAgentIdTasksTaskIdA2UiActionPostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type ListTaskArtifactsV1AgentsAgentIdTasksTaskIdArtifactsGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: {
        /**
         * Expires In
         */
        expires_in?: number;
    };
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/artifacts';
};
export type ListTaskArtifactsV1AgentsAgentIdTasksTaskIdArtifactsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListTaskArtifactsV1AgentsAgentIdTasksTaskIdArtifactsGetError = ListTaskArtifactsV1AgentsAgentIdTasksTaskIdArtifactsGetErrors[keyof ListTaskArtifactsV1AgentsAgentIdTasksTaskIdArtifactsGetErrors];
export type ListTaskArtifactsV1AgentsAgentIdTasksTaskIdArtifactsGetResponses = {
    /**
     * Response List Task Artifacts V1 Agents  Agent Id  Tasks  Task Id  Artifacts Get
     *
     * Successful Response
     */
    200: Array<TaskArtifactItem>;
};
export type ListTaskArtifactsV1AgentsAgentIdTasksTaskIdArtifactsGetResponse = ListTaskArtifactsV1AgentsAgentIdTasksTaskIdArtifactsGetResponses[keyof ListTaskArtifactsV1AgentsAgentIdTasksTaskIdArtifactsGetResponses];
export type DownloadTaskArtifactV1AgentsAgentIdTasksTaskIdArtifactsFilesArtifactPathGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
        /**
         * Artifact Path
         */
        artifact_path: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/artifacts/files/{artifact_path}';
};
export type DownloadTaskArtifactV1AgentsAgentIdTasksTaskIdArtifactsFilesArtifactPathGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DownloadTaskArtifactV1AgentsAgentIdTasksTaskIdArtifactsFilesArtifactPathGetError = DownloadTaskArtifactV1AgentsAgentIdTasksTaskIdArtifactsFilesArtifactPathGetErrors[keyof DownloadTaskArtifactV1AgentsAgentIdTasksTaskIdArtifactsFilesArtifactPathGetErrors];
export type DownloadTaskArtifactV1AgentsAgentIdTasksTaskIdArtifactsFilesArtifactPathGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type SendTaskCommandV1AgentsAgentIdTasksTaskIdCommandPostData = {
    body: TaskCommandPayload;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/command';
};
export type SendTaskCommandV1AgentsAgentIdTasksTaskIdCommandPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type SendTaskCommandV1AgentsAgentIdTasksTaskIdCommandPostError = SendTaskCommandV1AgentsAgentIdTasksTaskIdCommandPostErrors[keyof SendTaskCommandV1AgentsAgentIdTasksTaskIdCommandPostErrors];
export type SendTaskCommandV1AgentsAgentIdTasksTaskIdCommandPostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type ListPendingEscalationsV1AgentsAgentIdTasksTaskIdEscalationsGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/escalations';
};
export type ListPendingEscalationsV1AgentsAgentIdTasksTaskIdEscalationsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListPendingEscalationsV1AgentsAgentIdTasksTaskIdEscalationsGetError = ListPendingEscalationsV1AgentsAgentIdTasksTaskIdEscalationsGetErrors[keyof ListPendingEscalationsV1AgentsAgentIdTasksTaskIdEscalationsGetErrors];
export type ListPendingEscalationsV1AgentsAgentIdTasksTaskIdEscalationsGetResponses = {
    /**
     * Response List Pending Escalations V1 Agents  Agent Id  Tasks  Task Id  Escalations Get
     *
     * Successful Response
     */
    200: Array<PendingEscalationResponse>;
};
export type ListPendingEscalationsV1AgentsAgentIdTasksTaskIdEscalationsGetResponse = ListPendingEscalationsV1AgentsAgentIdTasksTaskIdEscalationsGetResponses[keyof ListPendingEscalationsV1AgentsAgentIdTasksTaskIdEscalationsGetResponses];
export type GetTaskEventsV1AgentsAgentIdTasksTaskIdEventsGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: {
        /**
         * Page
         *
         * Page number
         */
        page?: number;
        /**
         * Page Size
         *
         * Number of events per page
         */
        page_size?: number;
        /**
         * Event Type
         *
         * Filter by event type
         */
        event_type?: string | null;
    };
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/events';
};
export type GetTaskEventsV1AgentsAgentIdTasksTaskIdEventsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetTaskEventsV1AgentsAgentIdTasksTaskIdEventsGetError = GetTaskEventsV1AgentsAgentIdTasksTaskIdEventsGetErrors[keyof GetTaskEventsV1AgentsAgentIdTasksTaskIdEventsGetErrors];
export type GetTaskEventsV1AgentsAgentIdTasksTaskIdEventsGetResponses = {
    /**
     * Successful Response
     */
    200: TaskEventResponse;
};
export type GetTaskEventsV1AgentsAgentIdTasksTaskIdEventsGetResponse = GetTaskEventsV1AgentsAgentIdTasksTaskIdEventsGetResponses[keyof GetTaskEventsV1AgentsAgentIdTasksTaskIdEventsGetResponses];
export type StreamTaskEventsV1AgentsAgentIdTasksTaskIdEventsStreamGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: {
        /**
         * Include Chunks
         *
         * Include incremental llm.call.chunk token events in the stream
         */
        include_chunks?: boolean;
    };
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/events/stream';
};
export type StreamTaskEventsV1AgentsAgentIdTasksTaskIdEventsStreamGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type StreamTaskEventsV1AgentsAgentIdTasksTaskIdEventsStreamGetError = StreamTaskEventsV1AgentsAgentIdTasksTaskIdEventsStreamGetErrors[keyof StreamTaskEventsV1AgentsAgentIdTasksTaskIdEventsStreamGetErrors];
export type StreamTaskEventsV1AgentsAgentIdTasksTaskIdEventsStreamGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type SubmitTaskInputV1AgentsAgentIdTasksTaskIdInputPostData = {
    body: TaskInputSubmission;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/input';
};
export type SubmitTaskInputV1AgentsAgentIdTasksTaskIdInputPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type SubmitTaskInputV1AgentsAgentIdTasksTaskIdInputPostError = SubmitTaskInputV1AgentsAgentIdTasksTaskIdInputPostErrors[keyof SubmitTaskInputV1AgentsAgentIdTasksTaskIdInputPostErrors];
export type SubmitTaskInputV1AgentsAgentIdTasksTaskIdInputPostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type DismissAgentTaskV1AgentsAgentIdTasksTaskIdDismissPostData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/dismiss';
};
export type DismissAgentTaskV1AgentsAgentIdTasksTaskIdDismissPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DismissAgentTaskV1AgentsAgentIdTasksTaskIdDismissPostError = DismissAgentTaskV1AgentsAgentIdTasksTaskIdDismissPostErrors[keyof DismissAgentTaskV1AgentsAgentIdTasksTaskIdDismissPostErrors];
export type DismissAgentTaskV1AgentsAgentIdTasksTaskIdDismissPostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type PauseAgentTaskV1AgentsAgentIdTasksTaskIdPausePostData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/pause';
};
export type PauseAgentTaskV1AgentsAgentIdTasksTaskIdPausePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type PauseAgentTaskV1AgentsAgentIdTasksTaskIdPausePostError = PauseAgentTaskV1AgentsAgentIdTasksTaskIdPausePostErrors[keyof PauseAgentTaskV1AgentsAgentIdTasksTaskIdPausePostErrors];
export type PauseAgentTaskV1AgentsAgentIdTasksTaskIdPausePostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type ResolveTaskEscalationV1AgentsAgentIdTasksTaskIdResolveEscalationPostData = {
    body: EscalationResolution;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/resolve-escalation';
};
export type ResolveTaskEscalationV1AgentsAgentIdTasksTaskIdResolveEscalationPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ResolveTaskEscalationV1AgentsAgentIdTasksTaskIdResolveEscalationPostError = ResolveTaskEscalationV1AgentsAgentIdTasksTaskIdResolveEscalationPostErrors[keyof ResolveTaskEscalationV1AgentsAgentIdTasksTaskIdResolveEscalationPostErrors];
export type ResolveTaskEscalationV1AgentsAgentIdTasksTaskIdResolveEscalationPostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type ResumeAgentTaskV1AgentsAgentIdTasksTaskIdResumePostData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/resume';
};
export type ResumeAgentTaskV1AgentsAgentIdTasksTaskIdResumePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ResumeAgentTaskV1AgentsAgentIdTasksTaskIdResumePostError = ResumeAgentTaskV1AgentsAgentIdTasksTaskIdResumePostErrors[keyof ResumeAgentTaskV1AgentsAgentIdTasksTaskIdResumePostErrors];
export type ResumeAgentTaskV1AgentsAgentIdTasksTaskIdResumePostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type RetryAgentTaskV1AgentsAgentIdTasksTaskIdRetryPostData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/retry';
};
export type RetryAgentTaskV1AgentsAgentIdTasksTaskIdRetryPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RetryAgentTaskV1AgentsAgentIdTasksTaskIdRetryPostError = RetryAgentTaskV1AgentsAgentIdTasksTaskIdRetryPostErrors[keyof RetryAgentTaskV1AgentsAgentIdTasksTaskIdRetryPostErrors];
export type RetryAgentTaskV1AgentsAgentIdTasksTaskIdRetryPostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type ListTaskSandboxFilesV1AgentsAgentIdTasksTaskIdSandboxFilesGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: {
        /**
         * Prefix
         */
        prefix?: string;
    };
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/sandbox/files';
};
export type ListTaskSandboxFilesV1AgentsAgentIdTasksTaskIdSandboxFilesGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListTaskSandboxFilesV1AgentsAgentIdTasksTaskIdSandboxFilesGetError = ListTaskSandboxFilesV1AgentsAgentIdTasksTaskIdSandboxFilesGetErrors[keyof ListTaskSandboxFilesV1AgentsAgentIdTasksTaskIdSandboxFilesGetErrors];
export type ListTaskSandboxFilesV1AgentsAgentIdTasksTaskIdSandboxFilesGetResponses = {
    /**
     * Successful Response
     */
    200: SandboxFileListResponse;
};
export type ListTaskSandboxFilesV1AgentsAgentIdTasksTaskIdSandboxFilesGetResponse = ListTaskSandboxFilesV1AgentsAgentIdTasksTaskIdSandboxFilesGetResponses[keyof ListTaskSandboxFilesV1AgentsAgentIdTasksTaskIdSandboxFilesGetResponses];
export type ReadTaskSandboxFileV1AgentsAgentIdTasksTaskIdSandboxFilesFilePathGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
        /**
         * File Path
         */
        file_path: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/sandbox/files/{file_path}';
};
export type ReadTaskSandboxFileV1AgentsAgentIdTasksTaskIdSandboxFilesFilePathGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ReadTaskSandboxFileV1AgentsAgentIdTasksTaskIdSandboxFilesFilePathGetError = ReadTaskSandboxFileV1AgentsAgentIdTasksTaskIdSandboxFilesFilePathGetErrors[keyof ReadTaskSandboxFileV1AgentsAgentIdTasksTaskIdSandboxFilesFilePathGetErrors];
export type ReadTaskSandboxFileV1AgentsAgentIdTasksTaskIdSandboxFilesFilePathGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type GetAgentTaskStatusV1AgentsAgentIdTasksTaskIdStatusGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/status';
};
export type GetAgentTaskStatusV1AgentsAgentIdTasksTaskIdStatusGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetAgentTaskStatusV1AgentsAgentIdTasksTaskIdStatusGetError = GetAgentTaskStatusV1AgentsAgentIdTasksTaskIdStatusGetErrors[keyof GetAgentTaskStatusV1AgentsAgentIdTasksTaskIdStatusGetErrors];
export type GetAgentTaskStatusV1AgentsAgentIdTasksTaskIdStatusGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type GetTaskSummaryV1AgentsAgentIdTasksTaskIdSummaryGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/summary';
};
export type GetTaskSummaryV1AgentsAgentIdTasksTaskIdSummaryGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetTaskSummaryV1AgentsAgentIdTasksTaskIdSummaryGetError = GetTaskSummaryV1AgentsAgentIdTasksTaskIdSummaryGetErrors[keyof GetTaskSummaryV1AgentsAgentIdTasksTaskIdSummaryGetErrors];
export type GetTaskSummaryV1AgentsAgentIdTasksTaskIdSummaryGetResponses = {
    /**
     * Successful Response
     */
    200: TaskSummary;
};
export type GetTaskSummaryV1AgentsAgentIdTasksTaskIdSummaryGetResponse = GetTaskSummaryV1AgentsAgentIdTasksTaskIdSummaryGetResponses[keyof GetTaskSummaryV1AgentsAgentIdTasksTaskIdSummaryGetResponses];
export type GetTaskCostV1AgentsAgentIdTasksTaskIdCostGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/cost';
};
export type GetTaskCostV1AgentsAgentIdTasksTaskIdCostGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetTaskCostV1AgentsAgentIdTasksTaskIdCostGetError = GetTaskCostV1AgentsAgentIdTasksTaskIdCostGetErrors[keyof GetTaskCostV1AgentsAgentIdTasksTaskIdCostGetErrors];
export type GetTaskCostV1AgentsAgentIdTasksTaskIdCostGetResponses = {
    /**
     * Successful Response
     */
    200: TaskCost;
};
export type GetTaskCostV1AgentsAgentIdTasksTaskIdCostGetResponse = GetTaskCostV1AgentsAgentIdTasksTaskIdCostGetResponses[keyof GetTaskCostV1AgentsAgentIdTasksTaskIdCostGetResponses];
export type DeleteWalletV1AgentsAgentIdWalletDeleteData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/wallet';
};
export type DeleteWalletV1AgentsAgentIdWalletDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteWalletV1AgentsAgentIdWalletDeleteError = DeleteWalletV1AgentsAgentIdWalletDeleteErrors[keyof DeleteWalletV1AgentsAgentIdWalletDeleteErrors];
export type DeleteWalletV1AgentsAgentIdWalletDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeleteWalletV1AgentsAgentIdWalletDeleteResponse = DeleteWalletV1AgentsAgentIdWalletDeleteResponses[keyof DeleteWalletV1AgentsAgentIdWalletDeleteResponses];
export type GetWalletV1AgentsAgentIdWalletGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/wallet';
};
export type GetWalletV1AgentsAgentIdWalletGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetWalletV1AgentsAgentIdWalletGetError = GetWalletV1AgentsAgentIdWalletGetErrors[keyof GetWalletV1AgentsAgentIdWalletGetErrors];
export type GetWalletV1AgentsAgentIdWalletGetResponses = {
    /**
     * Successful Response
     */
    200: WalletResponse;
};
export type GetWalletV1AgentsAgentIdWalletGetResponse = GetWalletV1AgentsAgentIdWalletGetResponses[keyof GetWalletV1AgentsAgentIdWalletGetResponses];
export type CreateWalletV1AgentsAgentIdWalletPostData = {
    body: CreateWalletRequest;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/wallet';
};
export type CreateWalletV1AgentsAgentIdWalletPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateWalletV1AgentsAgentIdWalletPostError = CreateWalletV1AgentsAgentIdWalletPostErrors[keyof CreateWalletV1AgentsAgentIdWalletPostErrors];
export type CreateWalletV1AgentsAgentIdWalletPostResponses = {
    /**
     * Successful Response
     */
    201: WalletResponse;
};
export type CreateWalletV1AgentsAgentIdWalletPostResponse = CreateWalletV1AgentsAgentIdWalletPostResponses[keyof CreateWalletV1AgentsAgentIdWalletPostResponses];
export type UpdateWalletV1AgentsAgentIdWalletPutData = {
    body: UpdateWalletRequest;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/wallet';
};
export type UpdateWalletV1AgentsAgentIdWalletPutErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateWalletV1AgentsAgentIdWalletPutError = UpdateWalletV1AgentsAgentIdWalletPutErrors[keyof UpdateWalletV1AgentsAgentIdWalletPutErrors];
export type UpdateWalletV1AgentsAgentIdWalletPutResponses = {
    /**
     * Successful Response
     */
    200: WalletResponse;
};
export type UpdateWalletV1AgentsAgentIdWalletPutResponse = UpdateWalletV1AgentsAgentIdWalletPutResponses[keyof UpdateWalletV1AgentsAgentIdWalletPutResponses];
export type GetWalletBalanceV1AgentsAgentIdWalletBalanceGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/wallet/balance';
};
export type GetWalletBalanceV1AgentsAgentIdWalletBalanceGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetWalletBalanceV1AgentsAgentIdWalletBalanceGetError = GetWalletBalanceV1AgentsAgentIdWalletBalanceGetErrors[keyof GetWalletBalanceV1AgentsAgentIdWalletBalanceGetErrors];
export type GetWalletBalanceV1AgentsAgentIdWalletBalanceGetResponses = {
    /**
     * Successful Response
     */
    200: WalletBalanceResponse;
};
export type GetWalletBalanceV1AgentsAgentIdWalletBalanceGetResponse = GetWalletBalanceV1AgentsAgentIdWalletBalanceGetResponses[keyof GetWalletBalanceV1AgentsAgentIdWalletBalanceGetResponses];
export type FundWalletV1AgentsAgentIdWalletFundPostData = {
    body: FundWalletRequest;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/wallet/fund';
};
export type FundWalletV1AgentsAgentIdWalletFundPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type FundWalletV1AgentsAgentIdWalletFundPostError = FundWalletV1AgentsAgentIdWalletFundPostErrors[keyof FundWalletV1AgentsAgentIdWalletFundPostErrors];
export type FundWalletV1AgentsAgentIdWalletFundPostResponses = {
    /**
     * Successful Response
     */
    200: WalletResponse;
};
export type FundWalletV1AgentsAgentIdWalletFundPostResponse = FundWalletV1AgentsAgentIdWalletFundPostResponses[keyof FundWalletV1AgentsAgentIdWalletFundPostResponses];
export type GetPaymentHistoryV1AgentsAgentIdWalletPaymentsGetData = {
    body?: never;
    path: {
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: {
        /**
         * Protocol
         *
         * Filter by protocol (x402, mpp)
         */
        protocol?: string | null;
        /**
         * Status
         *
         * Filter by status
         */
        status?: string | null;
        /**
         * From Date
         *
         * Filter from date
         */
        from_date?: string | null;
        /**
         * To Date
         *
         * Filter to date
         */
        to_date?: string | null;
        /**
         * Page
         */
        page?: number;
        /**
         * Page Size
         */
        page_size?: number;
    };
    url: '/v1/workspaces/{workspace}/agents/{agent_id}/wallet/payments';
};
export type GetPaymentHistoryV1AgentsAgentIdWalletPaymentsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetPaymentHistoryV1AgentsAgentIdWalletPaymentsGetError = GetPaymentHistoryV1AgentsAgentIdWalletPaymentsGetErrors[keyof GetPaymentHistoryV1AgentsAgentIdWalletPaymentsGetErrors];
export type GetPaymentHistoryV1AgentsAgentIdWalletPaymentsGetResponses = {
    /**
     * Successful Response
     */
    200: PaginatedPaymentsResponse;
};
export type GetPaymentHistoryV1AgentsAgentIdWalletPaymentsGetResponse = GetPaymentHistoryV1AgentsAgentIdWalletPaymentsGetResponses[keyof GetPaymentHistoryV1AgentsAgentIdWalletPaymentsGetResponses];
export type ListApiKeysV1ApiKeysGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Agent Id
         *
         * Only the keys bound to this agent
         */
        agent_id?: string | null;
    };
    url: '/v1/workspaces/{workspace}/api-keys/';
};
export type ListApiKeysV1ApiKeysGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListApiKeysV1ApiKeysGetError = ListApiKeysV1ApiKeysGetErrors[keyof ListApiKeysV1ApiKeysGetErrors];
export type ListApiKeysV1ApiKeysGetResponses = {
    /**
     * Response List Api Keys V1 Api Keys  Get
     *
     * Successful Response
     */
    200: Array<ApiKeyResponse>;
};
export type ListApiKeysV1ApiKeysGetResponse = ListApiKeysV1ApiKeysGetResponses[keyof ListApiKeysV1ApiKeysGetResponses];
export type CreateApiKeyV1ApiKeysPostData = {
    body: ApiKeyCreateRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/api-keys/';
};
export type CreateApiKeyV1ApiKeysPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateApiKeyV1ApiKeysPostError = CreateApiKeyV1ApiKeysPostErrors[keyof CreateApiKeyV1ApiKeysPostErrors];
export type CreateApiKeyV1ApiKeysPostResponses = {
    /**
     * Successful Response
     */
    201: ApiKeyCreateResponse;
};
export type CreateApiKeyV1ApiKeysPostResponse = CreateApiKeyV1ApiKeysPostResponses[keyof CreateApiKeyV1ApiKeysPostResponses];
export type RevokeApiKeyV1ApiKeysTokenIdDeleteData = {
    body?: never;
    path: {
        /**
         * Token Id
         */
        token_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/api-keys/{token_id}';
};
export type RevokeApiKeyV1ApiKeysTokenIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RevokeApiKeyV1ApiKeysTokenIdDeleteError = RevokeApiKeyV1ApiKeysTokenIdDeleteErrors[keyof RevokeApiKeyV1ApiKeysTokenIdDeleteErrors];
export type RevokeApiKeyV1ApiKeysTokenIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type RevokeApiKeyV1ApiKeysTokenIdDeleteResponse = RevokeApiKeyV1ApiKeysTokenIdDeleteResponses[keyof RevokeApiKeyV1ApiKeysTokenIdDeleteResponses];
export type GetApiKeyV1ApiKeysTokenIdGetData = {
    body?: never;
    path: {
        /**
         * Token Id
         */
        token_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/api-keys/{token_id}';
};
export type GetApiKeyV1ApiKeysTokenIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetApiKeyV1ApiKeysTokenIdGetError = GetApiKeyV1ApiKeysTokenIdGetErrors[keyof GetApiKeyV1ApiKeysTokenIdGetErrors];
export type GetApiKeyV1ApiKeysTokenIdGetResponses = {
    /**
     * Successful Response
     */
    200: ApiKeyResponse;
};
export type GetApiKeyV1ApiKeysTokenIdGetResponse = GetApiKeyV1ApiKeysTokenIdGetResponses[keyof GetApiKeyV1ApiKeysTokenIdGetResponses];
export type ListAuditLogsV1AuditLogsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Action
         *
         * Filter by action (e.g. agent.create)
         */
        action?: string | null;
        /**
         * Actor Id
         *
         * Filter by actor ID
         */
        actor_id?: string | null;
        /**
         * Resource Type
         *
         * Filter by resource type
         */
        resource_type?: string | null;
        /**
         * Resource Id
         *
         * Filter by resource ID
         */
        resource_id?: string | null;
        /**
         * Since
         *
         * Events after this time (ISO 8601)
         */
        since?: string | null;
        /**
         * Until
         *
         * Events before this time (ISO 8601)
         */
        until?: string | null;
        /**
         * Cursor
         *
         * Cursor for pagination
         */
        cursor?: string | null;
        /**
         * Limit
         *
         * Max events to return
         */
        limit?: number;
    };
    url: '/v1/workspaces/{workspace}/audit-logs/';
};
export type ListAuditLogsV1AuditLogsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListAuditLogsV1AuditLogsGetError = ListAuditLogsV1AuditLogsGetErrors[keyof ListAuditLogsV1AuditLogsGetErrors];
export type ListAuditLogsV1AuditLogsGetResponses = {
    /**
     * Successful Response
     */
    200: AuditLogListResponse;
};
export type ListAuditLogsV1AuditLogsGetResponse = ListAuditLogsV1AuditLogsGetResponses[keyof ListAuditLogsV1AuditLogsGetResponses];
export type GetBalanceV1BalanceGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/balance';
};
export type GetBalanceV1BalanceGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetBalanceV1BalanceGetError = GetBalanceV1BalanceGetErrors[keyof GetBalanceV1BalanceGetErrors];
export type GetBalanceV1BalanceGetResponses = {
    /**
     * Response Get Balance V1 Balance Get
     *
     * Successful Response
     */
    200: BalanceResponse | null;
};
export type GetBalanceV1BalanceGetResponse = GetBalanceV1BalanceGetResponses[keyof GetBalanceV1BalanceGetResponses];
export type AnalyzeBundleV1BundlesAnalyzePostData = {
    body: AnalyzeRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/bundles/analyze';
};
export type AnalyzeBundleV1BundlesAnalyzePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type AnalyzeBundleV1BundlesAnalyzePostError = AnalyzeBundleV1BundlesAnalyzePostErrors[keyof AnalyzeBundleV1BundlesAnalyzePostErrors];
export type AnalyzeBundleV1BundlesAnalyzePostResponses = {
    /**
     * Successful Response
     */
    200: ImportPreview;
};
export type AnalyzeBundleV1BundlesAnalyzePostResponse = AnalyzeBundleV1BundlesAnalyzePostResponses[keyof AnalyzeBundleV1BundlesAnalyzePostResponses];
export type InstallBundleV1BundlesInstallPostData = {
    body: InstallRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/bundles/install';
};
export type InstallBundleV1BundlesInstallPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type InstallBundleV1BundlesInstallPostError = InstallBundleV1BundlesInstallPostErrors[keyof InstallBundleV1BundlesInstallPostErrors];
export type InstallBundleV1BundlesInstallPostResponses = {
    /**
     * Successful Response
     */
    200: InstallResult;
};
export type InstallBundleV1BundlesInstallPostResponse = InstallBundleV1BundlesInstallPostResponses[keyof InstallBundleV1BundlesInstallPostResponses];
export type ListClientsV1ClientsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Limit
         */
        limit?: number;
        /**
         * Offset
         */
        offset?: number;
    };
    url: '/v1/workspaces/{workspace}/clients/';
};
export type ListClientsV1ClientsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListClientsV1ClientsGetError = ListClientsV1ClientsGetErrors[keyof ListClientsV1ClientsGetErrors];
export type ListClientsV1ClientsGetResponses = {
    /**
     * Response List Clients V1 Clients  Get
     *
     * Successful Response
     */
    200: Array<ClientResponse>;
};
export type ListClientsV1ClientsGetResponse = ListClientsV1ClientsGetResponses[keyof ListClientsV1ClientsGetResponses];
export type CreateClientV1ClientsPostData = {
    body: ClientCreate;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/clients/';
};
export type CreateClientV1ClientsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateClientV1ClientsPostError = CreateClientV1ClientsPostErrors[keyof CreateClientV1ClientsPostErrors];
export type CreateClientV1ClientsPostResponses = {
    /**
     * Successful Response
     */
    201: ClientResponse;
};
export type CreateClientV1ClientsPostResponse = CreateClientV1ClientsPostResponses[keyof CreateClientV1ClientsPostResponses];
export type ListPlatformToolsetsV1ClientsPlatformToolsetsGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/clients/platform-toolsets';
};
export type ListPlatformToolsetsV1ClientsPlatformToolsetsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListPlatformToolsetsV1ClientsPlatformToolsetsGetError = ListPlatformToolsetsV1ClientsPlatformToolsetsGetErrors[keyof ListPlatformToolsetsV1ClientsPlatformToolsetsGetErrors];
export type ListPlatformToolsetsV1ClientsPlatformToolsetsGetResponses = {
    /**
     * Response List Platform Toolsets V1 Clients Platform Toolsets Get
     *
     * Successful Response
     */
    200: Array<PlatformToolsetResponse>;
};
export type ListPlatformToolsetsV1ClientsPlatformToolsetsGetResponse = ListPlatformToolsetsV1ClientsPlatformToolsetsGetResponses[keyof ListPlatformToolsetsV1ClientsPlatformToolsetsGetResponses];
export type DeleteClientV1ClientsClientIdDeleteData = {
    body?: never;
    path: {
        /**
         * Client Id
         */
        client_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/clients/{client_id}';
};
export type DeleteClientV1ClientsClientIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteClientV1ClientsClientIdDeleteError = DeleteClientV1ClientsClientIdDeleteErrors[keyof DeleteClientV1ClientsClientIdDeleteErrors];
export type DeleteClientV1ClientsClientIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeleteClientV1ClientsClientIdDeleteResponse = DeleteClientV1ClientsClientIdDeleteResponses[keyof DeleteClientV1ClientsClientIdDeleteResponses];
export type GetClientV1ClientsClientIdGetData = {
    body?: never;
    path: {
        /**
         * Client Id
         */
        client_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/clients/{client_id}';
};
export type GetClientV1ClientsClientIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetClientV1ClientsClientIdGetError = GetClientV1ClientsClientIdGetErrors[keyof GetClientV1ClientsClientIdGetErrors];
export type GetClientV1ClientsClientIdGetResponses = {
    /**
     * Successful Response
     */
    200: ClientResponse;
};
export type GetClientV1ClientsClientIdGetResponse = GetClientV1ClientsClientIdGetResponses[keyof GetClientV1ClientsClientIdGetResponses];
export type UpdateClientV1ClientsClientIdPatchData = {
    body: ClientUpdate;
    path: {
        /**
         * Client Id
         */
        client_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/clients/{client_id}';
};
export type UpdateClientV1ClientsClientIdPatchErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateClientV1ClientsClientIdPatchError = UpdateClientV1ClientsClientIdPatchErrors[keyof UpdateClientV1ClientsClientIdPatchErrors];
export type UpdateClientV1ClientsClientIdPatchResponses = {
    /**
     * Successful Response
     */
    200: ClientResponse;
};
export type UpdateClientV1ClientsClientIdPatchResponse = UpdateClientV1ClientsClientIdPatchResponses[keyof UpdateClientV1ClientsClientIdPatchResponses];
export type HarnessAgentV1ClientsClientIdAgentPostData = {
    body?: never;
    path: {
        /**
         * Client Id
         */
        client_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/clients/{client_id}/agent';
};
export type HarnessAgentV1ClientsClientIdAgentPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type HarnessAgentV1ClientsClientIdAgentPostError = HarnessAgentV1ClientsClientIdAgentPostErrors[keyof HarnessAgentV1ClientsClientIdAgentPostErrors];
export type HarnessAgentV1ClientsClientIdAgentPostResponses = {
    /**
     * Successful Response
     */
    200: AgentResponse;
};
export type HarnessAgentV1ClientsClientIdAgentPostResponse = HarnessAgentV1ClientsClientIdAgentPostResponses[keyof HarnessAgentV1ClientsClientIdAgentPostResponses];
export type AddPlatformToolsetToClientV1ClientsClientIdPlatformToolsetsPostData = {
    body: PlatformToolsetAssociationBody;
    path: {
        /**
         * Client Id
         */
        client_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/clients/{client_id}/platform-toolsets';
};
export type AddPlatformToolsetToClientV1ClientsClientIdPlatformToolsetsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type AddPlatformToolsetToClientV1ClientsClientIdPlatformToolsetsPostError = AddPlatformToolsetToClientV1ClientsClientIdPlatformToolsetsPostErrors[keyof AddPlatformToolsetToClientV1ClientsClientIdPlatformToolsetsPostErrors];
export type AddPlatformToolsetToClientV1ClientsClientIdPlatformToolsetsPostResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type AddPlatformToolsetToClientV1ClientsClientIdPlatformToolsetsPostResponse = AddPlatformToolsetToClientV1ClientsClientIdPlatformToolsetsPostResponses[keyof AddPlatformToolsetToClientV1ClientsClientIdPlatformToolsetsPostResponses];
export type RemovePlatformToolsetFromClientV1ClientsClientIdPlatformToolsetsToolsetDeleteData = {
    body?: never;
    path: {
        /**
         * Client Id
         */
        client_id: string;
        /**
         * Toolset
         */
        toolset: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/clients/{client_id}/platform-toolsets/{toolset}';
};
export type RemovePlatformToolsetFromClientV1ClientsClientIdPlatformToolsetsToolsetDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RemovePlatformToolsetFromClientV1ClientsClientIdPlatformToolsetsToolsetDeleteError = RemovePlatformToolsetFromClientV1ClientsClientIdPlatformToolsetsToolsetDeleteErrors[keyof RemovePlatformToolsetFromClientV1ClientsClientIdPlatformToolsetsToolsetDeleteErrors];
export type RemovePlatformToolsetFromClientV1ClientsClientIdPlatformToolsetsToolsetDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type RemovePlatformToolsetFromClientV1ClientsClientIdPlatformToolsetsToolsetDeleteResponse = RemovePlatformToolsetFromClientV1ClientsClientIdPlatformToolsetsToolsetDeleteResponses[keyof RemovePlatformToolsetFromClientV1ClientsClientIdPlatformToolsetsToolsetDeleteResponses];
export type AddSkillToClientV1ClientsClientIdSkillsPostData = {
    body: AssociationBody;
    path: {
        /**
         * Client Id
         */
        client_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/clients/{client_id}/skills';
};
export type AddSkillToClientV1ClientsClientIdSkillsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type AddSkillToClientV1ClientsClientIdSkillsPostError = AddSkillToClientV1ClientsClientIdSkillsPostErrors[keyof AddSkillToClientV1ClientsClientIdSkillsPostErrors];
export type AddSkillToClientV1ClientsClientIdSkillsPostResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type AddSkillToClientV1ClientsClientIdSkillsPostResponse = AddSkillToClientV1ClientsClientIdSkillsPostResponses[keyof AddSkillToClientV1ClientsClientIdSkillsPostResponses];
export type RemoveSkillFromClientV1ClientsClientIdSkillsSkillIdDeleteData = {
    body?: never;
    path: {
        /**
         * Client Id
         */
        client_id: string;
        /**
         * Skill Id
         */
        skill_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/clients/{client_id}/skills/{skill_id}';
};
export type RemoveSkillFromClientV1ClientsClientIdSkillsSkillIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RemoveSkillFromClientV1ClientsClientIdSkillsSkillIdDeleteError = RemoveSkillFromClientV1ClientsClientIdSkillsSkillIdDeleteErrors[keyof RemoveSkillFromClientV1ClientsClientIdSkillsSkillIdDeleteErrors];
export type RemoveSkillFromClientV1ClientsClientIdSkillsSkillIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type RemoveSkillFromClientV1ClientsClientIdSkillsSkillIdDeleteResponse = RemoveSkillFromClientV1ClientsClientIdSkillsSkillIdDeleteResponses[keyof RemoveSkillFromClientV1ClientsClientIdSkillsSkillIdDeleteResponses];
export type GetDashboardV1DashboardGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/dashboard';
};
export type GetDashboardV1DashboardGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetDashboardV1DashboardGetError = GetDashboardV1DashboardGetErrors[keyof GetDashboardV1DashboardGetErrors];
export type GetDashboardV1DashboardGetResponses = {
    /**
     * Successful Response
     */
    200: DashboardResponse;
};
export type GetDashboardV1DashboardGetResponse = GetDashboardV1DashboardGetResponses[keyof GetDashboardV1DashboardGetResponses];
export type ListEgressExitsV1EgressExitsGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/egress-exits/';
};
export type ListEgressExitsV1EgressExitsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListEgressExitsV1EgressExitsGetError = ListEgressExitsV1EgressExitsGetErrors[keyof ListEgressExitsV1EgressExitsGetErrors];
export type ListEgressExitsV1EgressExitsGetResponses = {
    /**
     * Response List Egress Exits V1 Egress Exits  Get
     *
     * Successful Response
     */
    200: Array<EgressExitResponse>;
};
export type ListEgressExitsV1EgressExitsGetResponse = ListEgressExitsV1EgressExitsGetResponses[keyof ListEgressExitsV1EgressExitsGetResponses];
export type CreateEgressExitV1EgressExitsPostData = {
    body: EgressExitCreate;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/egress-exits/';
};
export type CreateEgressExitV1EgressExitsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateEgressExitV1EgressExitsPostError = CreateEgressExitV1EgressExitsPostErrors[keyof CreateEgressExitV1EgressExitsPostErrors];
export type CreateEgressExitV1EgressExitsPostResponses = {
    /**
     * Successful Response
     */
    201: EgressExitResponse;
};
export type CreateEgressExitV1EgressExitsPostResponse = CreateEgressExitV1EgressExitsPostResponses[keyof CreateEgressExitV1EgressExitsPostResponses];
export type DeleteEgressExitV1EgressExitsExitIdDeleteData = {
    body?: never;
    path: {
        /**
         * Exit Id
         */
        exit_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/egress-exits/{exit_id}';
};
export type DeleteEgressExitV1EgressExitsExitIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteEgressExitV1EgressExitsExitIdDeleteError = DeleteEgressExitV1EgressExitsExitIdDeleteErrors[keyof DeleteEgressExitV1EgressExitsExitIdDeleteErrors];
export type DeleteEgressExitV1EgressExitsExitIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeleteEgressExitV1EgressExitsExitIdDeleteResponse = DeleteEgressExitV1EgressExitsExitIdDeleteResponses[keyof DeleteEgressExitV1EgressExitsExitIdDeleteResponses];
export type GetEgressExitV1EgressExitsExitIdGetData = {
    body?: never;
    path: {
        /**
         * Exit Id
         */
        exit_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/egress-exits/{exit_id}';
};
export type GetEgressExitV1EgressExitsExitIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetEgressExitV1EgressExitsExitIdGetError = GetEgressExitV1EgressExitsExitIdGetErrors[keyof GetEgressExitV1EgressExitsExitIdGetErrors];
export type GetEgressExitV1EgressExitsExitIdGetResponses = {
    /**
     * Successful Response
     */
    200: EgressExitResponse;
};
export type GetEgressExitV1EgressExitsExitIdGetResponse = GetEgressExitV1EgressExitsExitIdGetResponses[keyof GetEgressExitV1EgressExitsExitIdGetResponses];
export type UpdateEgressExitV1EgressExitsExitIdPatchData = {
    body: EgressExitUpdate;
    path: {
        /**
         * Exit Id
         */
        exit_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/egress-exits/{exit_id}';
};
export type UpdateEgressExitV1EgressExitsExitIdPatchErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateEgressExitV1EgressExitsExitIdPatchError = UpdateEgressExitV1EgressExitsExitIdPatchErrors[keyof UpdateEgressExitV1EgressExitsExitIdPatchErrors];
export type UpdateEgressExitV1EgressExitsExitIdPatchResponses = {
    /**
     * Successful Response
     */
    200: EgressExitResponse;
};
export type UpdateEgressExitV1EgressExitsExitIdPatchResponse = UpdateEgressExitV1EgressExitsExitIdPatchResponses[keyof UpdateEgressExitV1EgressExitsExitIdPatchResponses];
export type ExportWorkspaceConfigV1ExportGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/export';
};
export type ExportWorkspaceConfigV1ExportGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ExportWorkspaceConfigV1ExportGetError = ExportWorkspaceConfigV1ExportGetErrors[keyof ExportWorkspaceConfigV1ExportGetErrors];
export type ExportWorkspaceConfigV1ExportGetResponses = {
    /**
     * Successful Response
     */
    200: string;
};
export type ExportWorkspaceConfigV1ExportGetResponse = ExportWorkspaceConfigV1ExportGetResponses[keyof ExportWorkspaceConfigV1ExportGetResponses];
export type ListWorkspaceFilesV1FilesGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/files';
};
export type ListWorkspaceFilesV1FilesGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListWorkspaceFilesV1FilesGetError = ListWorkspaceFilesV1FilesGetErrors[keyof ListWorkspaceFilesV1FilesGetErrors];
export type ListWorkspaceFilesV1FilesGetResponses = {
    /**
     * Successful Response
     */
    200: WorkspaceFileListResponse;
};
export type ListWorkspaceFilesV1FilesGetResponse = ListWorkspaceFilesV1FilesGetResponses[keyof ListWorkspaceFilesV1FilesGetResponses];
export type CreateWorkspaceDirectoryV1FilesDirectoriesPostData = {
    body: CreateWorkspaceDirectoryRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/files/directories';
};
export type CreateWorkspaceDirectoryV1FilesDirectoriesPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateWorkspaceDirectoryV1FilesDirectoriesPostError = CreateWorkspaceDirectoryV1FilesDirectoriesPostErrors[keyof CreateWorkspaceDirectoryV1FilesDirectoriesPostErrors];
export type CreateWorkspaceDirectoryV1FilesDirectoriesPostResponses = {
    /**
     * Successful Response
     */
    201: WorkspaceDirectoryResponse;
};
export type CreateWorkspaceDirectoryV1FilesDirectoriesPostResponse = CreateWorkspaceDirectoryV1FilesDirectoriesPostResponses[keyof CreateWorkspaceDirectoryV1FilesDirectoriesPostResponses];
export type StreamWorkspaceFileV1FilesDownloadFilePathGetData = {
    body?: never;
    path: {
        /**
         * File Path
         */
        file_path: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/files/download/{file_path}';
};
export type StreamWorkspaceFileV1FilesDownloadFilePathGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type StreamWorkspaceFileV1FilesDownloadFilePathGetError = StreamWorkspaceFileV1FilesDownloadFilePathGetErrors[keyof StreamWorkspaceFileV1FilesDownloadFilePathGetErrors];
export type StreamWorkspaceFileV1FilesDownloadFilePathGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type WorkspaceFileHistoryV1FilesHistoryGetData = {
    body?: never;
    path?: never;
    query: {
        /**
         * Path
         */
        path: string;
    };
    url: '/v1/workspaces/{workspace}/files/history';
};
export type WorkspaceFileHistoryV1FilesHistoryGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type WorkspaceFileHistoryV1FilesHistoryGetError = WorkspaceFileHistoryV1FilesHistoryGetErrors[keyof WorkspaceFileHistoryV1FilesHistoryGetErrors];
export type WorkspaceFileHistoryV1FilesHistoryGetResponses = {
    /**
     * Successful Response
     */
    200: ArtifactHistoryResponse;
};
export type WorkspaceFileHistoryV1FilesHistoryGetResponse = WorkspaceFileHistoryV1FilesHistoryGetResponses[keyof WorkspaceFileHistoryV1FilesHistoryGetResponses];
export type MoveWorkspaceFileV1FilesMovePostData = {
    body: MoveWorkspaceFileRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/files/move';
};
export type MoveWorkspaceFileV1FilesMovePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type MoveWorkspaceFileV1FilesMovePostError = MoveWorkspaceFileV1FilesMovePostErrors[keyof MoveWorkspaceFileV1FilesMovePostErrors];
export type MoveWorkspaceFileV1FilesMovePostResponses = {
    /**
     * Successful Response
     */
    200: MovedFileResponse;
};
export type MoveWorkspaceFileV1FilesMovePostResponse = MoveWorkspaceFileV1FilesMovePostResponses[keyof MoveWorkspaceFileV1FilesMovePostResponses];
export type RestoreWorkspaceFileV1FilesRestoreFilePathPostData = {
    body?: never;
    path: {
        /**
         * File Path
         */
        file_path: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/files/restore/{file_path}';
};
export type RestoreWorkspaceFileV1FilesRestoreFilePathPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RestoreWorkspaceFileV1FilesRestoreFilePathPostError = RestoreWorkspaceFileV1FilesRestoreFilePathPostErrors[keyof RestoreWorkspaceFileV1FilesRestoreFilePathPostErrors];
export type RestoreWorkspaceFileV1FilesRestoreFilePathPostResponses = {
    /**
     * Successful Response
     */
    200: RestoredFileResponse;
};
export type RestoreWorkspaceFileV1FilesRestoreFilePathPostResponse = RestoreWorkspaceFileV1FilesRestoreFilePathPostResponses[keyof RestoreWorkspaceFileV1FilesRestoreFilePathPostResponses];
export type CreateAttachmentUploadUrlV1FilesUploadUrlPostData = {
    body: PresignUploadRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/files/upload-url';
};
export type CreateAttachmentUploadUrlV1FilesUploadUrlPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateAttachmentUploadUrlV1FilesUploadUrlPostError = CreateAttachmentUploadUrlV1FilesUploadUrlPostErrors[keyof CreateAttachmentUploadUrlV1FilesUploadUrlPostErrors];
export type CreateAttachmentUploadUrlV1FilesUploadUrlPostResponses = {
    /**
     * Successful Response
     */
    200: PresignUploadResponse;
};
export type CreateAttachmentUploadUrlV1FilesUploadUrlPostResponse = CreateAttachmentUploadUrlV1FilesUploadUrlPostResponses[keyof CreateAttachmentUploadUrlV1FilesUploadUrlPostResponses];
export type PlanWorkspaceUploadsV1FilesUploadUrlsPostData = {
    body: UploadPlanRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/files/upload-urls';
};
export type PlanWorkspaceUploadsV1FilesUploadUrlsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type PlanWorkspaceUploadsV1FilesUploadUrlsPostError = PlanWorkspaceUploadsV1FilesUploadUrlsPostErrors[keyof PlanWorkspaceUploadsV1FilesUploadUrlsPostErrors];
export type PlanWorkspaceUploadsV1FilesUploadUrlsPostResponses = {
    /**
     * Successful Response
     */
    200: UploadPlanResponse;
};
export type PlanWorkspaceUploadsV1FilesUploadUrlsPostResponse = PlanWorkspaceUploadsV1FilesUploadUrlsPostResponses[keyof PlanWorkspaceUploadsV1FilesUploadUrlsPostResponses];
export type DeleteWorkspaceFileV1FilesFilePathDeleteData = {
    body?: never;
    path: {
        /**
         * File Path
         */
        file_path: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/files/{file_path}';
};
export type DeleteWorkspaceFileV1FilesFilePathDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteWorkspaceFileV1FilesFilePathDeleteError = DeleteWorkspaceFileV1FilesFilePathDeleteErrors[keyof DeleteWorkspaceFileV1FilesFilePathDeleteErrors];
export type DeleteWorkspaceFileV1FilesFilePathDeleteResponses = {
    /**
     * Successful Response
     */
    200: ArchivedFileResponse;
};
export type DeleteWorkspaceFileV1FilesFilePathDeleteResponse = DeleteWorkspaceFileV1FilesFilePathDeleteResponses[keyof DeleteWorkspaceFileV1FilesFilePathDeleteResponses];
export type DownloadWorkspaceFileV1FilesFilePathGetData = {
    body?: never;
    path: {
        /**
         * File Path
         */
        file_path: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/files/{file_path}';
};
export type DownloadWorkspaceFileV1FilesFilePathGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DownloadWorkspaceFileV1FilesFilePathGetError = DownloadWorkspaceFileV1FilesFilePathGetErrors[keyof DownloadWorkspaceFileV1FilesFilePathGetErrors];
export type DownloadWorkspaceFileV1FilesFilePathGetResponses = {
    /**
     * Successful Response
     */
    200: WorkspaceFileDownloadResponse;
};
export type DownloadWorkspaceFileV1FilesFilePathGetResponse = DownloadWorkspaceFileV1FilesFilePathGetResponses[keyof DownloadWorkspaceFileV1FilesFilePathGetResponses];
export type PreviewEffectivePolicyV1GovernanceEffectivePolicyPreviewPostData = {
    body: EffectivePolicyPreviewRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/governance/effective-policy/preview';
};
export type PreviewEffectivePolicyV1GovernanceEffectivePolicyPreviewPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type PreviewEffectivePolicyV1GovernanceEffectivePolicyPreviewPostError = PreviewEffectivePolicyV1GovernanceEffectivePolicyPreviewPostErrors[keyof PreviewEffectivePolicyV1GovernanceEffectivePolicyPreviewPostErrors];
export type PreviewEffectivePolicyV1GovernanceEffectivePolicyPreviewPostResponses = {
    /**
     * Successful Response
     */
    200: EffectivePolicyResponse;
};
export type PreviewEffectivePolicyV1GovernanceEffectivePolicyPreviewPostResponse = PreviewEffectivePolicyV1GovernanceEffectivePolicyPreviewPostResponses[keyof PreviewEffectivePolicyV1GovernanceEffectivePolicyPreviewPostResponses];
export type GetTaskPolicySnapshotV1GovernanceTaskPolicySnapshotsTaskIdGetData = {
    body?: never;
    path: {
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/governance/task-policy-snapshots/{task_id}';
};
export type GetTaskPolicySnapshotV1GovernanceTaskPolicySnapshotsTaskIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetTaskPolicySnapshotV1GovernanceTaskPolicySnapshotsTaskIdGetError = GetTaskPolicySnapshotV1GovernanceTaskPolicySnapshotsTaskIdGetErrors[keyof GetTaskPolicySnapshotV1GovernanceTaskPolicySnapshotsTaskIdGetErrors];
export type GetTaskPolicySnapshotV1GovernanceTaskPolicySnapshotsTaskIdGetResponses = {
    /**
     * Successful Response
     */
    200: EffectivePolicyResponse;
};
export type GetTaskPolicySnapshotV1GovernanceTaskPolicySnapshotsTaskIdGetResponse = GetTaskPolicySnapshotV1GovernanceTaskPolicySnapshotsTaskIdGetResponses[keyof GetTaskPolicySnapshotV1GovernanceTaskPolicySnapshotsTaskIdGetResponses];
export type GetInboxItemsV1InboxGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Status
         *
         * Filter to a specific inbox status
         */
        status?: 'waiting_for_approval' | 'waiting_for_input' | 'blocked' | null;
        /**
         * Agent Id
         *
         * Filter by agent ID
         */
        agent_id?: string | null;
        /**
         * Page
         */
        page?: number;
        /**
         * Page Size
         */
        page_size?: number;
    };
    url: '/v1/workspaces/{workspace}/inbox/';
};
export type GetInboxItemsV1InboxGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetInboxItemsV1InboxGetError = GetInboxItemsV1InboxGetErrors[keyof GetInboxItemsV1InboxGetErrors];
export type GetInboxItemsV1InboxGetResponses = {
    /**
     * Successful Response
     */
    200: InboxResponse;
};
export type GetInboxItemsV1InboxGetResponse = GetInboxItemsV1InboxGetResponses[keyof GetInboxItemsV1InboxGetResponses];
export type ListApprovalDecisionsV1InboxDecisionsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Page
         */
        page?: number;
        /**
         * Page Size
         */
        page_size?: number;
    };
    url: '/v1/workspaces/{workspace}/inbox/decisions';
};
export type ListApprovalDecisionsV1InboxDecisionsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListApprovalDecisionsV1InboxDecisionsGetError = ListApprovalDecisionsV1InboxDecisionsGetErrors[keyof ListApprovalDecisionsV1InboxDecisionsGetErrors];
export type ListApprovalDecisionsV1InboxDecisionsGetResponses = {
    /**
     * Successful Response
     */
    200: ApprovalDecisionsResponse;
};
export type ListApprovalDecisionsV1InboxDecisionsGetResponse = ListApprovalDecisionsV1InboxDecisionsGetResponses[keyof ListApprovalDecisionsV1InboxDecisionsGetResponses];
export type ListInvitationsV1InvitationsGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/invitations';
};
export type ListInvitationsV1InvitationsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListInvitationsV1InvitationsGetError = ListInvitationsV1InvitationsGetErrors[keyof ListInvitationsV1InvitationsGetErrors];
export type ListInvitationsV1InvitationsGetResponses = {
    /**
     * Response List Invitations V1 Invitations Get
     *
     * Successful Response
     */
    200: Array<InvitationResponse>;
};
export type ListInvitationsV1InvitationsGetResponse = ListInvitationsV1InvitationsGetResponses[keyof ListInvitationsV1InvitationsGetResponses];
export type CreateInvitationV1InvitationsPostData = {
    body: CreateInvitationBody;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/invitations';
};
export type CreateInvitationV1InvitationsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateInvitationV1InvitationsPostError = CreateInvitationV1InvitationsPostErrors[keyof CreateInvitationV1InvitationsPostErrors];
export type CreateInvitationV1InvitationsPostResponses = {
    /**
     * Successful Response
     */
    201: InvitationCreatedResponse;
};
export type CreateInvitationV1InvitationsPostResponse = CreateInvitationV1InvitationsPostResponses[keyof CreateInvitationV1InvitationsPostResponses];
export type RevokeInvitationV1InvitationsInvitationIdDeleteData = {
    body?: never;
    path: {
        /**
         * Invitation Id
         */
        invitation_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/invitations/{invitation_id}';
};
export type RevokeInvitationV1InvitationsInvitationIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RevokeInvitationV1InvitationsInvitationIdDeleteError = RevokeInvitationV1InvitationsInvitationIdDeleteErrors[keyof RevokeInvitationV1InvitationsInvitationIdDeleteErrors];
export type RevokeInvitationV1InvitationsInvitationIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type RevokeInvitationV1InvitationsInvitationIdDeleteResponse = RevokeInvitationV1InvitationsInvitationIdDeleteResponses[keyof RevokeInvitationV1InvitationsInvitationIdDeleteResponses];
export type ArchiveWorkspaceV1WorkspacesWorkspaceArchivePostData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/archive';
};
export type ArchiveWorkspaceV1WorkspacesWorkspaceArchivePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ArchiveWorkspaceV1WorkspacesWorkspaceArchivePostError = ArchiveWorkspaceV1WorkspacesWorkspaceArchivePostErrors[keyof ArchiveWorkspaceV1WorkspacesWorkspaceArchivePostErrors];
export type ArchiveWorkspaceV1WorkspacesWorkspaceArchivePostResponses = {
    /**
     * Successful Response
     */
    200: WorkspaceResponse;
};
export type ArchiveWorkspaceV1WorkspacesWorkspaceArchivePostResponse = ArchiveWorkspaceV1WorkspacesWorkspaceArchivePostResponses[keyof ArchiveWorkspaceV1WorkspacesWorkspaceArchivePostResponses];
export type RestoreWorkspaceV1WorkspacesWorkspaceRestorePostData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/restore';
};
export type RestoreWorkspaceV1WorkspacesWorkspaceRestorePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RestoreWorkspaceV1WorkspacesWorkspaceRestorePostError = RestoreWorkspaceV1WorkspacesWorkspaceRestorePostErrors[keyof RestoreWorkspaceV1WorkspacesWorkspaceRestorePostErrors];
export type RestoreWorkspaceV1WorkspacesWorkspaceRestorePostResponses = {
    /**
     * Successful Response
     */
    200: WorkspaceResponse;
};
export type RestoreWorkspaceV1WorkspacesWorkspaceRestorePostResponse = RestoreWorkspaceV1WorkspacesWorkspaceRestorePostResponses[keyof RestoreWorkspaceV1WorkspacesWorkspaceRestorePostResponses];
export type DeleteWorkspaceLogoV1LogoDeleteData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/logo';
};
export type DeleteWorkspaceLogoV1LogoDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteWorkspaceLogoV1LogoDeleteError = DeleteWorkspaceLogoV1LogoDeleteErrors[keyof DeleteWorkspaceLogoV1LogoDeleteErrors];
export type DeleteWorkspaceLogoV1LogoDeleteResponses = {
    /**
     * Successful Response
     */
    200: WorkspaceResponse;
};
export type DeleteWorkspaceLogoV1LogoDeleteResponse = DeleteWorkspaceLogoV1LogoDeleteResponses[keyof DeleteWorkspaceLogoV1LogoDeleteResponses];
export type UploadWorkspaceLogoV1LogoPutData = {
    body: BodyUploadWorkspaceLogoV1LogoPut;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/logo';
};
export type UploadWorkspaceLogoV1LogoPutErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UploadWorkspaceLogoV1LogoPutError = UploadWorkspaceLogoV1LogoPutErrors[keyof UploadWorkspaceLogoV1LogoPutErrors];
export type UploadWorkspaceLogoV1LogoPutResponses = {
    /**
     * Successful Response
     */
    200: WorkspaceResponse;
};
export type UploadWorkspaceLogoV1LogoPutResponse = UploadWorkspaceLogoV1LogoPutResponses[keyof UploadWorkspaceLogoV1LogoPutResponses];
export type ListMcpAuthConfigsV1McpAuthConfigsGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/mcp-auth-configs/';
};
export type ListMcpAuthConfigsV1McpAuthConfigsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListMcpAuthConfigsV1McpAuthConfigsGetError = ListMcpAuthConfigsV1McpAuthConfigsGetErrors[keyof ListMcpAuthConfigsV1McpAuthConfigsGetErrors];
export type ListMcpAuthConfigsV1McpAuthConfigsGetResponses = {
    /**
     * Response List Mcp Auth Configs V1 Mcp Auth Configs  Get
     *
     * Successful Response
     */
    200: Array<McpAuthConfigResponse>;
};
export type ListMcpAuthConfigsV1McpAuthConfigsGetResponse = ListMcpAuthConfigsV1McpAuthConfigsGetResponses[keyof ListMcpAuthConfigsV1McpAuthConfigsGetResponses];
export type CreateMcpAuthConfigV1McpAuthConfigsPostData = {
    body: McpAuthConfigCreateRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/mcp-auth-configs/';
};
export type CreateMcpAuthConfigV1McpAuthConfigsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateMcpAuthConfigV1McpAuthConfigsPostError = CreateMcpAuthConfigV1McpAuthConfigsPostErrors[keyof CreateMcpAuthConfigV1McpAuthConfigsPostErrors];
export type CreateMcpAuthConfigV1McpAuthConfigsPostResponses = {
    /**
     * Successful Response
     */
    201: McpAuthConfigResponse;
};
export type CreateMcpAuthConfigV1McpAuthConfigsPostResponse = CreateMcpAuthConfigV1McpAuthConfigsPostResponses[keyof CreateMcpAuthConfigV1McpAuthConfigsPostResponses];
export type DeleteMcpAuthConfigV1McpAuthConfigsConfigIdDeleteData = {
    body?: never;
    path: {
        /**
         * Config Id
         */
        config_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/mcp-auth-configs/{config_id}';
};
export type DeleteMcpAuthConfigV1McpAuthConfigsConfigIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteMcpAuthConfigV1McpAuthConfigsConfigIdDeleteError = DeleteMcpAuthConfigV1McpAuthConfigsConfigIdDeleteErrors[keyof DeleteMcpAuthConfigV1McpAuthConfigsConfigIdDeleteErrors];
export type DeleteMcpAuthConfigV1McpAuthConfigsConfigIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeleteMcpAuthConfigV1McpAuthConfigsConfigIdDeleteResponse = DeleteMcpAuthConfigV1McpAuthConfigsConfigIdDeleteResponses[keyof DeleteMcpAuthConfigV1McpAuthConfigsConfigIdDeleteResponses];
export type GetMcpAuthConfigV1McpAuthConfigsConfigIdGetData = {
    body?: never;
    path: {
        /**
         * Config Id
         */
        config_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/mcp-auth-configs/{config_id}';
};
export type GetMcpAuthConfigV1McpAuthConfigsConfigIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetMcpAuthConfigV1McpAuthConfigsConfigIdGetError = GetMcpAuthConfigV1McpAuthConfigsConfigIdGetErrors[keyof GetMcpAuthConfigV1McpAuthConfigsConfigIdGetErrors];
export type GetMcpAuthConfigV1McpAuthConfigsConfigIdGetResponses = {
    /**
     * Successful Response
     */
    200: McpAuthConfigResponse;
};
export type GetMcpAuthConfigV1McpAuthConfigsConfigIdGetResponse = GetMcpAuthConfigV1McpAuthConfigsConfigIdGetResponses[keyof GetMcpAuthConfigV1McpAuthConfigsConfigIdGetResponses];
export type UpdateMcpAuthConfigV1McpAuthConfigsConfigIdPutData = {
    body: McpAuthConfigUpdateRequest;
    path: {
        /**
         * Config Id
         */
        config_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/mcp-auth-configs/{config_id}';
};
export type UpdateMcpAuthConfigV1McpAuthConfigsConfigIdPutErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateMcpAuthConfigV1McpAuthConfigsConfigIdPutError = UpdateMcpAuthConfigV1McpAuthConfigsConfigIdPutErrors[keyof UpdateMcpAuthConfigV1McpAuthConfigsConfigIdPutErrors];
export type UpdateMcpAuthConfigV1McpAuthConfigsConfigIdPutResponses = {
    /**
     * Successful Response
     */
    200: McpAuthConfigResponse;
};
export type UpdateMcpAuthConfigV1McpAuthConfigsConfigIdPutResponse = UpdateMcpAuthConfigV1McpAuthConfigsConfigIdPutResponses[keyof UpdateMcpAuthConfigV1McpAuthConfigsConfigIdPutResponses];
export type CreateOauthLinkV1McpOauthLinksPostData = {
    body: OAuthLinkCreateRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/mcp-oauth-links/';
};
export type CreateOauthLinkV1McpOauthLinksPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateOauthLinkV1McpOauthLinksPostError = CreateOauthLinkV1McpOauthLinksPostErrors[keyof CreateOauthLinkV1McpOauthLinksPostErrors];
export type CreateOauthLinkV1McpOauthLinksPostResponses = {
    /**
     * Successful Response
     */
    201: OAuthLinkResponse;
};
export type CreateOauthLinkV1McpOauthLinksPostResponse = CreateOauthLinkV1McpOauthLinksPostResponses[keyof CreateOauthLinkV1McpOauthLinksPostResponses];
export type RevokeOauthLinkV1McpOauthLinksLinkIdDeleteData = {
    body?: never;
    path: {
        /**
         * Link Id
         */
        link_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/mcp-oauth-links/{link_id}';
};
export type RevokeOauthLinkV1McpOauthLinksLinkIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RevokeOauthLinkV1McpOauthLinksLinkIdDeleteError = RevokeOauthLinkV1McpOauthLinksLinkIdDeleteErrors[keyof RevokeOauthLinkV1McpOauthLinksLinkIdDeleteErrors];
export type RevokeOauthLinkV1McpOauthLinksLinkIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type RevokeOauthLinkV1McpOauthLinksLinkIdDeleteResponse = RevokeOauthLinkV1McpOauthLinksLinkIdDeleteResponses[keyof RevokeOauthLinkV1McpOauthLinksLinkIdDeleteResponses];
export type GetOauthLinkV1McpOauthLinksLinkIdGetData = {
    body?: never;
    path: {
        /**
         * Link Id
         */
        link_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/mcp-oauth-links/{link_id}';
};
export type GetOauthLinkV1McpOauthLinksLinkIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetOauthLinkV1McpOauthLinksLinkIdGetError = GetOauthLinkV1McpOauthLinksLinkIdGetErrors[keyof GetOauthLinkV1McpOauthLinksLinkIdGetErrors];
export type GetOauthLinkV1McpOauthLinksLinkIdGetResponses = {
    /**
     * Successful Response
     */
    200: OAuthLinkResponse;
};
export type GetOauthLinkV1McpOauthLinksLinkIdGetResponse = GetOauthLinkV1McpOauthLinksLinkIdGetResponses[keyof GetOauthLinkV1McpOauthLinksLinkIdGetResponses];
export type ListMcpServersV1McpServersGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Status
         */
        status?: string | null;
        /**
         * Is Public
         */
        is_public?: boolean | null;
        /**
         * Tag
         */
        tag?: string | null;
        /**
         * Ids
         *
         * Return exactly these specs, workspace or catalog, e.g. the specs of the instances a page shows. At most 100 per request.
         */
        ids?: Array<string> | null;
        /**
         * Page
         */
        page?: number;
        /**
         * Page Size
         */
        page_size?: number;
        /**
         * Search
         */
        search?: string | null;
    };
    url: '/v1/workspaces/{workspace}/mcp-servers/';
};
export type ListMcpServersV1McpServersGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListMcpServersV1McpServersGetError = ListMcpServersV1McpServersGetErrors[keyof ListMcpServersV1McpServersGetErrors];
export type ListMcpServersV1McpServersGetResponses = {
    /**
     * Successful Response
     */
    200: PaginatedResponseMcpServerResponse;
};
export type ListMcpServersV1McpServersGetResponse = ListMcpServersV1McpServersGetResponses[keyof ListMcpServersV1McpServersGetResponses];
export type CreateMcpServerV1McpServersPostData = {
    body: McpServerCreate;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/mcp-servers/';
};
export type CreateMcpServerV1McpServersPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateMcpServerV1McpServersPostError = CreateMcpServerV1McpServersPostErrors[keyof CreateMcpServerV1McpServersPostErrors];
export type CreateMcpServerV1McpServersPostResponses = {
    /**
     * Successful Response
     */
    200: McpServerResponse;
};
export type CreateMcpServerV1McpServersPostResponse = CreateMcpServerV1McpServersPostResponses[keyof CreateMcpServerV1McpServersPostResponses];
export type DeleteMcpServerV1McpServersServerIdDeleteData = {
    body?: never;
    path: {
        /**
         * Server Id
         */
        server_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/mcp-servers/{server_id}';
};
export type DeleteMcpServerV1McpServersServerIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteMcpServerV1McpServersServerIdDeleteError = DeleteMcpServerV1McpServersServerIdDeleteErrors[keyof DeleteMcpServerV1McpServersServerIdDeleteErrors];
export type DeleteMcpServerV1McpServersServerIdDeleteResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type GetMcpServerV1McpServersServerIdGetData = {
    body?: never;
    path: {
        /**
         * Server Id
         */
        server_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/mcp-servers/{server_id}';
};
export type GetMcpServerV1McpServersServerIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetMcpServerV1McpServersServerIdGetError = GetMcpServerV1McpServersServerIdGetErrors[keyof GetMcpServerV1McpServersServerIdGetErrors];
export type GetMcpServerV1McpServersServerIdGetResponses = {
    /**
     * Successful Response
     */
    200: McpServerResponse;
};
export type GetMcpServerV1McpServersServerIdGetResponse = GetMcpServerV1McpServersServerIdGetResponses[keyof GetMcpServerV1McpServersServerIdGetResponses];
export type UpdateMcpServerV1McpServersServerIdPatchData = {
    body: McpServerUpdate;
    path: {
        /**
         * Server Id
         */
        server_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/mcp-servers/{server_id}';
};
export type UpdateMcpServerV1McpServersServerIdPatchErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateMcpServerV1McpServersServerIdPatchError = UpdateMcpServerV1McpServersServerIdPatchErrors[keyof UpdateMcpServerV1McpServersServerIdPatchErrors];
export type UpdateMcpServerV1McpServersServerIdPatchResponses = {
    /**
     * Successful Response
     */
    200: McpServerResponse;
};
export type UpdateMcpServerV1McpServersServerIdPatchResponse = UpdateMcpServerV1McpServersServerIdPatchResponses[keyof UpdateMcpServerV1McpServersServerIdPatchResponses];
export type DeployMcpServerV1McpServersServerIdDeployPostData = {
    body?: never;
    path: {
        /**
         * Server Id
         */
        server_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/mcp-servers/{server_id}/deploy';
};
export type DeployMcpServerV1McpServersServerIdDeployPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeployMcpServerV1McpServersServerIdDeployPostError = DeployMcpServerV1McpServersServerIdDeployPostErrors[keyof DeployMcpServerV1McpServersServerIdDeployPostErrors];
export type DeployMcpServerV1McpServersServerIdDeployPostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type ListMembersV1MembersGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/members';
};
export type ListMembersV1MembersGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListMembersV1MembersGetError = ListMembersV1MembersGetErrors[keyof ListMembersV1MembersGetErrors];
export type ListMembersV1MembersGetResponses = {
    /**
     * Response List Members V1 Members Get
     *
     * Successful Response
     */
    200: Array<MemberResponse>;
};
export type ListMembersV1MembersGetResponse = ListMembersV1MembersGetResponses[keyof ListMembersV1MembersGetResponses];
export type RemoveMemberV1MembersUserIdDeleteData = {
    body?: never;
    path: {
        /**
         * User Id
         */
        user_id: string;
    };
    query: {
        /**
         * Work
         *
         * What becomes of everything the member owns in this workspace. keep: their triggers keep firing, their stream sources keep running, the agents they lent their personal connections to keep using them, and their runs go on. stop: their triggers are switched off and wait for a new owner, their stream sources stop, those loans are withdrawn and their unfinished runs are cancelled. Nothing is deleted.
         */
        work: 'keep' | 'stop';
    };
    url: '/v1/workspaces/{workspace}/members/{user_id}';
};
export type RemoveMemberV1MembersUserIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RemoveMemberV1MembersUserIdDeleteError = RemoveMemberV1MembersUserIdDeleteErrors[keyof RemoveMemberV1MembersUserIdDeleteErrors];
export type RemoveMemberV1MembersUserIdDeleteResponses = {
    /**
     * Membership ended; graph access is still being revoked
     */
    202: MemberRemovalPendingResponse;
    /**
     * Successful Response
     */
    204: void;
};
export type RemoveMemberV1MembersUserIdDeleteResponse = RemoveMemberV1MembersUserIdDeleteResponses[keyof RemoveMemberV1MembersUserIdDeleteResponses];
export type MemberWorkV1MembersUserIdWorkGetData = {
    body?: never;
    path: {
        /**
         * User Id
         */
        user_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/members/{user_id}/work';
};
export type MemberWorkV1MembersUserIdWorkGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type MemberWorkV1MembersUserIdWorkGetError = MemberWorkV1MembersUserIdWorkGetErrors[keyof MemberWorkV1MembersUserIdWorkGetErrors];
export type MemberWorkV1MembersUserIdWorkGetResponses = {
    /**
     * Successful Response
     */
    200: MemberWorkResponse;
};
export type MemberWorkV1MembersUserIdWorkGetResponse = MemberWorkV1MembersUserIdWorkGetResponses[keyof MemberWorkV1MembersUserIdWorkGetResponses];
export type ListModelInstancesV1ModelInstancesGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Provider Config Id
         */
        provider_config_id?: string | null;
        /**
         * Model Spec Id
         */
        model_spec_id?: string | null;
        /**
         * Is Active
         */
        is_active?: boolean | null;
        /**
         * Kind
         */
        kind?: ModelKind | null;
    };
    url: '/v1/workspaces/{workspace}/model-instances/';
};
export type ListModelInstancesV1ModelInstancesGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListModelInstancesV1ModelInstancesGetError = ListModelInstancesV1ModelInstancesGetErrors[keyof ListModelInstancesV1ModelInstancesGetErrors];
export type ListModelInstancesV1ModelInstancesGetResponses = {
    /**
     * Response List Model Instances V1 Model Instances  Get
     *
     * Successful Response
     */
    200: Array<ModelInstanceResponse>;
};
export type ListModelInstancesV1ModelInstancesGetResponse = ListModelInstancesV1ModelInstancesGetResponses[keyof ListModelInstancesV1ModelInstancesGetResponses];
export type CreateModelInstanceV1ModelInstancesPostData = {
    body: ModelInstanceCreate;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/model-instances/';
};
export type CreateModelInstanceV1ModelInstancesPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateModelInstanceV1ModelInstancesPostError = CreateModelInstanceV1ModelInstancesPostErrors[keyof CreateModelInstanceV1ModelInstancesPostErrors];
export type CreateModelInstanceV1ModelInstancesPostResponses = {
    /**
     * Successful Response
     */
    200: ModelInstanceResponse;
};
export type CreateModelInstanceV1ModelInstancesPostResponse = CreateModelInstanceV1ModelInstancesPostResponses[keyof CreateModelInstanceV1ModelInstancesPostResponses];
export type CreateModelInstancesBulkV1ModelInstancesBulkPostData = {
    body: ModelInstanceBulkCreateRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/model-instances/bulk';
};
export type CreateModelInstancesBulkV1ModelInstancesBulkPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateModelInstancesBulkV1ModelInstancesBulkPostError = CreateModelInstancesBulkV1ModelInstancesBulkPostErrors[keyof CreateModelInstancesBulkV1ModelInstancesBulkPostErrors];
export type CreateModelInstancesBulkV1ModelInstancesBulkPostResponses = {
    /**
     * Successful Response
     */
    200: ModelInstanceBulkCreateResponse;
};
export type CreateModelInstancesBulkV1ModelInstancesBulkPostResponse = CreateModelInstancesBulkV1ModelInstancesBulkPostResponses[keyof CreateModelInstancesBulkV1ModelInstancesBulkPostResponses];
export type ValidateModelInstanceV1ModelInstancesTestPostData = {
    body: ModelInstanceTestRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/model-instances/test';
};
export type ValidateModelInstanceV1ModelInstancesTestPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ValidateModelInstanceV1ModelInstancesTestPostError = ValidateModelInstanceV1ModelInstancesTestPostErrors[keyof ValidateModelInstanceV1ModelInstancesTestPostErrors];
export type ValidateModelInstanceV1ModelInstancesTestPostResponses = {
    /**
     * Successful Response
     */
    200: ModelInstanceTestResponse;
};
export type ValidateModelInstanceV1ModelInstancesTestPostResponse = ValidateModelInstanceV1ModelInstancesTestPostResponses[keyof ValidateModelInstanceV1ModelInstancesTestPostResponses];
export type DeleteModelInstanceV1ModelInstancesInstanceIdDeleteData = {
    body?: never;
    path: {
        /**
         * Instance Id
         */
        instance_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/model-instances/{instance_id}';
};
export type DeleteModelInstanceV1ModelInstancesInstanceIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteModelInstanceV1ModelInstancesInstanceIdDeleteError = DeleteModelInstanceV1ModelInstancesInstanceIdDeleteErrors[keyof DeleteModelInstanceV1ModelInstancesInstanceIdDeleteErrors];
export type DeleteModelInstanceV1ModelInstancesInstanceIdDeleteResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type GetModelInstanceV1ModelInstancesInstanceIdGetData = {
    body?: never;
    path: {
        /**
         * Instance Id
         */
        instance_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/model-instances/{instance_id}';
};
export type GetModelInstanceV1ModelInstancesInstanceIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetModelInstanceV1ModelInstancesInstanceIdGetError = GetModelInstanceV1ModelInstancesInstanceIdGetErrors[keyof GetModelInstanceV1ModelInstancesInstanceIdGetErrors];
export type GetModelInstanceV1ModelInstancesInstanceIdGetResponses = {
    /**
     * Successful Response
     */
    200: ModelInstanceResponse;
};
export type GetModelInstanceV1ModelInstancesInstanceIdGetResponse = GetModelInstanceV1ModelInstancesInstanceIdGetResponses[keyof GetModelInstanceV1ModelInstancesInstanceIdGetResponses];
export type ListModelSpecsV1ModelSpecsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Provider Spec Id
         */
        provider_spec_id?: string | null;
        /**
         * Is Active
         */
        is_active?: boolean | null;
        /**
         * Kind
         */
        kind?: ModelKind | null;
    };
    url: '/v1/workspaces/{workspace}/model-specs/';
};
export type ListModelSpecsV1ModelSpecsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListModelSpecsV1ModelSpecsGetError = ListModelSpecsV1ModelSpecsGetErrors[keyof ListModelSpecsV1ModelSpecsGetErrors];
export type ListModelSpecsV1ModelSpecsGetResponses = {
    /**
     * Response List Model Specs V1 Model Specs  Get
     *
     * Successful Response
     */
    200: Array<AgentareaApiApiV1ModelSpecsModelSpecResponse>;
};
export type ListModelSpecsV1ModelSpecsGetResponse = ListModelSpecsV1ModelSpecsGetResponses[keyof ListModelSpecsV1ModelSpecsGetResponses];
export type CreateModelSpecV1ModelSpecsPostData = {
    body: ModelSpecCreate;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/model-specs/';
};
export type CreateModelSpecV1ModelSpecsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateModelSpecV1ModelSpecsPostError = CreateModelSpecV1ModelSpecsPostErrors[keyof CreateModelSpecV1ModelSpecsPostErrors];
export type CreateModelSpecV1ModelSpecsPostResponses = {
    /**
     * Successful Response
     */
    200: AgentareaApiApiV1ModelSpecsModelSpecResponse;
};
export type CreateModelSpecV1ModelSpecsPostResponse = CreateModelSpecV1ModelSpecsPostResponses[keyof CreateModelSpecV1ModelSpecsPostResponses];
export type ListModelSpecsByProviderV1ModelSpecsByProviderProviderSpecIdGetData = {
    body?: never;
    path: {
        /**
         * Provider Spec Id
         */
        provider_spec_id: string;
    };
    query?: {
        /**
         * Is Active
         */
        is_active?: boolean | null;
    };
    url: '/v1/workspaces/{workspace}/model-specs/by-provider/{provider_spec_id}';
};
export type ListModelSpecsByProviderV1ModelSpecsByProviderProviderSpecIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListModelSpecsByProviderV1ModelSpecsByProviderProviderSpecIdGetError = ListModelSpecsByProviderV1ModelSpecsByProviderProviderSpecIdGetErrors[keyof ListModelSpecsByProviderV1ModelSpecsByProviderProviderSpecIdGetErrors];
export type ListModelSpecsByProviderV1ModelSpecsByProviderProviderSpecIdGetResponses = {
    /**
     * Response List Model Specs By Provider V1 Model Specs By Provider  Provider Spec Id  Get
     *
     * Successful Response
     */
    200: Array<AgentareaApiApiV1ModelSpecsModelSpecResponse>;
};
export type ListModelSpecsByProviderV1ModelSpecsByProviderProviderSpecIdGetResponse = ListModelSpecsByProviderV1ModelSpecsByProviderProviderSpecIdGetResponses[keyof ListModelSpecsByProviderV1ModelSpecsByProviderProviderSpecIdGetResponses];
export type GetModelSpecByProviderAndNameV1ModelSpecsByProviderProviderSpecIdModelNameGetData = {
    body?: never;
    path: {
        /**
         * Provider Spec Id
         */
        provider_spec_id: string;
        /**
         * Model Name
         */
        model_name: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/model-specs/by-provider/{provider_spec_id}/{model_name}';
};
export type GetModelSpecByProviderAndNameV1ModelSpecsByProviderProviderSpecIdModelNameGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetModelSpecByProviderAndNameV1ModelSpecsByProviderProviderSpecIdModelNameGetError = GetModelSpecByProviderAndNameV1ModelSpecsByProviderProviderSpecIdModelNameGetErrors[keyof GetModelSpecByProviderAndNameV1ModelSpecsByProviderProviderSpecIdModelNameGetErrors];
export type GetModelSpecByProviderAndNameV1ModelSpecsByProviderProviderSpecIdModelNameGetResponses = {
    /**
     * Successful Response
     */
    200: AgentareaApiApiV1ModelSpecsModelSpecResponse;
};
export type GetModelSpecByProviderAndNameV1ModelSpecsByProviderProviderSpecIdModelNameGetResponse = GetModelSpecByProviderAndNameV1ModelSpecsByProviderProviderSpecIdModelNameGetResponses[keyof GetModelSpecByProviderAndNameV1ModelSpecsByProviderProviderSpecIdModelNameGetResponses];
export type UpsertModelSpecV1ModelSpecsUpsertPostData = {
    body: ModelSpecCreate;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/model-specs/upsert';
};
export type UpsertModelSpecV1ModelSpecsUpsertPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpsertModelSpecV1ModelSpecsUpsertPostError = UpsertModelSpecV1ModelSpecsUpsertPostErrors[keyof UpsertModelSpecV1ModelSpecsUpsertPostErrors];
export type UpsertModelSpecV1ModelSpecsUpsertPostResponses = {
    /**
     * Successful Response
     */
    200: AgentareaApiApiV1ModelSpecsModelSpecResponse;
};
export type UpsertModelSpecV1ModelSpecsUpsertPostResponse = UpsertModelSpecV1ModelSpecsUpsertPostResponses[keyof UpsertModelSpecV1ModelSpecsUpsertPostResponses];
export type DeleteModelSpecV1ModelSpecsModelSpecIdDeleteData = {
    body?: never;
    path: {
        /**
         * Model Spec Id
         */
        model_spec_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/model-specs/{model_spec_id}';
};
export type DeleteModelSpecV1ModelSpecsModelSpecIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteModelSpecV1ModelSpecsModelSpecIdDeleteError = DeleteModelSpecV1ModelSpecsModelSpecIdDeleteErrors[keyof DeleteModelSpecV1ModelSpecsModelSpecIdDeleteErrors];
export type DeleteModelSpecV1ModelSpecsModelSpecIdDeleteResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type GetModelSpecV1ModelSpecsModelSpecIdGetData = {
    body?: never;
    path: {
        /**
         * Model Spec Id
         */
        model_spec_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/model-specs/{model_spec_id}';
};
export type GetModelSpecV1ModelSpecsModelSpecIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetModelSpecV1ModelSpecsModelSpecIdGetError = GetModelSpecV1ModelSpecsModelSpecIdGetErrors[keyof GetModelSpecV1ModelSpecsModelSpecIdGetErrors];
export type GetModelSpecV1ModelSpecsModelSpecIdGetResponses = {
    /**
     * Successful Response
     */
    200: AgentareaApiApiV1ModelSpecsModelSpecResponse;
};
export type GetModelSpecV1ModelSpecsModelSpecIdGetResponse = GetModelSpecV1ModelSpecsModelSpecIdGetResponses[keyof GetModelSpecV1ModelSpecsModelSpecIdGetResponses];
export type UpdateModelSpecV1ModelSpecsModelSpecIdPatchData = {
    body: ModelSpecUpdate;
    path: {
        /**
         * Model Spec Id
         */
        model_spec_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/model-specs/{model_spec_id}';
};
export type UpdateModelSpecV1ModelSpecsModelSpecIdPatchErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateModelSpecV1ModelSpecsModelSpecIdPatchError = UpdateModelSpecV1ModelSpecsModelSpecIdPatchErrors[keyof UpdateModelSpecV1ModelSpecsModelSpecIdPatchErrors];
export type UpdateModelSpecV1ModelSpecsModelSpecIdPatchResponses = {
    /**
     * Successful Response
     */
    200: AgentareaApiApiV1ModelSpecsModelSpecResponse;
};
export type UpdateModelSpecV1ModelSpecsModelSpecIdPatchResponse = UpdateModelSpecV1ModelSpecsModelSpecIdPatchResponses[keyof UpdateModelSpecV1ModelSpecsModelSpecIdPatchResponses];
export type GetNetworkPeopleAccessV1NetworkPeopleAccessGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/network/people-access';
};
export type GetNetworkPeopleAccessV1NetworkPeopleAccessGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetNetworkPeopleAccessV1NetworkPeopleAccessGetError = GetNetworkPeopleAccessV1NetworkPeopleAccessGetErrors[keyof GetNetworkPeopleAccessV1NetworkPeopleAccessGetErrors];
export type GetNetworkPeopleAccessV1NetworkPeopleAccessGetResponses = {
    /**
     * Successful Response
     */
    200: NetworkPeopleAccessResponse;
};
export type GetNetworkPeopleAccessV1NetworkPeopleAccessGetResponse = GetNetworkPeopleAccessV1NetworkPeopleAccessGetResponses[keyof GetNetworkPeopleAccessV1NetworkPeopleAccessGetResponses];
export type GetNetworkTopologyV1NetworkTopologyGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/network/topology';
};
export type GetNetworkTopologyV1NetworkTopologyGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetNetworkTopologyV1NetworkTopologyGetError = GetNetworkTopologyV1NetworkTopologyGetErrors[keyof GetNetworkTopologyV1NetworkTopologyGetErrors];
export type GetNetworkTopologyV1NetworkTopologyGetResponses = {
    /**
     * Successful Response
     */
    200: NetworkTopologyResponse;
};
export type GetNetworkTopologyV1NetworkTopologyGetResponse = GetNetworkTopologyV1NetworkTopologyGetResponses[keyof GetNetworkTopologyV1NetworkTopologyGetResponses];
export type OauthAuthorizeV1OauthAuthorizePostData = {
    body: OAuthAuthorizeRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/oauth/authorize';
};
export type OauthAuthorizeV1OauthAuthorizePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type OauthAuthorizeV1OauthAuthorizePostError = OauthAuthorizeV1OauthAuthorizePostErrors[keyof OauthAuthorizeV1OauthAuthorizePostErrors];
export type OauthAuthorizeV1OauthAuthorizePostResponses = {
    /**
     * Successful Response
     */
    200: OAuthAuthorizeResponse;
};
export type OauthAuthorizeV1OauthAuthorizePostResponse = OauthAuthorizeV1OauthAuthorizePostResponses[keyof OauthAuthorizeV1OauthAuthorizePostResponses];
export type OauthPreflightV1OauthPreflightGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Instance Id
         *
         * MCP instance to inspect
         */
        instance_id?: string | null;
        /**
         * Server Id
         *
         * Catalog MCP spec to inspect before any instance exists
         */
        server_id?: string | null;
        /**
         * Catalog Item Id
         *
         * Catalog API to inspect before connecting it
         */
        catalog_item_id?: string | null;
        /**
         * Openapi Connection Id
         *
         * API connection made from the catalog, to sign in again
         */
        openapi_connection_id?: string | null;
    };
    url: '/v1/workspaces/{workspace}/oauth/preflight';
};
export type OauthPreflightV1OauthPreflightGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type OauthPreflightV1OauthPreflightGetError = OauthPreflightV1OauthPreflightGetErrors[keyof OauthPreflightV1OauthPreflightGetErrors];
export type OauthPreflightV1OauthPreflightGetResponses = {
    /**
     * Successful Response
     */
    200: OAuthPreflightResponse;
};
export type OauthPreflightV1OauthPreflightGetResponse = OauthPreflightV1OauthPreflightGetResponses[keyof OauthPreflightV1OauthPreflightGetResponses];
export type OauthInstallationsV1OauthInstallationsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Instance Id
         *
         * MCP instance whose sign-in to use
         */
        instance_id?: string | null;
        /**
         * Openapi Connection Id
         *
         * API connection whose sign-in to use
         */
        openapi_connection_id?: string | null;
    };
    url: '/v1/workspaces/{workspace}/oauth/installations';
};
export type OauthInstallationsV1OauthInstallationsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type OauthInstallationsV1OauthInstallationsGetError = OauthInstallationsV1OauthInstallationsGetErrors[keyof OauthInstallationsV1OauthInstallationsGetErrors];
export type OauthInstallationsV1OauthInstallationsGetResponses = {
    /**
     * Successful Response
     */
    200: OAuthInstallationsResponse;
};
export type OauthInstallationsV1OauthInstallationsGetResponse = OauthInstallationsV1OauthInstallationsGetResponses[keyof OauthInstallationsV1OauthInstallationsGetResponses];
export type OauthInstallationRepositoriesV1OauthInstallationsInstallationIdRepositoriesGetData = {
    body?: never;
    path: {
        /**
         * Installation Id
         */
        installation_id: number;
    };
    query?: {
        /**
         * Instance Id
         *
         * MCP instance whose sign-in to use
         */
        instance_id?: string | null;
        /**
         * Openapi Connection Id
         *
         * API connection whose sign-in to use
         */
        openapi_connection_id?: string | null;
    };
    url: '/v1/workspaces/{workspace}/oauth/installations/{installation_id}/repositories';
};
export type OauthInstallationRepositoriesV1OauthInstallationsInstallationIdRepositoriesGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type OauthInstallationRepositoriesV1OauthInstallationsInstallationIdRepositoriesGetError = OauthInstallationRepositoriesV1OauthInstallationsInstallationIdRepositoriesGetErrors[keyof OauthInstallationRepositoriesV1OauthInstallationsInstallationIdRepositoriesGetErrors];
export type OauthInstallationRepositoriesV1OauthInstallationsInstallationIdRepositoriesGetResponses = {
    /**
     * Successful Response
     */
    200: OAuthInstallationRepositoriesResponse;
};
export type OauthInstallationRepositoriesV1OauthInstallationsInstallationIdRepositoriesGetResponse = OauthInstallationRepositoriesV1OauthInstallationsInstallationIdRepositoriesGetResponses[keyof OauthInstallationRepositoriesV1OauthInstallationsInstallationIdRepositoriesGetResponses];
export type OauthBindInstallationV1OauthInstallationPutData = {
    body: OAuthInstallationBindingRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/oauth/installation';
};
export type OauthBindInstallationV1OauthInstallationPutErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type OauthBindInstallationV1OauthInstallationPutError = OauthBindInstallationV1OauthInstallationPutErrors[keyof OauthBindInstallationV1OauthInstallationPutErrors];
export type OauthBindInstallationV1OauthInstallationPutResponses = {
    /**
     * Successful Response
     */
    200: OAuthInstallationBindingResponse;
};
export type OauthBindInstallationV1OauthInstallationPutResponse = OauthBindInstallationV1OauthInstallationPutResponses[keyof OauthBindInstallationV1OauthInstallationPutResponses];
export type ListPolicyRulesV1PoliciesGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Subject Type
         */
        subject_type?: PolicySubjectType | null;
        /**
         * Subject Id
         */
        subject_id?: string | null;
        /**
         * Effect
         */
        effect?: PolicyEffect | null;
        /**
         * Target
         */
        target?: string | null;
        /**
         * Enabled
         */
        enabled?: boolean | null;
    };
    url: '/v1/workspaces/{workspace}/policies';
};
export type ListPolicyRulesV1PoliciesGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListPolicyRulesV1PoliciesGetError = ListPolicyRulesV1PoliciesGetErrors[keyof ListPolicyRulesV1PoliciesGetErrors];
export type ListPolicyRulesV1PoliciesGetResponses = {
    /**
     * Response List Policy Rules V1 Policies Get
     *
     * Successful Response
     */
    200: Array<PolicyRuleResponse>;
};
export type ListPolicyRulesV1PoliciesGetResponse = ListPolicyRulesV1PoliciesGetResponses[keyof ListPolicyRulesV1PoliciesGetResponses];
export type CreatePolicyRuleV1PoliciesPostData = {
    body: PolicyRuleCreateRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/policies';
};
export type CreatePolicyRuleV1PoliciesPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreatePolicyRuleV1PoliciesPostError = CreatePolicyRuleV1PoliciesPostErrors[keyof CreatePolicyRuleV1PoliciesPostErrors];
export type CreatePolicyRuleV1PoliciesPostResponses = {
    /**
     * Successful Response
     */
    201: PolicyRuleResponse;
};
export type CreatePolicyRuleV1PoliciesPostResponse = CreatePolicyRuleV1PoliciesPostResponses[keyof CreatePolicyRuleV1PoliciesPostResponses];
export type DeletePolicyRuleV1PoliciesRuleIdDeleteData = {
    body?: never;
    path: {
        /**
         * Rule Id
         */
        rule_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/policies/{rule_id}';
};
export type DeletePolicyRuleV1PoliciesRuleIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeletePolicyRuleV1PoliciesRuleIdDeleteError = DeletePolicyRuleV1PoliciesRuleIdDeleteErrors[keyof DeletePolicyRuleV1PoliciesRuleIdDeleteErrors];
export type DeletePolicyRuleV1PoliciesRuleIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeletePolicyRuleV1PoliciesRuleIdDeleteResponse = DeletePolicyRuleV1PoliciesRuleIdDeleteResponses[keyof DeletePolicyRuleV1PoliciesRuleIdDeleteResponses];
export type GetPolicyRuleV1PoliciesRuleIdGetData = {
    body?: never;
    path: {
        /**
         * Rule Id
         */
        rule_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/policies/{rule_id}';
};
export type GetPolicyRuleV1PoliciesRuleIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetPolicyRuleV1PoliciesRuleIdGetError = GetPolicyRuleV1PoliciesRuleIdGetErrors[keyof GetPolicyRuleV1PoliciesRuleIdGetErrors];
export type GetPolicyRuleV1PoliciesRuleIdGetResponses = {
    /**
     * Successful Response
     */
    200: PolicyRuleResponse;
};
export type GetPolicyRuleV1PoliciesRuleIdGetResponse = GetPolicyRuleV1PoliciesRuleIdGetResponses[keyof GetPolicyRuleV1PoliciesRuleIdGetResponses];
export type UpdatePolicyRuleV1PoliciesRuleIdPatchData = {
    body: PolicyRuleUpdateRequest;
    path: {
        /**
         * Rule Id
         */
        rule_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/policies/{rule_id}';
};
export type UpdatePolicyRuleV1PoliciesRuleIdPatchErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdatePolicyRuleV1PoliciesRuleIdPatchError = UpdatePolicyRuleV1PoliciesRuleIdPatchErrors[keyof UpdatePolicyRuleV1PoliciesRuleIdPatchErrors];
export type UpdatePolicyRuleV1PoliciesRuleIdPatchResponses = {
    /**
     * Successful Response
     */
    200: PolicyRuleResponse;
};
export type UpdatePolicyRuleV1PoliciesRuleIdPatchResponse = UpdatePolicyRuleV1PoliciesRuleIdPatchResponses[keyof UpdatePolicyRuleV1PoliciesRuleIdPatchResponses];
export type ResolvePrincipalsV1PrincipalsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Ids
         *
         * Principal ids to resolve
         */
        ids?: Array<string>;
    };
    url: '/v1/workspaces/{workspace}/principals';
};
export type ResolvePrincipalsV1PrincipalsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ResolvePrincipalsV1PrincipalsGetError = ResolvePrincipalsV1PrincipalsGetErrors[keyof ResolvePrincipalsV1PrincipalsGetErrors];
export type ResolvePrincipalsV1PrincipalsGetResponses = {
    /**
     * Response Resolve Principals V1 Principals Get
     *
     * Successful Response
     */
    200: Array<PrincipalResponse>;
};
export type ResolvePrincipalsV1PrincipalsGetResponse = ResolvePrincipalsV1PrincipalsGetResponses[keyof ResolvePrincipalsV1PrincipalsGetResponses];
export type ListProjectsV1ProjectsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Limit
         */
        limit?: number;
        /**
         * Offset
         */
        offset?: number;
    };
    url: '/v1/workspaces/{workspace}/projects/';
};
export type ListProjectsV1ProjectsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListProjectsV1ProjectsGetError = ListProjectsV1ProjectsGetErrors[keyof ListProjectsV1ProjectsGetErrors];
export type ListProjectsV1ProjectsGetResponses = {
    /**
     * Response List Projects V1 Projects  Get
     *
     * Successful Response
     */
    200: Array<ProjectResponse>;
};
export type ListProjectsV1ProjectsGetResponse = ListProjectsV1ProjectsGetResponses[keyof ListProjectsV1ProjectsGetResponses];
export type CreateProjectV1ProjectsPostData = {
    body: ProjectCreate;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/';
};
export type CreateProjectV1ProjectsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateProjectV1ProjectsPostError = CreateProjectV1ProjectsPostErrors[keyof CreateProjectV1ProjectsPostErrors];
export type CreateProjectV1ProjectsPostResponses = {
    /**
     * Successful Response
     */
    201: ProjectResponse;
};
export type CreateProjectV1ProjectsPostResponse = CreateProjectV1ProjectsPostResponses[keyof CreateProjectV1ProjectsPostResponses];
export type DeleteProjectV1ProjectsProjectIdDeleteData = {
    body?: never;
    path: {
        /**
         * Project Id
         */
        project_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}';
};
export type DeleteProjectV1ProjectsProjectIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteProjectV1ProjectsProjectIdDeleteError = DeleteProjectV1ProjectsProjectIdDeleteErrors[keyof DeleteProjectV1ProjectsProjectIdDeleteErrors];
export type DeleteProjectV1ProjectsProjectIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeleteProjectV1ProjectsProjectIdDeleteResponse = DeleteProjectV1ProjectsProjectIdDeleteResponses[keyof DeleteProjectV1ProjectsProjectIdDeleteResponses];
export type GetProjectV1ProjectsProjectIdGetData = {
    body?: never;
    path: {
        /**
         * Project Id
         */
        project_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}';
};
export type GetProjectV1ProjectsProjectIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetProjectV1ProjectsProjectIdGetError = GetProjectV1ProjectsProjectIdGetErrors[keyof GetProjectV1ProjectsProjectIdGetErrors];
export type GetProjectV1ProjectsProjectIdGetResponses = {
    /**
     * Successful Response
     */
    200: ProjectResponse;
};
export type GetProjectV1ProjectsProjectIdGetResponse = GetProjectV1ProjectsProjectIdGetResponses[keyof GetProjectV1ProjectsProjectIdGetResponses];
export type UpdateProjectV1ProjectsProjectIdPatchData = {
    body: ProjectUpdate;
    path: {
        /**
         * Project Id
         */
        project_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}';
};
export type UpdateProjectV1ProjectsProjectIdPatchErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateProjectV1ProjectsProjectIdPatchError = UpdateProjectV1ProjectsProjectIdPatchErrors[keyof UpdateProjectV1ProjectsProjectIdPatchErrors];
export type UpdateProjectV1ProjectsProjectIdPatchResponses = {
    /**
     * Successful Response
     */
    200: ProjectResponse;
};
export type UpdateProjectV1ProjectsProjectIdPatchResponse = UpdateProjectV1ProjectsProjectIdPatchResponses[keyof UpdateProjectV1ProjectsProjectIdPatchResponses];
export type AddAgentToProjectV1ProjectsProjectIdAgentsPostData = {
    body: AssociationBody;
    path: {
        /**
         * Project Id
         */
        project_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/agents';
};
export type AddAgentToProjectV1ProjectsProjectIdAgentsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type AddAgentToProjectV1ProjectsProjectIdAgentsPostError = AddAgentToProjectV1ProjectsProjectIdAgentsPostErrors[keyof AddAgentToProjectV1ProjectsProjectIdAgentsPostErrors];
export type AddAgentToProjectV1ProjectsProjectIdAgentsPostResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type AddAgentToProjectV1ProjectsProjectIdAgentsPostResponse = AddAgentToProjectV1ProjectsProjectIdAgentsPostResponses[keyof AddAgentToProjectV1ProjectsProjectIdAgentsPostResponses];
export type RemoveAgentFromProjectV1ProjectsProjectIdAgentsAgentIdDeleteData = {
    body?: never;
    path: {
        /**
         * Project Id
         */
        project_id: string;
        /**
         * Agent Id
         */
        agent_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/agents/{agent_id}';
};
export type RemoveAgentFromProjectV1ProjectsProjectIdAgentsAgentIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RemoveAgentFromProjectV1ProjectsProjectIdAgentsAgentIdDeleteError = RemoveAgentFromProjectV1ProjectsProjectIdAgentsAgentIdDeleteErrors[keyof RemoveAgentFromProjectV1ProjectsProjectIdAgentsAgentIdDeleteErrors];
export type RemoveAgentFromProjectV1ProjectsProjectIdAgentsAgentIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type RemoveAgentFromProjectV1ProjectsProjectIdAgentsAgentIdDeleteResponse = RemoveAgentFromProjectV1ProjectsProjectIdAgentsAgentIdDeleteResponses[keyof RemoveAgentFromProjectV1ProjectsProjectIdAgentsAgentIdDeleteResponses];
export type ListProjectFilesV1ProjectsProjectIdFilesGetData = {
    body?: never;
    path: {
        /**
         * Project Id
         */
        project_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/files';
};
export type ListProjectFilesV1ProjectsProjectIdFilesGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListProjectFilesV1ProjectsProjectIdFilesGetError = ListProjectFilesV1ProjectsProjectIdFilesGetErrors[keyof ListProjectFilesV1ProjectsProjectIdFilesGetErrors];
export type ListProjectFilesV1ProjectsProjectIdFilesGetResponses = {
    /**
     * Successful Response
     */
    200: ProjectFileListResponse;
};
export type ListProjectFilesV1ProjectsProjectIdFilesGetResponse = ListProjectFilesV1ProjectsProjectIdFilesGetResponses[keyof ListProjectFilesV1ProjectsProjectIdFilesGetResponses];
export type CreateProjectDirectoryV1ProjectsProjectIdFilesDirectoriesPostData = {
    body: CreateProjectDirectoryRequest;
    path: {
        /**
         * Project Id
         */
        project_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/files/directories';
};
export type CreateProjectDirectoryV1ProjectsProjectIdFilesDirectoriesPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateProjectDirectoryV1ProjectsProjectIdFilesDirectoriesPostError = CreateProjectDirectoryV1ProjectsProjectIdFilesDirectoriesPostErrors[keyof CreateProjectDirectoryV1ProjectsProjectIdFilesDirectoriesPostErrors];
export type CreateProjectDirectoryV1ProjectsProjectIdFilesDirectoriesPostResponses = {
    /**
     * Successful Response
     */
    201: ProjectDirectoryResponse;
};
export type CreateProjectDirectoryV1ProjectsProjectIdFilesDirectoriesPostResponse = CreateProjectDirectoryV1ProjectsProjectIdFilesDirectoriesPostResponses[keyof CreateProjectDirectoryV1ProjectsProjectIdFilesDirectoriesPostResponses];
export type StreamProjectFileV1ProjectsProjectIdFilesDownloadFilePathGetData = {
    body?: never;
    path: {
        /**
         * Project Id
         */
        project_id: string;
        /**
         * File Path
         */
        file_path: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/files/download/{file_path}';
};
export type StreamProjectFileV1ProjectsProjectIdFilesDownloadFilePathGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type StreamProjectFileV1ProjectsProjectIdFilesDownloadFilePathGetError = StreamProjectFileV1ProjectsProjectIdFilesDownloadFilePathGetErrors[keyof StreamProjectFileV1ProjectsProjectIdFilesDownloadFilePathGetErrors];
export type StreamProjectFileV1ProjectsProjectIdFilesDownloadFilePathGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type PlanProjectUploadsV1ProjectsProjectIdFilesUploadUrlsPostData = {
    body: UploadPlanRequest;
    path: {
        /**
         * Project Id
         */
        project_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/files/upload-urls';
};
export type PlanProjectUploadsV1ProjectsProjectIdFilesUploadUrlsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type PlanProjectUploadsV1ProjectsProjectIdFilesUploadUrlsPostError = PlanProjectUploadsV1ProjectsProjectIdFilesUploadUrlsPostErrors[keyof PlanProjectUploadsV1ProjectsProjectIdFilesUploadUrlsPostErrors];
export type PlanProjectUploadsV1ProjectsProjectIdFilesUploadUrlsPostResponses = {
    /**
     * Successful Response
     */
    200: UploadPlanResponse;
};
export type PlanProjectUploadsV1ProjectsProjectIdFilesUploadUrlsPostResponse = PlanProjectUploadsV1ProjectsProjectIdFilesUploadUrlsPostResponses[keyof PlanProjectUploadsV1ProjectsProjectIdFilesUploadUrlsPostResponses];
export type DeleteProjectFileV1ProjectsProjectIdFilesFilePathDeleteData = {
    body?: never;
    path: {
        /**
         * Project Id
         */
        project_id: string;
        /**
         * File Path
         */
        file_path: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/files/{file_path}';
};
export type DeleteProjectFileV1ProjectsProjectIdFilesFilePathDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteProjectFileV1ProjectsProjectIdFilesFilePathDeleteError = DeleteProjectFileV1ProjectsProjectIdFilesFilePathDeleteErrors[keyof DeleteProjectFileV1ProjectsProjectIdFilesFilePathDeleteErrors];
export type DeleteProjectFileV1ProjectsProjectIdFilesFilePathDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeleteProjectFileV1ProjectsProjectIdFilesFilePathDeleteResponse = DeleteProjectFileV1ProjectsProjectIdFilesFilePathDeleteResponses[keyof DeleteProjectFileV1ProjectsProjectIdFilesFilePathDeleteResponses];
export type DownloadProjectFileV1ProjectsProjectIdFilesFilePathGetData = {
    body?: never;
    path: {
        /**
         * Project Id
         */
        project_id: string;
        /**
         * File Path
         */
        file_path: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/files/{file_path}';
};
export type DownloadProjectFileV1ProjectsProjectIdFilesFilePathGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DownloadProjectFileV1ProjectsProjectIdFilesFilePathGetError = DownloadProjectFileV1ProjectsProjectIdFilesFilePathGetErrors[keyof DownloadProjectFileV1ProjectsProjectIdFilesFilePathGetErrors];
export type DownloadProjectFileV1ProjectsProjectIdFilesFilePathGetResponses = {
    /**
     * Successful Response
     */
    200: ProjectFileDownloadResponse;
};
export type DownloadProjectFileV1ProjectsProjectIdFilesFilePathGetResponse = DownloadProjectFileV1ProjectsProjectIdFilesFilePathGetResponses[keyof DownloadProjectFileV1ProjectsProjectIdFilesFilePathGetResponses];
export type UnshareConnectionFromProjectV1ProjectsProjectIdSharesConnectionsConnectionIdDeleteData = {
    body?: never;
    path: {
        /**
         * Project Id
         */
        project_id: string;
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/shares/connections/{connection_id}';
};
export type UnshareConnectionFromProjectV1ProjectsProjectIdSharesConnectionsConnectionIdDeleteErrors = {
    /**
     * The caller does not manage the folder, or may not share the connection
     */
    403: unknown;
    /**
     * Folder or MCP instance not found
     */
    404: unknown;
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UnshareConnectionFromProjectV1ProjectsProjectIdSharesConnectionsConnectionIdDeleteError = UnshareConnectionFromProjectV1ProjectsProjectIdSharesConnectionsConnectionIdDeleteErrors[keyof UnshareConnectionFromProjectV1ProjectsProjectIdSharesConnectionsConnectionIdDeleteErrors];
export type UnshareConnectionFromProjectV1ProjectsProjectIdSharesConnectionsConnectionIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type UnshareConnectionFromProjectV1ProjectsProjectIdSharesConnectionsConnectionIdDeleteResponse = UnshareConnectionFromProjectV1ProjectsProjectIdSharesConnectionsConnectionIdDeleteResponses[keyof UnshareConnectionFromProjectV1ProjectsProjectIdSharesConnectionsConnectionIdDeleteResponses];
export type ShareConnectionIntoProjectV1ProjectsProjectIdSharesConnectionsConnectionIdPutData = {
    body?: never;
    path: {
        /**
         * Project Id
         */
        project_id: string;
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/shares/connections/{connection_id}';
};
export type ShareConnectionIntoProjectV1ProjectsProjectIdSharesConnectionsConnectionIdPutErrors = {
    /**
     * The caller does not manage the folder, or may not share the connection
     */
    403: unknown;
    /**
     * Folder or MCP instance not found
     */
    404: unknown;
    /**
     * The MCP instance is not linked to the folder
     */
    409: unknown;
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ShareConnectionIntoProjectV1ProjectsProjectIdSharesConnectionsConnectionIdPutError = ShareConnectionIntoProjectV1ProjectsProjectIdSharesConnectionsConnectionIdPutErrors[keyof ShareConnectionIntoProjectV1ProjectsProjectIdSharesConnectionsConnectionIdPutErrors];
export type ShareConnectionIntoProjectV1ProjectsProjectIdSharesConnectionsConnectionIdPutResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type ShareConnectionIntoProjectV1ProjectsProjectIdSharesConnectionsConnectionIdPutResponse = ShareConnectionIntoProjectV1ProjectsProjectIdSharesConnectionsConnectionIdPutResponses[keyof ShareConnectionIntoProjectV1ProjectsProjectIdSharesConnectionsConnectionIdPutResponses];
export type GetProjectAppV1ProjectsProjectIdAppsInstanceIdGetData = {
    body?: never;
    path: {
        /**
         * Project Id
         */
        project_id: string;
        /**
         * Instance Id
         */
        instance_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/apps/{instance_id}';
};
export type GetProjectAppV1ProjectsProjectIdAppsInstanceIdGetErrors = {
    /**
     * Folder or app not found
     */
    404: unknown;
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetProjectAppV1ProjectsProjectIdAppsInstanceIdGetError = GetProjectAppV1ProjectsProjectIdAppsInstanceIdGetErrors[keyof GetProjectAppV1ProjectsProjectIdAppsInstanceIdGetErrors];
export type GetProjectAppV1ProjectsProjectIdAppsInstanceIdGetResponses = {
    /**
     * Successful Response
     */
    200: FolderAppResponse;
};
export type GetProjectAppV1ProjectsProjectIdAppsInstanceIdGetResponse = GetProjectAppV1ProjectsProjectIdAppsInstanceIdGetResponses[keyof GetProjectAppV1ProjectsProjectIdAppsInstanceIdGetResponses];
export type AddSkillToProjectV1ProjectsProjectIdSkillsPostData = {
    body: AssociationBody;
    path: {
        /**
         * Project Id
         */
        project_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/skills';
};
export type AddSkillToProjectV1ProjectsProjectIdSkillsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type AddSkillToProjectV1ProjectsProjectIdSkillsPostError = AddSkillToProjectV1ProjectsProjectIdSkillsPostErrors[keyof AddSkillToProjectV1ProjectsProjectIdSkillsPostErrors];
export type AddSkillToProjectV1ProjectsProjectIdSkillsPostResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type AddSkillToProjectV1ProjectsProjectIdSkillsPostResponse = AddSkillToProjectV1ProjectsProjectIdSkillsPostResponses[keyof AddSkillToProjectV1ProjectsProjectIdSkillsPostResponses];
export type RemoveSkillFromProjectV1ProjectsProjectIdSkillsSkillIdDeleteData = {
    body?: never;
    path: {
        /**
         * Project Id
         */
        project_id: string;
        /**
         * Skill Id
         */
        skill_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/skills/{skill_id}';
};
export type RemoveSkillFromProjectV1ProjectsProjectIdSkillsSkillIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RemoveSkillFromProjectV1ProjectsProjectIdSkillsSkillIdDeleteError = RemoveSkillFromProjectV1ProjectsProjectIdSkillsSkillIdDeleteErrors[keyof RemoveSkillFromProjectV1ProjectsProjectIdSkillsSkillIdDeleteErrors];
export type RemoveSkillFromProjectV1ProjectsProjectIdSkillsSkillIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type RemoveSkillFromProjectV1ProjectsProjectIdSkillsSkillIdDeleteResponse = RemoveSkillFromProjectV1ProjectsProjectIdSkillsSkillIdDeleteResponses[keyof RemoveSkillFromProjectV1ProjectsProjectIdSkillsSkillIdDeleteResponses];
export type ListProviderConfigsV1ProviderConfigsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Provider Spec Id
         */
        provider_spec_id?: string | null;
        /**
         * Is Active
         */
        is_active?: boolean | null;
    };
    url: '/v1/workspaces/{workspace}/provider-configs/';
};
export type ListProviderConfigsV1ProviderConfigsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListProviderConfigsV1ProviderConfigsGetError = ListProviderConfigsV1ProviderConfigsGetErrors[keyof ListProviderConfigsV1ProviderConfigsGetErrors];
export type ListProviderConfigsV1ProviderConfigsGetResponses = {
    /**
     * Response List Provider Configs V1 Provider Configs  Get
     *
     * Successful Response
     */
    200: Array<ProviderConfigResponse>;
};
export type ListProviderConfigsV1ProviderConfigsGetResponse = ListProviderConfigsV1ProviderConfigsGetResponses[keyof ListProviderConfigsV1ProviderConfigsGetResponses];
export type CreateProviderConfigV1ProviderConfigsPostData = {
    body: ProviderConfigCreate;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/provider-configs/';
};
export type CreateProviderConfigV1ProviderConfigsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateProviderConfigV1ProviderConfigsPostError = CreateProviderConfigV1ProviderConfigsPostErrors[keyof CreateProviderConfigV1ProviderConfigsPostErrors];
export type CreateProviderConfigV1ProviderConfigsPostResponses = {
    /**
     * Successful Response
     */
    200: ProviderConfigResponse;
};
export type CreateProviderConfigV1ProviderConfigsPostResponse = CreateProviderConfigV1ProviderConfigsPostResponses[keyof CreateProviderConfigV1ProviderConfigsPostResponses];
export type GetProviderLogoV1ProviderConfigsAdminProviderKeyLogoGetData = {
    body?: never;
    path: {
        /**
         * Provider Key
         */
        provider_key: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/provider-configs/admin/{provider_key}/logo';
};
export type GetProviderLogoV1ProviderConfigsAdminProviderKeyLogoGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetProviderLogoV1ProviderConfigsAdminProviderKeyLogoGetError = GetProviderLogoV1ProviderConfigsAdminProviderKeyLogoGetErrors[keyof GetProviderLogoV1ProviderConfigsAdminProviderKeyLogoGetErrors];
export type GetProviderLogoV1ProviderConfigsAdminProviderKeyLogoGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type DiscoverModelsPreviewV1ProviderConfigsDiscoverPreviewPostData = {
    body: DiscoverPreviewRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/provider-configs/discover-preview';
};
export type DiscoverModelsPreviewV1ProviderConfigsDiscoverPreviewPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DiscoverModelsPreviewV1ProviderConfigsDiscoverPreviewPostError = DiscoverModelsPreviewV1ProviderConfigsDiscoverPreviewPostErrors[keyof DiscoverModelsPreviewV1ProviderConfigsDiscoverPreviewPostErrors];
export type DiscoverModelsPreviewV1ProviderConfigsDiscoverPreviewPostResponses = {
    /**
     * Successful Response
     */
    200: DiscoverPreviewResponse;
};
export type DiscoverModelsPreviewV1ProviderConfigsDiscoverPreviewPostResponse = DiscoverModelsPreviewV1ProviderConfigsDiscoverPreviewPostResponses[keyof DiscoverModelsPreviewV1ProviderConfigsDiscoverPreviewPostResponses];
export type ListProviderConfigsWithInstancesV1ProviderConfigsWithInstancesGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Provider Spec Id
         */
        provider_spec_id?: string | null;
        /**
         * Is Active
         */
        is_active?: boolean | null;
    };
    url: '/v1/workspaces/{workspace}/provider-configs/with-instances';
};
export type ListProviderConfigsWithInstancesV1ProviderConfigsWithInstancesGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListProviderConfigsWithInstancesV1ProviderConfigsWithInstancesGetError = ListProviderConfigsWithInstancesV1ProviderConfigsWithInstancesGetErrors[keyof ListProviderConfigsWithInstancesV1ProviderConfigsWithInstancesGetErrors];
export type ListProviderConfigsWithInstancesV1ProviderConfigsWithInstancesGetResponses = {
    /**
     * Response List Provider Configs With Instances V1 Provider Configs With Instances Get
     *
     * Successful Response
     */
    200: Array<ProviderConfigResponse>;
};
export type ListProviderConfigsWithInstancesV1ProviderConfigsWithInstancesGetResponse = ListProviderConfigsWithInstancesV1ProviderConfigsWithInstancesGetResponses[keyof ListProviderConfigsWithInstancesV1ProviderConfigsWithInstancesGetResponses];
export type DeleteProviderConfigV1ProviderConfigsConfigIdDeleteData = {
    body?: never;
    path: {
        /**
         * Config Id
         */
        config_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/provider-configs/{config_id}';
};
export type DeleteProviderConfigV1ProviderConfigsConfigIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteProviderConfigV1ProviderConfigsConfigIdDeleteError = DeleteProviderConfigV1ProviderConfigsConfigIdDeleteErrors[keyof DeleteProviderConfigV1ProviderConfigsConfigIdDeleteErrors];
export type DeleteProviderConfigV1ProviderConfigsConfigIdDeleteResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type GetProviderConfigV1ProviderConfigsConfigIdGetData = {
    body?: never;
    path: {
        /**
         * Config Id
         */
        config_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/provider-configs/{config_id}';
};
export type GetProviderConfigV1ProviderConfigsConfigIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetProviderConfigV1ProviderConfigsConfigIdGetError = GetProviderConfigV1ProviderConfigsConfigIdGetErrors[keyof GetProviderConfigV1ProviderConfigsConfigIdGetErrors];
export type GetProviderConfigV1ProviderConfigsConfigIdGetResponses = {
    /**
     * Successful Response
     */
    200: ProviderConfigResponse;
};
export type GetProviderConfigV1ProviderConfigsConfigIdGetResponse = GetProviderConfigV1ProviderConfigsConfigIdGetResponses[keyof GetProviderConfigV1ProviderConfigsConfigIdGetResponses];
export type PatchProviderConfigV1ProviderConfigsConfigIdPatchData = {
    body: ProviderConfigUpdate;
    path: {
        /**
         * Config Id
         */
        config_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/provider-configs/{config_id}';
};
export type PatchProviderConfigV1ProviderConfigsConfigIdPatchErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type PatchProviderConfigV1ProviderConfigsConfigIdPatchError = PatchProviderConfigV1ProviderConfigsConfigIdPatchErrors[keyof PatchProviderConfigV1ProviderConfigsConfigIdPatchErrors];
export type PatchProviderConfigV1ProviderConfigsConfigIdPatchResponses = {
    /**
     * Successful Response
     */
    200: ProviderConfigResponse;
};
export type PatchProviderConfigV1ProviderConfigsConfigIdPatchResponse = PatchProviderConfigV1ProviderConfigsConfigIdPatchResponses[keyof PatchProviderConfigV1ProviderConfigsConfigIdPatchResponses];
export type UpdateProviderConfigV1ProviderConfigsConfigIdPutData = {
    body: ProviderConfigUpdate;
    path: {
        /**
         * Config Id
         */
        config_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/provider-configs/{config_id}';
};
export type UpdateProviderConfigV1ProviderConfigsConfigIdPutErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateProviderConfigV1ProviderConfigsConfigIdPutError = UpdateProviderConfigV1ProviderConfigsConfigIdPutErrors[keyof UpdateProviderConfigV1ProviderConfigsConfigIdPutErrors];
export type UpdateProviderConfigV1ProviderConfigsConfigIdPutResponses = {
    /**
     * Successful Response
     */
    200: ProviderConfigResponse;
};
export type UpdateProviderConfigV1ProviderConfigsConfigIdPutResponse = UpdateProviderConfigV1ProviderConfigsConfigIdPutResponses[keyof UpdateProviderConfigV1ProviderConfigsConfigIdPutResponses];
export type DiscoverModelsV1ProviderConfigsConfigIdDiscoverPostData = {
    body?: never;
    path: {
        /**
         * Config Id
         */
        config_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/provider-configs/{config_id}/discover';
};
export type DiscoverModelsV1ProviderConfigsConfigIdDiscoverPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DiscoverModelsV1ProviderConfigsConfigIdDiscoverPostError = DiscoverModelsV1ProviderConfigsConfigIdDiscoverPostErrors[keyof DiscoverModelsV1ProviderConfigsConfigIdDiscoverPostErrors];
export type DiscoverModelsV1ProviderConfigsConfigIdDiscoverPostResponses = {
    /**
     * Successful Response
     */
    200: DiscoveryResponse;
};
export type DiscoverModelsV1ProviderConfigsConfigIdDiscoverPostResponse = DiscoverModelsV1ProviderConfigsConfigIdDiscoverPostResponses[keyof DiscoverModelsV1ProviderConfigsConfigIdDiscoverPostResponses];
export type StartChatgptSignInV1ProviderConfigsConfigIdChatgptSignInPostData = {
    body?: never;
    path: {
        /**
         * Config Id
         */
        config_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/provider-configs/{config_id}/chatgpt-sign-in';
};
export type StartChatgptSignInV1ProviderConfigsConfigIdChatgptSignInPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type StartChatgptSignInV1ProviderConfigsConfigIdChatgptSignInPostError = StartChatgptSignInV1ProviderConfigsConfigIdChatgptSignInPostErrors[keyof StartChatgptSignInV1ProviderConfigsConfigIdChatgptSignInPostErrors];
export type StartChatgptSignInV1ProviderConfigsConfigIdChatgptSignInPostResponses = {
    /**
     * Successful Response
     */
    200: ChatGptDeviceCodeResponse;
};
export type StartChatgptSignInV1ProviderConfigsConfigIdChatgptSignInPostResponse = StartChatgptSignInV1ProviderConfigsConfigIdChatgptSignInPostResponses[keyof StartChatgptSignInV1ProviderConfigsConfigIdChatgptSignInPostResponses];
export type CompleteChatgptSignInV1ProviderConfigsConfigIdChatgptSignInCompletePostData = {
    body?: never;
    path: {
        /**
         * Config Id
         */
        config_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/provider-configs/{config_id}/chatgpt-sign-in/complete';
};
export type CompleteChatgptSignInV1ProviderConfigsConfigIdChatgptSignInCompletePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CompleteChatgptSignInV1ProviderConfigsConfigIdChatgptSignInCompletePostError = CompleteChatgptSignInV1ProviderConfigsConfigIdChatgptSignInCompletePostErrors[keyof CompleteChatgptSignInV1ProviderConfigsConfigIdChatgptSignInCompletePostErrors];
export type CompleteChatgptSignInV1ProviderConfigsConfigIdChatgptSignInCompletePostResponses = {
    /**
     * Successful Response
     */
    200: ChatGptSignInResponse;
};
export type CompleteChatgptSignInV1ProviderConfigsConfigIdChatgptSignInCompletePostResponse = CompleteChatgptSignInV1ProviderConfigsConfigIdChatgptSignInCompletePostResponses[keyof CompleteChatgptSignInV1ProviderConfigsConfigIdChatgptSignInCompletePostResponses];
export type GetPlanUsageV1ProviderConfigsConfigIdPlanUsageGetData = {
    body?: never;
    path: {
        /**
         * Config Id
         */
        config_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/provider-configs/{config_id}/plan-usage';
};
export type GetPlanUsageV1ProviderConfigsConfigIdPlanUsageGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetPlanUsageV1ProviderConfigsConfigIdPlanUsageGetError = GetPlanUsageV1ProviderConfigsConfigIdPlanUsageGetErrors[keyof GetPlanUsageV1ProviderConfigsConfigIdPlanUsageGetErrors];
export type GetPlanUsageV1ProviderConfigsConfigIdPlanUsageGetResponses = {
    /**
     * Successful Response
     */
    200: PlanUsageResponse;
};
export type GetPlanUsageV1ProviderConfigsConfigIdPlanUsageGetResponse = GetPlanUsageV1ProviderConfigsConfigIdPlanUsageGetResponses[keyof GetPlanUsageV1ProviderConfigsConfigIdPlanUsageGetResponses];
export type ListProviderSpecsV1ProviderSpecsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Is Builtin
         */
        is_builtin?: boolean | null;
    };
    url: '/v1/workspaces/{workspace}/provider-specs/';
};
export type ListProviderSpecsV1ProviderSpecsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListProviderSpecsV1ProviderSpecsGetError = ListProviderSpecsV1ProviderSpecsGetErrors[keyof ListProviderSpecsV1ProviderSpecsGetErrors];
export type ListProviderSpecsV1ProviderSpecsGetResponses = {
    /**
     * Response List Provider Specs V1 Provider Specs  Get
     *
     * Successful Response
     */
    200: Array<ProviderSpecResponse>;
};
export type ListProviderSpecsV1ProviderSpecsGetResponse = ListProviderSpecsV1ProviderSpecsGetResponses[keyof ListProviderSpecsV1ProviderSpecsGetResponses];
export type GetProviderSpecByKeyV1ProviderSpecsByKeyProviderKeyGetData = {
    body?: never;
    path: {
        /**
         * Provider Key
         */
        provider_key: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/provider-specs/by-key/{provider_key}';
};
export type GetProviderSpecByKeyV1ProviderSpecsByKeyProviderKeyGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetProviderSpecByKeyV1ProviderSpecsByKeyProviderKeyGetError = GetProviderSpecByKeyV1ProviderSpecsByKeyProviderKeyGetErrors[keyof GetProviderSpecByKeyV1ProviderSpecsByKeyProviderKeyGetErrors];
export type GetProviderSpecByKeyV1ProviderSpecsByKeyProviderKeyGetResponses = {
    /**
     * Successful Response
     */
    200: ProviderSpecWithModelsResponse;
};
export type GetProviderSpecByKeyV1ProviderSpecsByKeyProviderKeyGetResponse = GetProviderSpecByKeyV1ProviderSpecsByKeyProviderKeyGetResponses[keyof GetProviderSpecByKeyV1ProviderSpecsByKeyProviderKeyGetResponses];
export type ListProviderSpecsWithModelsV1ProviderSpecsWithModelsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Is Builtin
         */
        is_builtin?: boolean | null;
    };
    url: '/v1/workspaces/{workspace}/provider-specs/with-models';
};
export type ListProviderSpecsWithModelsV1ProviderSpecsWithModelsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListProviderSpecsWithModelsV1ProviderSpecsWithModelsGetError = ListProviderSpecsWithModelsV1ProviderSpecsWithModelsGetErrors[keyof ListProviderSpecsWithModelsV1ProviderSpecsWithModelsGetErrors];
export type ListProviderSpecsWithModelsV1ProviderSpecsWithModelsGetResponses = {
    /**
     * Response List Provider Specs With Models V1 Provider Specs With Models Get
     *
     * Successful Response
     */
    200: Array<ProviderSpecWithModelsResponse>;
};
export type ListProviderSpecsWithModelsV1ProviderSpecsWithModelsGetResponse = ListProviderSpecsWithModelsV1ProviderSpecsWithModelsGetResponses[keyof ListProviderSpecsWithModelsV1ProviderSpecsWithModelsGetResponses];
export type GetProviderSpecV1ProviderSpecsProviderSpecIdGetData = {
    body?: never;
    path: {
        /**
         * Provider Spec Id
         */
        provider_spec_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/provider-specs/{provider_spec_id}';
};
export type GetProviderSpecV1ProviderSpecsProviderSpecIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetProviderSpecV1ProviderSpecsProviderSpecIdGetError = GetProviderSpecV1ProviderSpecsProviderSpecIdGetErrors[keyof GetProviderSpecV1ProviderSpecsProviderSpecIdGetErrors];
export type GetProviderSpecV1ProviderSpecsProviderSpecIdGetResponses = {
    /**
     * Successful Response
     */
    200: ProviderSpecWithModelsResponse;
};
export type GetProviderSpecV1ProviderSpecsProviderSpecIdGetResponse = GetProviderSpecV1ProviderSpecsProviderSpecIdGetResponses[keyof GetProviderSpecV1ProviderSpecsProviderSpecIdGetResponses];
export type ListRegistriesV1RegistriesGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Active Only
         */
        active_only?: boolean;
        /**
         * Registry Type
         */
        registry_type?: string | null;
        /**
         * Scope
         */
        scope?: 'platform' | 'workspace' | null;
    };
    url: '/v1/workspaces/{workspace}/registries/';
};
export type ListRegistriesV1RegistriesGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListRegistriesV1RegistriesGetError = ListRegistriesV1RegistriesGetErrors[keyof ListRegistriesV1RegistriesGetErrors];
export type ListRegistriesV1RegistriesGetResponses = {
    /**
     * Response List Registries V1 Registries  Get
     *
     * Successful Response
     */
    200: Array<RegistryResponse>;
};
export type ListRegistriesV1RegistriesGetResponse = ListRegistriesV1RegistriesGetResponses[keyof ListRegistriesV1RegistriesGetResponses];
export type CreateRegistryV1RegistriesPostData = {
    body: RegistryCreate;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/registries/';
};
export type CreateRegistryV1RegistriesPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateRegistryV1RegistriesPostError = CreateRegistryV1RegistriesPostErrors[keyof CreateRegistryV1RegistriesPostErrors];
export type CreateRegistryV1RegistriesPostResponses = {
    /**
     * Successful Response
     */
    200: RegistryResponse;
};
export type CreateRegistryV1RegistriesPostResponse = CreateRegistryV1RegistriesPostResponses[keyof CreateRegistryV1RegistriesPostResponses];
export type BrowseCatalogV1RegistriesCatalogBrowseGetData = {
    body?: never;
    path?: never;
    query: {
        /**
         * Registry Type
         *
         * Catalog type to browse
         */
        registry_type: string;
        /**
         * Q
         *
         * Free-text filter over name and description
         */
        q?: string | null;
        /**
         * Category
         *
         * Restrict to one category facet
         */
        category?: string | null;
        /**
         * Protocol
         *
         * Restrict connections to one protocol. Only valid for registry_type='mcp_servers'.
         */
        protocol?: 'mcp' | 'api' | null;
        /**
         * Hosting
         *
         * Restrict MCP connections to where they run: 'vendor' (hosted endpoint) or 'agentarea' (package the platform runs). Only valid for registry_type='mcp_servers'.
         */
        hosting?: 'vendor' | 'agentarea' | null;
        /**
         * Pricing
         *
         * Restrict connections to what using them costs: 'paid' (billed through AgentArea), 'own_key' (the vendor bills the workspace) or 'free'. Only valid for registry_type='mcp_servers'.
         */
        pricing?: 'paid' | 'own_key' | 'free' | null;
        /**
         * Sort
         *
         * 'recommended' (default) or 'name'
         */
        sort?: string | null;
        /**
         * Limit
         */
        limit?: number;
        /**
         * Offset
         */
        offset?: number;
    };
    url: '/v1/workspaces/{workspace}/registries/catalog/browse';
};
export type BrowseCatalogV1RegistriesCatalogBrowseGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type BrowseCatalogV1RegistriesCatalogBrowseGetError = BrowseCatalogV1RegistriesCatalogBrowseGetErrors[keyof BrowseCatalogV1RegistriesCatalogBrowseGetErrors];
export type BrowseCatalogV1RegistriesCatalogBrowseGetResponses = {
    /**
     * Successful Response
     */
    200: CatalogBrowseResponse;
};
export type BrowseCatalogV1RegistriesCatalogBrowseGetResponse = BrowseCatalogV1RegistriesCatalogBrowseGetResponses[keyof BrowseCatalogV1RegistriesCatalogBrowseGetResponses];
export type DeleteCatalogItemV1RegistriesCatalogItemsItemIdDeleteData = {
    body?: never;
    path: {
        /**
         * Item Id
         */
        item_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/registries/catalog/items/{item_id}';
};
export type DeleteCatalogItemV1RegistriesCatalogItemsItemIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteCatalogItemV1RegistriesCatalogItemsItemIdDeleteError = DeleteCatalogItemV1RegistriesCatalogItemsItemIdDeleteErrors[keyof DeleteCatalogItemV1RegistriesCatalogItemsItemIdDeleteErrors];
export type DeleteCatalogItemV1RegistriesCatalogItemsItemIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeleteCatalogItemV1RegistriesCatalogItemsItemIdDeleteResponse = DeleteCatalogItemV1RegistriesCatalogItemsItemIdDeleteResponses[keyof DeleteCatalogItemV1RegistriesCatalogItemsItemIdDeleteResponses];
export type GetCatalogItemV1RegistriesCatalogItemsItemIdGetData = {
    body?: never;
    path: {
        /**
         * Item Id
         */
        item_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/registries/catalog/items/{item_id}';
};
export type GetCatalogItemV1RegistriesCatalogItemsItemIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetCatalogItemV1RegistriesCatalogItemsItemIdGetError = GetCatalogItemV1RegistriesCatalogItemsItemIdGetErrors[keyof GetCatalogItemV1RegistriesCatalogItemsItemIdGetErrors];
export type GetCatalogItemV1RegistriesCatalogItemsItemIdGetResponses = {
    /**
     * Successful Response
     */
    200: RegistryItemResponse;
};
export type GetCatalogItemV1RegistriesCatalogItemsItemIdGetResponse = GetCatalogItemV1RegistriesCatalogItemsItemIdGetResponses[keyof GetCatalogItemV1RegistriesCatalogItemsItemIdGetResponses];
export type UpdateCatalogItemV1RegistriesCatalogItemsItemIdPatchData = {
    body: CatalogItemUpdate;
    path: {
        /**
         * Item Id
         */
        item_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/registries/catalog/items/{item_id}';
};
export type UpdateCatalogItemV1RegistriesCatalogItemsItemIdPatchErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateCatalogItemV1RegistriesCatalogItemsItemIdPatchError = UpdateCatalogItemV1RegistriesCatalogItemsItemIdPatchErrors[keyof UpdateCatalogItemV1RegistriesCatalogItemsItemIdPatchErrors];
export type UpdateCatalogItemV1RegistriesCatalogItemsItemIdPatchResponses = {
    /**
     * Successful Response
     */
    200: RegistryItemResponse;
};
export type UpdateCatalogItemV1RegistriesCatalogItemsItemIdPatchResponse = UpdateCatalogItemV1RegistriesCatalogItemsItemIdPatchResponses[keyof UpdateCatalogItemV1RegistriesCatalogItemsItemIdPatchResponses];
export type UpdateItemSpecV1RegistriesCatalogItemsItemIdUpdatePostData = {
    body?: never;
    path: {
        /**
         * Item Id
         */
        item_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/registries/catalog/items/{item_id}/update';
};
export type UpdateItemSpecV1RegistriesCatalogItemsItemIdUpdatePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateItemSpecV1RegistriesCatalogItemsItemIdUpdatePostError = UpdateItemSpecV1RegistriesCatalogItemsItemIdUpdatePostErrors[keyof UpdateItemSpecV1RegistriesCatalogItemsItemIdUpdatePostErrors];
export type UpdateItemSpecV1RegistriesCatalogItemsItemIdUpdatePostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type SearchCatalogV1RegistriesCatalogSearchGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Q
         *
         * Search query
         */
        q?: string | null;
        /**
         * Tag
         */
        tag?: string | null;
        /**
         * Update Available
         */
        update_available?: boolean | null;
        /**
         * Limit
         */
        limit?: number;
        /**
         * Offset
         */
        offset?: number;
    };
    url: '/v1/workspaces/{workspace}/registries/catalog/search';
};
export type SearchCatalogV1RegistriesCatalogSearchGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type SearchCatalogV1RegistriesCatalogSearchGetError = SearchCatalogV1RegistriesCatalogSearchGetErrors[keyof SearchCatalogV1RegistriesCatalogSearchGetErrors];
export type SearchCatalogV1RegistriesCatalogSearchGetResponses = {
    /**
     * Response Search Catalog V1 Registries Catalog Search Get
     *
     * Successful Response
     */
    200: Array<RegistryItemResponse>;
};
export type SearchCatalogV1RegistriesCatalogSearchGetResponse = SearchCatalogV1RegistriesCatalogSearchGetResponses[keyof SearchCatalogV1RegistriesCatalogSearchGetResponses];
export type DeleteRegistryV1RegistriesRegistryIdDeleteData = {
    body?: never;
    path: {
        /**
         * Registry Id
         */
        registry_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/registries/{registry_id}';
};
export type DeleteRegistryV1RegistriesRegistryIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteRegistryV1RegistriesRegistryIdDeleteError = DeleteRegistryV1RegistriesRegistryIdDeleteErrors[keyof DeleteRegistryV1RegistriesRegistryIdDeleteErrors];
export type DeleteRegistryV1RegistriesRegistryIdDeleteResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type GetRegistryV1RegistriesRegistryIdGetData = {
    body?: never;
    path: {
        /**
         * Registry Id
         */
        registry_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/registries/{registry_id}';
};
export type GetRegistryV1RegistriesRegistryIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetRegistryV1RegistriesRegistryIdGetError = GetRegistryV1RegistriesRegistryIdGetErrors[keyof GetRegistryV1RegistriesRegistryIdGetErrors];
export type GetRegistryV1RegistriesRegistryIdGetResponses = {
    /**
     * Successful Response
     */
    200: RegistryResponse;
};
export type GetRegistryV1RegistriesRegistryIdGetResponse = GetRegistryV1RegistriesRegistryIdGetResponses[keyof GetRegistryV1RegistriesRegistryIdGetResponses];
export type UpdateRegistryV1RegistriesRegistryIdPatchData = {
    body: RegistryUpdate;
    path: {
        /**
         * Registry Id
         */
        registry_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/registries/{registry_id}';
};
export type UpdateRegistryV1RegistriesRegistryIdPatchErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateRegistryV1RegistriesRegistryIdPatchError = UpdateRegistryV1RegistriesRegistryIdPatchErrors[keyof UpdateRegistryV1RegistriesRegistryIdPatchErrors];
export type UpdateRegistryV1RegistriesRegistryIdPatchResponses = {
    /**
     * Successful Response
     */
    200: RegistryResponse;
};
export type UpdateRegistryV1RegistriesRegistryIdPatchResponse = UpdateRegistryV1RegistriesRegistryIdPatchResponses[keyof UpdateRegistryV1RegistriesRegistryIdPatchResponses];
export type ListRegistryItemsV1RegistriesRegistryIdItemsGetData = {
    body?: never;
    path: {
        /**
         * Registry Id
         */
        registry_id: string;
    };
    query?: {
        /**
         * Limit
         */
        limit?: number;
        /**
         * Offset
         */
        offset?: number;
    };
    url: '/v1/workspaces/{workspace}/registries/{registry_id}/items';
};
export type ListRegistryItemsV1RegistriesRegistryIdItemsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListRegistryItemsV1RegistriesRegistryIdItemsGetError = ListRegistryItemsV1RegistriesRegistryIdItemsGetErrors[keyof ListRegistryItemsV1RegistriesRegistryIdItemsGetErrors];
export type ListRegistryItemsV1RegistriesRegistryIdItemsGetResponses = {
    /**
     * Response List Registry Items V1 Registries  Registry Id  Items Get
     *
     * Successful Response
     */
    200: Array<RegistryItemResponse>;
};
export type ListRegistryItemsV1RegistriesRegistryIdItemsGetResponse = ListRegistryItemsV1RegistriesRegistryIdItemsGetResponses[keyof ListRegistryItemsV1RegistriesRegistryIdItemsGetResponses];
export type CreateCatalogItemV1RegistriesRegistryIdItemsPostData = {
    body: CatalogItemCreate;
    path: {
        /**
         * Registry Id
         */
        registry_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/registries/{registry_id}/items';
};
export type CreateCatalogItemV1RegistriesRegistryIdItemsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateCatalogItemV1RegistriesRegistryIdItemsPostError = CreateCatalogItemV1RegistriesRegistryIdItemsPostErrors[keyof CreateCatalogItemV1RegistriesRegistryIdItemsPostErrors];
export type CreateCatalogItemV1RegistriesRegistryIdItemsPostResponses = {
    /**
     * Successful Response
     */
    201: RegistryItemResponse;
};
export type CreateCatalogItemV1RegistriesRegistryIdItemsPostResponse = CreateCatalogItemV1RegistriesRegistryIdItemsPostResponses[keyof CreateCatalogItemV1RegistriesRegistryIdItemsPostResponses];
export type SyncRegistryV1RegistriesRegistryIdSyncPostData = {
    body?: never;
    path: {
        /**
         * Registry Id
         */
        registry_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/registries/{registry_id}/sync';
};
export type SyncRegistryV1RegistriesRegistryIdSyncPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type SyncRegistryV1RegistriesRegistryIdSyncPostError = SyncRegistryV1RegistriesRegistryIdSyncPostErrors[keyof SyncRegistryV1RegistriesRegistryIdSyncPostErrors];
export type SyncRegistryV1RegistriesRegistryIdSyncPostResponses = {
    /**
     * Successful Response
     */
    200: AgentareaApiApiV1RegistriesSyncResponse;
};
export type SyncRegistryV1RegistriesRegistryIdSyncPostResponse = SyncRegistryV1RegistriesRegistryIdSyncPostResponses[keyof SyncRegistryV1RegistriesRegistryIdSyncPostResponses];
export type UpdateAllSpecsV1RegistriesRegistryIdUpdateAllPostData = {
    body?: never;
    path: {
        /**
         * Registry Id
         */
        registry_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/registries/{registry_id}/update-all';
};
export type UpdateAllSpecsV1RegistriesRegistryIdUpdateAllPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateAllSpecsV1RegistriesRegistryIdUpdateAllPostError = UpdateAllSpecsV1RegistriesRegistryIdUpdateAllPostErrors[keyof UpdateAllSpecsV1RegistriesRegistryIdUpdateAllPostErrors];
export type UpdateAllSpecsV1RegistriesRegistryIdUpdateAllPostResponses = {
    /**
     * Successful Response
     */
    200: UpdateAllResponse;
};
export type UpdateAllSpecsV1RegistriesRegistryIdUpdateAllPostResponse = UpdateAllSpecsV1RegistriesRegistryIdUpdateAllPostResponses[keyof UpdateAllSpecsV1RegistriesRegistryIdUpdateAllPostResponses];
export type ListSandboxesV1SandboxesGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/sandboxes';
};
export type ListSandboxesV1SandboxesGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
    /**
     * The sandbox manager answered with an unusable inventory
     */
    502: unknown;
    /**
     * Sandbox inventory is not configured on this deployment, or the sandbox manager is unreachable
     */
    503: unknown;
};
export type ListSandboxesV1SandboxesGetError = ListSandboxesV1SandboxesGetErrors[keyof ListSandboxesV1SandboxesGetErrors];
export type ListSandboxesV1SandboxesGetResponses = {
    /**
     * Successful Response
     */
    200: SandboxListResponse;
};
export type ListSandboxesV1SandboxesGetResponse = ListSandboxesV1SandboxesGetResponses[keyof ListSandboxesV1SandboxesGetResponses];
export type ListSecretsV1SecretsGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/secrets';
};
export type ListSecretsV1SecretsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListSecretsV1SecretsGetError = ListSecretsV1SecretsGetErrors[keyof ListSecretsV1SecretsGetErrors];
export type ListSecretsV1SecretsGetResponses = {
    /**
     * Response List Secrets V1 Secrets Get
     *
     * Successful Response
     */
    200: Array<SecretResponse>;
};
export type ListSecretsV1SecretsGetResponse = ListSecretsV1SecretsGetResponses[keyof ListSecretsV1SecretsGetResponses];
export type CreateSecretV1SecretsPostData = {
    body: SecretCreate;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/secrets';
};
export type CreateSecretV1SecretsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateSecretV1SecretsPostError = CreateSecretV1SecretsPostErrors[keyof CreateSecretV1SecretsPostErrors];
export type CreateSecretV1SecretsPostResponses = {
    /**
     * Successful Response
     */
    201: SecretResponse;
};
export type CreateSecretV1SecretsPostResponse = CreateSecretV1SecretsPostResponses[keyof CreateSecretV1SecretsPostResponses];
export type DeleteSecretV1SecretsSecretIdDeleteData = {
    body?: never;
    path: {
        /**
         * Secret Id
         */
        secret_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/secrets/{secret_id}';
};
export type DeleteSecretV1SecretsSecretIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteSecretV1SecretsSecretIdDeleteError = DeleteSecretV1SecretsSecretIdDeleteErrors[keyof DeleteSecretV1SecretsSecretIdDeleteErrors];
export type DeleteSecretV1SecretsSecretIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeleteSecretV1SecretsSecretIdDeleteResponse = DeleteSecretV1SecretsSecretIdDeleteResponses[keyof DeleteSecretV1SecretsSecretIdDeleteResponses];
export type GetSecretV1SecretsSecretIdGetData = {
    body?: never;
    path: {
        /**
         * Secret Id
         */
        secret_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/secrets/{secret_id}';
};
export type GetSecretV1SecretsSecretIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetSecretV1SecretsSecretIdGetError = GetSecretV1SecretsSecretIdGetErrors[keyof GetSecretV1SecretsSecretIdGetErrors];
export type GetSecretV1SecretsSecretIdGetResponses = {
    /**
     * Successful Response
     */
    200: SecretResponse;
};
export type GetSecretV1SecretsSecretIdGetResponse = GetSecretV1SecretsSecretIdGetResponses[keyof GetSecretV1SecretsSecretIdGetResponses];
export type UpdateSecretDescriptionV1SecretsSecretIdPatchData = {
    body: SecretDescriptionUpdate;
    path: {
        /**
         * Secret Id
         */
        secret_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/secrets/{secret_id}';
};
export type UpdateSecretDescriptionV1SecretsSecretIdPatchErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateSecretDescriptionV1SecretsSecretIdPatchError = UpdateSecretDescriptionV1SecretsSecretIdPatchErrors[keyof UpdateSecretDescriptionV1SecretsSecretIdPatchErrors];
export type UpdateSecretDescriptionV1SecretsSecretIdPatchResponses = {
    /**
     * Successful Response
     */
    200: SecretResponse;
};
export type UpdateSecretDescriptionV1SecretsSecretIdPatchResponse = UpdateSecretDescriptionV1SecretsSecretIdPatchResponses[keyof UpdateSecretDescriptionV1SecretsSecretIdPatchResponses];
export type RotateSecretV1SecretsSecretIdValuePutData = {
    body: SecretValueUpdate;
    path: {
        /**
         * Secret Id
         */
        secret_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/secrets/{secret_id}/value';
};
export type RotateSecretV1SecretsSecretIdValuePutErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RotateSecretV1SecretsSecretIdValuePutError = RotateSecretV1SecretsSecretIdValuePutErrors[keyof RotateSecretV1SecretsSecretIdValuePutErrors];
export type RotateSecretV1SecretsSecretIdValuePutResponses = {
    /**
     * Successful Response
     */
    200: SecretResponse;
};
export type RotateSecretV1SecretsSecretIdValuePutResponse = RotateSecretV1SecretsSecretIdValuePutResponses[keyof RotateSecretV1SecretsSecretIdValuePutResponses];
export type GetWorkspaceSettingsV1SettingsGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/settings';
};
export type GetWorkspaceSettingsV1SettingsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetWorkspaceSettingsV1SettingsGetError = GetWorkspaceSettingsV1SettingsGetErrors[keyof GetWorkspaceSettingsV1SettingsGetErrors];
export type GetWorkspaceSettingsV1SettingsGetResponses = {
    /**
     * Successful Response
     */
    200: WorkspaceSettingsResponse;
};
export type GetWorkspaceSettingsV1SettingsGetResponse = GetWorkspaceSettingsV1SettingsGetResponses[keyof GetWorkspaceSettingsV1SettingsGetResponses];
export type UpdateWorkspaceSettingsV1SettingsPutData = {
    body: WorkspaceSettingsUpdate;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/settings';
};
export type UpdateWorkspaceSettingsV1SettingsPutErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateWorkspaceSettingsV1SettingsPutError = UpdateWorkspaceSettingsV1SettingsPutErrors[keyof UpdateWorkspaceSettingsV1SettingsPutErrors];
export type UpdateWorkspaceSettingsV1SettingsPutResponses = {
    /**
     * Successful Response
     */
    200: WorkspaceSettingsResponse;
};
export type UpdateWorkspaceSettingsV1SettingsPutResponse = UpdateWorkspaceSettingsV1SettingsPutResponses[keyof UpdateWorkspaceSettingsV1SettingsPutResponses];
export type ListCollectionsV1SkillCollectionsGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/skill-collections/';
};
export type ListCollectionsV1SkillCollectionsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListCollectionsV1SkillCollectionsGetError = ListCollectionsV1SkillCollectionsGetErrors[keyof ListCollectionsV1SkillCollectionsGetErrors];
export type ListCollectionsV1SkillCollectionsGetResponses = {
    /**
     * Response List Collections V1 Skill Collections  Get
     *
     * Successful Response
     */
    200: Array<CollectionSummaryResponse>;
};
export type ListCollectionsV1SkillCollectionsGetResponse = ListCollectionsV1SkillCollectionsGetResponses[keyof ListCollectionsV1SkillCollectionsGetResponses];
export type CreateCollectionV1SkillCollectionsPostData = {
    body: CollectionCreateRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/skill-collections/';
};
export type CreateCollectionV1SkillCollectionsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateCollectionV1SkillCollectionsPostError = CreateCollectionV1SkillCollectionsPostErrors[keyof CreateCollectionV1SkillCollectionsPostErrors];
export type CreateCollectionV1SkillCollectionsPostResponses = {
    /**
     * Successful Response
     */
    201: CollectionSummaryResponse;
};
export type CreateCollectionV1SkillCollectionsPostResponse = CreateCollectionV1SkillCollectionsPostResponses[keyof CreateCollectionV1SkillCollectionsPostResponses];
export type DeleteCollectionV1SkillCollectionsCollectionIdDeleteData = {
    body?: never;
    path: {
        /**
         * Collection Id
         */
        collection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/skill-collections/{collection_id}';
};
export type DeleteCollectionV1SkillCollectionsCollectionIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteCollectionV1SkillCollectionsCollectionIdDeleteError = DeleteCollectionV1SkillCollectionsCollectionIdDeleteErrors[keyof DeleteCollectionV1SkillCollectionsCollectionIdDeleteErrors];
export type DeleteCollectionV1SkillCollectionsCollectionIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeleteCollectionV1SkillCollectionsCollectionIdDeleteResponse = DeleteCollectionV1SkillCollectionsCollectionIdDeleteResponses[keyof DeleteCollectionV1SkillCollectionsCollectionIdDeleteResponses];
export type GetCollectionV1SkillCollectionsCollectionIdGetData = {
    body?: never;
    path: {
        /**
         * Collection Id
         */
        collection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/skill-collections/{collection_id}';
};
export type GetCollectionV1SkillCollectionsCollectionIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetCollectionV1SkillCollectionsCollectionIdGetError = GetCollectionV1SkillCollectionsCollectionIdGetErrors[keyof GetCollectionV1SkillCollectionsCollectionIdGetErrors];
export type GetCollectionV1SkillCollectionsCollectionIdGetResponses = {
    /**
     * Successful Response
     */
    200: CollectionDetailResponse;
};
export type GetCollectionV1SkillCollectionsCollectionIdGetResponse = GetCollectionV1SkillCollectionsCollectionIdGetResponses[keyof GetCollectionV1SkillCollectionsCollectionIdGetResponses];
export type UpdateCollectionV1SkillCollectionsCollectionIdPutData = {
    body: CollectionUpdateRequest;
    path: {
        /**
         * Collection Id
         */
        collection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/skill-collections/{collection_id}';
};
export type UpdateCollectionV1SkillCollectionsCollectionIdPutErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateCollectionV1SkillCollectionsCollectionIdPutError = UpdateCollectionV1SkillCollectionsCollectionIdPutErrors[keyof UpdateCollectionV1SkillCollectionsCollectionIdPutErrors];
export type UpdateCollectionV1SkillCollectionsCollectionIdPutResponses = {
    /**
     * Successful Response
     */
    200: CollectionSummaryResponse;
};
export type UpdateCollectionV1SkillCollectionsCollectionIdPutResponse = UpdateCollectionV1SkillCollectionsCollectionIdPutResponses[keyof UpdateCollectionV1SkillCollectionsCollectionIdPutResponses];
export type AddSkillToCollectionV1SkillCollectionsCollectionIdSkillsPostData = {
    body: AddSkillRequest;
    path: {
        /**
         * Collection Id
         */
        collection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/skill-collections/{collection_id}/skills';
};
export type AddSkillToCollectionV1SkillCollectionsCollectionIdSkillsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type AddSkillToCollectionV1SkillCollectionsCollectionIdSkillsPostError = AddSkillToCollectionV1SkillCollectionsCollectionIdSkillsPostErrors[keyof AddSkillToCollectionV1SkillCollectionsCollectionIdSkillsPostErrors];
export type AddSkillToCollectionV1SkillCollectionsCollectionIdSkillsPostResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type AddSkillToCollectionV1SkillCollectionsCollectionIdSkillsPostResponse = AddSkillToCollectionV1SkillCollectionsCollectionIdSkillsPostResponses[keyof AddSkillToCollectionV1SkillCollectionsCollectionIdSkillsPostResponses];
export type RemoveSkillFromCollectionV1SkillCollectionsCollectionIdSkillsSkillIdDeleteData = {
    body?: never;
    path: {
        /**
         * Collection Id
         */
        collection_id: string;
        /**
         * Skill Id
         */
        skill_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/skill-collections/{collection_id}/skills/{skill_id}';
};
export type RemoveSkillFromCollectionV1SkillCollectionsCollectionIdSkillsSkillIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RemoveSkillFromCollectionV1SkillCollectionsCollectionIdSkillsSkillIdDeleteError = RemoveSkillFromCollectionV1SkillCollectionsCollectionIdSkillsSkillIdDeleteErrors[keyof RemoveSkillFromCollectionV1SkillCollectionsCollectionIdSkillsSkillIdDeleteErrors];
export type RemoveSkillFromCollectionV1SkillCollectionsCollectionIdSkillsSkillIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type RemoveSkillFromCollectionV1SkillCollectionsCollectionIdSkillsSkillIdDeleteResponse = RemoveSkillFromCollectionV1SkillCollectionsCollectionIdSkillsSkillIdDeleteResponses[keyof RemoveSkillFromCollectionV1SkillCollectionsCollectionIdSkillsSkillIdDeleteResponses];
export type ListSkillsV1SkillsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Source Type
         *
         * Filter by source type
         */
        source_type?: string | null;
        /**
         * Network Scope
         *
         * Filter by network scope
         */
        network_scope?: string | null;
        /**
         * From Registry
         *
         * Filter registry-created skills
         */
        from_registry?: boolean | null;
        /**
         * Include Catalog
         *
         * Merge in catalog skills not installed in the workspace
         */
        include_catalog?: boolean;
        /**
         * Page
         */
        page?: number;
        /**
         * Page Size
         */
        page_size?: number;
        /**
         * Search
         */
        search?: string | null;
    };
    url: '/v1/workspaces/{workspace}/skills';
};
export type ListSkillsV1SkillsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListSkillsV1SkillsGetError = ListSkillsV1SkillsGetErrors[keyof ListSkillsV1SkillsGetErrors];
export type ListSkillsV1SkillsGetResponses = {
    /**
     * Successful Response
     */
    200: PaginatedResponseSkillResponse;
};
export type ListSkillsV1SkillsGetResponse = ListSkillsV1SkillsGetResponses[keyof ListSkillsV1SkillsGetResponses];
export type CreateSkillV1SkillsPostData = {
    body: SkillCreateRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/skills';
};
export type CreateSkillV1SkillsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateSkillV1SkillsPostError = CreateSkillV1SkillsPostErrors[keyof CreateSkillV1SkillsPostErrors];
export type CreateSkillV1SkillsPostResponses = {
    /**
     * Successful Response
     */
    200: SkillResponse;
};
export type CreateSkillV1SkillsPostResponse = CreateSkillV1SkillsPostResponses[keyof CreateSkillV1SkillsPostResponses];
export type UpdateAllSkillsV1SkillsUpdateAllPostData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/skills/update-all';
};
export type UpdateAllSkillsV1SkillsUpdateAllPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateAllSkillsV1SkillsUpdateAllPostError = UpdateAllSkillsV1SkillsUpdateAllPostErrors[keyof UpdateAllSkillsV1SkillsUpdateAllPostErrors];
export type UpdateAllSkillsV1SkillsUpdateAllPostResponses = {
    /**
     * Successful Response
     */
    200: SkillUpdateAllResponse;
};
export type UpdateAllSkillsV1SkillsUpdateAllPostResponse = UpdateAllSkillsV1SkillsUpdateAllPostResponses[keyof UpdateAllSkillsV1SkillsUpdateAllPostResponses];
export type UploadSkillV1SkillsUploadPostData = {
    body: BodyUploadSkillV1SkillsUploadPost;
    path?: never;
    query?: {
        /**
         * Name
         */
        name?: string | null;
        /**
         * Description
         */
        description?: string | null;
    };
    url: '/v1/workspaces/{workspace}/skills/upload';
};
export type UploadSkillV1SkillsUploadPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UploadSkillV1SkillsUploadPostError = UploadSkillV1SkillsUploadPostErrors[keyof UploadSkillV1SkillsUploadPostErrors];
export type UploadSkillV1SkillsUploadPostResponses = {
    /**
     * Successful Response
     */
    200: SkillResponse;
};
export type UploadSkillV1SkillsUploadPostResponse = UploadSkillV1SkillsUploadPostResponses[keyof UploadSkillV1SkillsUploadPostResponses];
export type DeleteSkillV1SkillsSkillIdDeleteData = {
    body?: never;
    path: {
        /**
         * Skill Id
         */
        skill_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/skills/{skill_id}';
};
export type DeleteSkillV1SkillsSkillIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteSkillV1SkillsSkillIdDeleteError = DeleteSkillV1SkillsSkillIdDeleteErrors[keyof DeleteSkillV1SkillsSkillIdDeleteErrors];
export type DeleteSkillV1SkillsSkillIdDeleteResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type GetSkillV1SkillsSkillIdGetData = {
    body?: never;
    path: {
        /**
         * Skill Id
         */
        skill_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/skills/{skill_id}';
};
export type GetSkillV1SkillsSkillIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetSkillV1SkillsSkillIdGetError = GetSkillV1SkillsSkillIdGetErrors[keyof GetSkillV1SkillsSkillIdGetErrors];
export type GetSkillV1SkillsSkillIdGetResponses = {
    /**
     * Successful Response
     */
    200: SkillResponse;
};
export type GetSkillV1SkillsSkillIdGetResponse = GetSkillV1SkillsSkillIdGetResponses[keyof GetSkillV1SkillsSkillIdGetResponses];
export type UpdateSkillV1SkillsSkillIdPutData = {
    body: SkillUpdateRequest;
    path: {
        /**
         * Skill Id
         */
        skill_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/skills/{skill_id}';
};
export type UpdateSkillV1SkillsSkillIdPutErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateSkillV1SkillsSkillIdPutError = UpdateSkillV1SkillsSkillIdPutErrors[keyof UpdateSkillV1SkillsSkillIdPutErrors];
export type UpdateSkillV1SkillsSkillIdPutResponses = {
    /**
     * Successful Response
     */
    200: SkillResponse;
};
export type UpdateSkillV1SkillsSkillIdPutResponse = UpdateSkillV1SkillsSkillIdPutResponses[keyof UpdateSkillV1SkillsSkillIdPutResponses];
export type GetSkillContentV1SkillsSkillIdContentGetData = {
    body?: never;
    path: {
        /**
         * Skill Id
         */
        skill_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/skills/{skill_id}/content';
};
export type GetSkillContentV1SkillsSkillIdContentGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetSkillContentV1SkillsSkillIdContentGetError = GetSkillContentV1SkillsSkillIdContentGetErrors[keyof GetSkillContentV1SkillsSkillIdContentGetErrors];
export type GetSkillContentV1SkillsSkillIdContentGetResponses = {
    /**
     * Successful Response
     */
    200: SkillContentResponse;
};
export type GetSkillContentV1SkillsSkillIdContentGetResponse = GetSkillContentV1SkillsSkillIdContentGetResponses[keyof GetSkillContentV1SkillsSkillIdContentGetResponses];
export type ListSkillFilesV1SkillsSkillIdFilesGetData = {
    body?: never;
    path: {
        /**
         * Skill Id
         */
        skill_id: string;
    };
    query?: {
        /**
         * Include Urls
         */
        include_urls?: boolean;
    };
    url: '/v1/workspaces/{workspace}/skills/{skill_id}/files';
};
export type ListSkillFilesV1SkillsSkillIdFilesGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListSkillFilesV1SkillsSkillIdFilesGetError = ListSkillFilesV1SkillsSkillIdFilesGetErrors[keyof ListSkillFilesV1SkillsSkillIdFilesGetErrors];
export type ListSkillFilesV1SkillsSkillIdFilesGetResponses = {
    /**
     * Successful Response
     */
    200: SkillFilesResponse;
};
export type ListSkillFilesV1SkillsSkillIdFilesGetResponse = ListSkillFilesV1SkillsSkillIdFilesGetResponses[keyof ListSkillFilesV1SkillsSkillIdFilesGetResponses];
export type GetSkillFileV1SkillsSkillIdFilesPathGetData = {
    body?: never;
    path: {
        /**
         * Skill Id
         */
        skill_id: string;
        /**
         * Path
         */
        path: string;
    };
    query?: {
        /**
         * Redirect
         */
        redirect?: boolean;
    };
    url: '/v1/workspaces/{workspace}/skills/{skill_id}/files/{path}';
};
export type GetSkillFileV1SkillsSkillIdFilesPathGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetSkillFileV1SkillsSkillIdFilesPathGetError = GetSkillFileV1SkillsSkillIdFilesPathGetErrors[keyof GetSkillFileV1SkillsSkillIdFilesPathGetErrors];
export type GetSkillFileV1SkillsSkillIdFilesPathGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type FlattenSkillMembersV1SkillsSkillIdFlattenGetData = {
    body?: never;
    path: {
        /**
         * Skill Id
         */
        skill_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/skills/{skill_id}/flatten';
};
export type FlattenSkillMembersV1SkillsSkillIdFlattenGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type FlattenSkillMembersV1SkillsSkillIdFlattenGetError = FlattenSkillMembersV1SkillsSkillIdFlattenGetErrors[keyof FlattenSkillMembersV1SkillsSkillIdFlattenGetErrors];
export type FlattenSkillMembersV1SkillsSkillIdFlattenGetResponses = {
    /**
     * Response Flatten Skill Members V1 Skills  Skill Id  Flatten Get
     *
     * Successful Response
     */
    200: Array<string>;
};
export type FlattenSkillMembersV1SkillsSkillIdFlattenGetResponse = FlattenSkillMembersV1SkillsSkillIdFlattenGetResponses[keyof FlattenSkillMembersV1SkillsSkillIdFlattenGetResponses];
export type InstallSkillV1SkillsSkillIdInstallPostData = {
    body?: never;
    path: {
        /**
         * Skill Id
         */
        skill_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/skills/{skill_id}/install';
};
export type InstallSkillV1SkillsSkillIdInstallPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type InstallSkillV1SkillsSkillIdInstallPostError = InstallSkillV1SkillsSkillIdInstallPostErrors[keyof InstallSkillV1SkillsSkillIdInstallPostErrors];
export type InstallSkillV1SkillsSkillIdInstallPostResponses = {
    /**
     * Successful Response
     */
    200: SkillResponse;
};
export type InstallSkillV1SkillsSkillIdInstallPostResponse = InstallSkillV1SkillsSkillIdInstallPostResponses[keyof InstallSkillV1SkillsSkillIdInstallPostResponses];
export type ListSkillMembersV1SkillsSkillIdMembersGetData = {
    body?: never;
    path: {
        /**
         * Skill Id
         */
        skill_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/skills/{skill_id}/members';
};
export type ListSkillMembersV1SkillsSkillIdMembersGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListSkillMembersV1SkillsSkillIdMembersGetError = ListSkillMembersV1SkillsSkillIdMembersGetErrors[keyof ListSkillMembersV1SkillsSkillIdMembersGetErrors];
export type ListSkillMembersV1SkillsSkillIdMembersGetResponses = {
    /**
     * Response List Skill Members V1 Skills  Skill Id  Members Get
     *
     * Successful Response
     */
    200: Array<SkillMemberResponse>;
};
export type ListSkillMembersV1SkillsSkillIdMembersGetResponse = ListSkillMembersV1SkillsSkillIdMembersGetResponses[keyof ListSkillMembersV1SkillsSkillIdMembersGetResponses];
export type AddSkillMemberV1SkillsSkillIdMembersPostData = {
    body: SkillMemberAddRequest;
    path: {
        /**
         * Skill Id
         */
        skill_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/skills/{skill_id}/members';
};
export type AddSkillMemberV1SkillsSkillIdMembersPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type AddSkillMemberV1SkillsSkillIdMembersPostError = AddSkillMemberV1SkillsSkillIdMembersPostErrors[keyof AddSkillMemberV1SkillsSkillIdMembersPostErrors];
export type AddSkillMemberV1SkillsSkillIdMembersPostResponses = {
    /**
     * Successful Response
     */
    200: SkillMemberResponse;
};
export type AddSkillMemberV1SkillsSkillIdMembersPostResponse = AddSkillMemberV1SkillsSkillIdMembersPostResponses[keyof AddSkillMemberV1SkillsSkillIdMembersPostResponses];
export type RemoveSkillMemberV1SkillsSkillIdMembersChildSkillIdDeleteData = {
    body?: never;
    path: {
        /**
         * Skill Id
         */
        skill_id: string;
        /**
         * Child Skill Id
         */
        child_skill_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/skills/{skill_id}/members/{child_skill_id}';
};
export type RemoveSkillMemberV1SkillsSkillIdMembersChildSkillIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RemoveSkillMemberV1SkillsSkillIdMembersChildSkillIdDeleteError = RemoveSkillMemberV1SkillsSkillIdMembersChildSkillIdDeleteErrors[keyof RemoveSkillMemberV1SkillsSkillIdMembersChildSkillIdDeleteErrors];
export type RemoveSkillMemberV1SkillsSkillIdMembersChildSkillIdDeleteResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type UpdateInstalledSkillV1SkillsSkillIdUpdatePostData = {
    body?: never;
    path: {
        /**
         * Skill Id
         */
        skill_id: string;
    };
    query?: {
        /**
         * Discard Changes
         *
         * Update a skill edited in this workspace, discarding the edit
         */
        discard_changes?: boolean;
    };
    url: '/v1/workspaces/{workspace}/skills/{skill_id}/update';
};
export type UpdateInstalledSkillV1SkillsSkillIdUpdatePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateInstalledSkillV1SkillsSkillIdUpdatePostError = UpdateInstalledSkillV1SkillsSkillIdUpdatePostErrors[keyof UpdateInstalledSkillV1SkillsSkillIdUpdatePostErrors];
export type UpdateInstalledSkillV1SkillsSkillIdUpdatePostResponses = {
    /**
     * Successful Response
     */
    200: SkillResponse;
};
export type UpdateInstalledSkillV1SkillsSkillIdUpdatePostResponse = UpdateInstalledSkillV1SkillsSkillIdUpdatePostResponses[keyof UpdateInstalledSkillV1SkillsSkillIdUpdatePostResponses];
export type ListSkillVersionsV1SkillsSkillIdVersionsGetData = {
    body?: never;
    path: {
        /**
         * Skill Id
         */
        skill_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/skills/{skill_id}/versions';
};
export type ListSkillVersionsV1SkillsSkillIdVersionsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListSkillVersionsV1SkillsSkillIdVersionsGetError = ListSkillVersionsV1SkillsSkillIdVersionsGetErrors[keyof ListSkillVersionsV1SkillsSkillIdVersionsGetErrors];
export type ListSkillVersionsV1SkillsSkillIdVersionsGetResponses = {
    /**
     * Response List Skill Versions V1 Skills  Skill Id  Versions Get
     *
     * Successful Response
     */
    200: Array<SkillVersionResponse>;
};
export type ListSkillVersionsV1SkillsSkillIdVersionsGetResponse = ListSkillVersionsV1SkillsSkillIdVersionsGetResponses[keyof ListSkillVersionsV1SkillsSkillIdVersionsGetResponses];
export type RollbackSkillV1SkillsSkillIdVersionsVersionIdRollbackPostData = {
    body?: never;
    path: {
        /**
         * Skill Id
         */
        skill_id: string;
        /**
         * Version Id
         */
        version_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/skills/{skill_id}/versions/{version_id}/rollback';
};
export type RollbackSkillV1SkillsSkillIdVersionsVersionIdRollbackPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RollbackSkillV1SkillsSkillIdVersionsVersionIdRollbackPostError = RollbackSkillV1SkillsSkillIdVersionsVersionIdRollbackPostErrors[keyof RollbackSkillV1SkillsSkillIdVersionsVersionIdRollbackPostErrors];
export type RollbackSkillV1SkillsSkillIdVersionsVersionIdRollbackPostResponses = {
    /**
     * Successful Response
     */
    200: SkillResponse;
};
export type RollbackSkillV1SkillsSkillIdVersionsVersionIdRollbackPostResponse = RollbackSkillV1SkillsSkillIdVersionsVersionIdRollbackPostResponses[keyof RollbackSkillV1SkillsSkillIdVersionsVersionIdRollbackPostResponses];
export type ListStreamsV1StreamsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Limit
         */
        limit?: number;
        /**
         * Offset
         */
        offset?: number;
    };
    url: '/v1/workspaces/{workspace}/streams/';
};
export type ListStreamsV1StreamsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListStreamsV1StreamsGetError = ListStreamsV1StreamsGetErrors[keyof ListStreamsV1StreamsGetErrors];
export type ListStreamsV1StreamsGetResponses = {
    /**
     * Response List Streams V1 Streams  Get
     *
     * Successful Response
     */
    200: Array<StreamResponse>;
};
export type ListStreamsV1StreamsGetResponse = ListStreamsV1StreamsGetResponses[keyof ListStreamsV1StreamsGetResponses];
export type CreateStreamV1StreamsPostData = {
    body: StreamCreate;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/streams/';
};
export type CreateStreamV1StreamsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateStreamV1StreamsPostError = CreateStreamV1StreamsPostErrors[keyof CreateStreamV1StreamsPostErrors];
export type CreateStreamV1StreamsPostResponses = {
    /**
     * Successful Response
     */
    201: StreamResponse;
};
export type CreateStreamV1StreamsPostResponse = CreateStreamV1StreamsPostResponses[keyof CreateStreamV1StreamsPostResponses];
export type ListWorkspaceEventsV1StreamsEventsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Before
         *
         * Newest first, before this sequence.
         */
        before?: number | null;
        /**
         * Limit
         */
        limit?: number;
        /**
         * Stream Id
         */
        stream_id?: string | null;
        /**
         * Source Id
         *
         * Only events from this source.
         */
        source_id?: string | null;
        /**
         * Source Type
         */
        source_type?: string | null;
        /**
         * Kind
         *
         * An event kind, or a prefix ending in .* (order.*).
         */
        kind?: string | null;
        /**
         * Sender
         */
        sender?: string | null;
        /**
         * Session Key
         */
        session_key?: string | null;
        /**
         * Result
         *
         * What the platform did with it.
         */
        result?: ProcessingStatus | null;
        /**
         * Since
         *
         * Received at or after.
         */
        since?: string | null;
        /**
         * Until
         *
         * Received before.
         */
        until?: string | null;
        /**
         * Platform
         *
         * False leaves out the platform's own events (source type platform); the first page's counts still include them.
         */
        platform?: boolean;
    };
    url: '/v1/workspaces/{workspace}/streams/events';
};
export type ListWorkspaceEventsV1StreamsEventsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListWorkspaceEventsV1StreamsEventsGetError = ListWorkspaceEventsV1StreamsEventsGetErrors[keyof ListWorkspaceEventsV1StreamsEventsGetErrors];
export type ListWorkspaceEventsV1StreamsEventsGetResponses = {
    /**
     * Successful Response
     */
    200: WorkspaceEventPage;
};
export type ListWorkspaceEventsV1StreamsEventsGetResponse = ListWorkspaceEventsV1StreamsEventsGetResponses[keyof ListWorkspaceEventsV1StreamsEventsGetResponses];
export type StreamWorkspaceEventsV1StreamsEventsLiveGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Stream Id
         */
        stream_id?: string | null;
        /**
         * Source Id
         *
         * Only events from this source.
         */
        source_id?: string | null;
        /**
         * Source Type
         */
        source_type?: string | null;
        /**
         * Kind
         *
         * An event kind, or a prefix ending in .* (order.*).
         */
        kind?: string | null;
        /**
         * Sender
         */
        sender?: string | null;
        /**
         * Session Key
         */
        session_key?: string | null;
        /**
         * Result
         *
         * What the platform did with it.
         */
        result?: ProcessingStatus | null;
        /**
         * Since
         *
         * Received at or after.
         */
        since?: string | null;
        /**
         * Until
         *
         * Received before.
         */
        until?: string | null;
        /**
         * Platform
         *
         * False leaves out the platform's own events (source type platform); the first page's counts still include them.
         */
        platform?: boolean;
    };
    url: '/v1/workspaces/{workspace}/streams/events/live';
};
export type StreamWorkspaceEventsV1StreamsEventsLiveGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type StreamWorkspaceEventsV1StreamsEventsLiveGetError = StreamWorkspaceEventsV1StreamsEventsLiveGetErrors[keyof StreamWorkspaceEventsV1StreamsEventsLiveGetErrors];
export type StreamWorkspaceEventsV1StreamsEventsLiveGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type GetEventByIdV1StreamsEventsEventIdGetData = {
    body?: never;
    path: {
        /**
         * Event Id
         */
        event_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/streams/events/{event_id}';
};
export type GetEventByIdV1StreamsEventsEventIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetEventByIdV1StreamsEventsEventIdGetError = GetEventByIdV1StreamsEventsEventIdGetErrors[keyof GetEventByIdV1StreamsEventsEventIdGetErrors];
export type GetEventByIdV1StreamsEventsEventIdGetResponses = {
    /**
     * Successful Response
     */
    200: StreamEventDetailResponse;
};
export type GetEventByIdV1StreamsEventsEventIdGetResponse = GetEventByIdV1StreamsEventsEventIdGetResponses[keyof GetEventByIdV1StreamsEventsEventIdGetResponses];
export type ListSourceTypesV1StreamsSourceTypesGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/streams/source-types';
};
export type ListSourceTypesV1StreamsSourceTypesGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListSourceTypesV1StreamsSourceTypesGetError = ListSourceTypesV1StreamsSourceTypesGetErrors[keyof ListSourceTypesV1StreamsSourceTypesGetErrors];
export type ListSourceTypesV1StreamsSourceTypesGetResponses = {
    /**
     * Response List Source Types V1 Streams Source Types Get
     *
     * Successful Response
     */
    200: Array<SourceTypeResponse>;
};
export type ListSourceTypesV1StreamsSourceTypesGetResponse = ListSourceTypesV1StreamsSourceTypesGetResponses[keyof ListSourceTypesV1StreamsSourceTypesGetResponses];
export type DeleteStreamV1StreamsStreamIdDeleteData = {
    body?: never;
    path: {
        /**
         * Stream Id
         */
        stream_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/streams/{stream_id}';
};
export type DeleteStreamV1StreamsStreamIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteStreamV1StreamsStreamIdDeleteError = DeleteStreamV1StreamsStreamIdDeleteErrors[keyof DeleteStreamV1StreamsStreamIdDeleteErrors];
export type DeleteStreamV1StreamsStreamIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeleteStreamV1StreamsStreamIdDeleteResponse = DeleteStreamV1StreamsStreamIdDeleteResponses[keyof DeleteStreamV1StreamsStreamIdDeleteResponses];
export type GetStreamV1StreamsStreamIdGetData = {
    body?: never;
    path: {
        /**
         * Stream Id
         */
        stream_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/streams/{stream_id}';
};
export type GetStreamV1StreamsStreamIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetStreamV1StreamsStreamIdGetError = GetStreamV1StreamsStreamIdGetErrors[keyof GetStreamV1StreamsStreamIdGetErrors];
export type GetStreamV1StreamsStreamIdGetResponses = {
    /**
     * Successful Response
     */
    200: StreamResponse;
};
export type GetStreamV1StreamsStreamIdGetResponse = GetStreamV1StreamsStreamIdGetResponses[keyof GetStreamV1StreamsStreamIdGetResponses];
export type ListEventsV1StreamsStreamIdEventsGetData = {
    body?: never;
    path: {
        /**
         * Stream Id
         */
        stream_id: string;
    };
    query?: {
        /**
         * After
         *
         * Oldest first, after this sequence.
         */
        after?: number | null;
        /**
         * Before
         *
         * Newest first, before this sequence.
         */
        before?: number | null;
        /**
         * Limit
         */
        limit?: number;
    };
    url: '/v1/workspaces/{workspace}/streams/{stream_id}/events';
};
export type ListEventsV1StreamsStreamIdEventsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListEventsV1StreamsStreamIdEventsGetError = ListEventsV1StreamsStreamIdEventsGetErrors[keyof ListEventsV1StreamsStreamIdEventsGetErrors];
export type ListEventsV1StreamsStreamIdEventsGetResponses = {
    /**
     * Successful Response
     */
    200: StreamEventPage;
};
export type ListEventsV1StreamsStreamIdEventsGetResponse = ListEventsV1StreamsStreamIdEventsGetResponses[keyof ListEventsV1StreamsStreamIdEventsGetResponses];
export type GetEventV1StreamsStreamIdEventsSequenceGetData = {
    body?: never;
    path: {
        /**
         * Stream Id
         */
        stream_id: string;
        /**
         * Sequence
         */
        sequence: number;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/streams/{stream_id}/events/{sequence}';
};
export type GetEventV1StreamsStreamIdEventsSequenceGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetEventV1StreamsStreamIdEventsSequenceGetError = GetEventV1StreamsStreamIdEventsSequenceGetErrors[keyof GetEventV1StreamsStreamIdEventsSequenceGetErrors];
export type GetEventV1StreamsStreamIdEventsSequenceGetResponses = {
    /**
     * Successful Response
     */
    200: StreamEventDetailResponse;
};
export type GetEventV1StreamsStreamIdEventsSequenceGetResponse = GetEventV1StreamsStreamIdEventsSequenceGetResponses[keyof GetEventV1StreamsStreamIdEventsSequenceGetResponses];
export type CreateForwardV1StreamsStreamIdForwardsPostData = {
    body: ForwardCreate;
    path: {
        /**
         * Stream Id
         */
        stream_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/streams/{stream_id}/forwards';
};
export type CreateForwardV1StreamsStreamIdForwardsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateForwardV1StreamsStreamIdForwardsPostError = CreateForwardV1StreamsStreamIdForwardsPostErrors[keyof CreateForwardV1StreamsStreamIdForwardsPostErrors];
export type CreateForwardV1StreamsStreamIdForwardsPostResponses = {
    /**
     * Successful Response
     */
    201: SubscriptionResponse;
};
export type CreateForwardV1StreamsStreamIdForwardsPostResponse = CreateForwardV1StreamsStreamIdForwardsPostResponses[keyof CreateForwardV1StreamsStreamIdForwardsPostResponses];
export type CreateProcessorV1StreamsStreamIdProcessorsPostData = {
    body: ProcessorCreate;
    path: {
        /**
         * Stream Id
         */
        stream_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/streams/{stream_id}/processors';
};
export type CreateProcessorV1StreamsStreamIdProcessorsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateProcessorV1StreamsStreamIdProcessorsPostError = CreateProcessorV1StreamsStreamIdProcessorsPostErrors[keyof CreateProcessorV1StreamsStreamIdProcessorsPostErrors];
export type CreateProcessorV1StreamsStreamIdProcessorsPostResponses = {
    /**
     * Successful Response
     */
    201: SubscriptionResponse;
};
export type CreateProcessorV1StreamsStreamIdProcessorsPostResponse = CreateProcessorV1StreamsStreamIdProcessorsPostResponses[keyof CreateProcessorV1StreamsStreamIdProcessorsPostResponses];
export type DeleteProcessorV1StreamsStreamIdProcessorsSubscriptionIdDeleteData = {
    body?: never;
    path: {
        /**
         * Stream Id
         */
        stream_id: string;
        /**
         * Subscription Id
         */
        subscription_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/streams/{stream_id}/processors/{subscription_id}';
};
export type DeleteProcessorV1StreamsStreamIdProcessorsSubscriptionIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteProcessorV1StreamsStreamIdProcessorsSubscriptionIdDeleteError = DeleteProcessorV1StreamsStreamIdProcessorsSubscriptionIdDeleteErrors[keyof DeleteProcessorV1StreamsStreamIdProcessorsSubscriptionIdDeleteErrors];
export type DeleteProcessorV1StreamsStreamIdProcessorsSubscriptionIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeleteProcessorV1StreamsStreamIdProcessorsSubscriptionIdDeleteResponse = DeleteProcessorV1StreamsStreamIdProcessorsSubscriptionIdDeleteResponses[keyof DeleteProcessorV1StreamsStreamIdProcessorsSubscriptionIdDeleteResponses];
export type UpdateProcessorV1StreamsStreamIdProcessorsSubscriptionIdPatchData = {
    body: ProcessorUpdate;
    path: {
        /**
         * Stream Id
         */
        stream_id: string;
        /**
         * Subscription Id
         */
        subscription_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/streams/{stream_id}/processors/{subscription_id}';
};
export type UpdateProcessorV1StreamsStreamIdProcessorsSubscriptionIdPatchErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateProcessorV1StreamsStreamIdProcessorsSubscriptionIdPatchError = UpdateProcessorV1StreamsStreamIdProcessorsSubscriptionIdPatchErrors[keyof UpdateProcessorV1StreamsStreamIdProcessorsSubscriptionIdPatchErrors];
export type UpdateProcessorV1StreamsStreamIdProcessorsSubscriptionIdPatchResponses = {
    /**
     * Successful Response
     */
    200: SubscriptionResponse;
};
export type UpdateProcessorV1StreamsStreamIdProcessorsSubscriptionIdPatchResponse = UpdateProcessorV1StreamsStreamIdProcessorsSubscriptionIdPatchResponses[keyof UpdateProcessorV1StreamsStreamIdProcessorsSubscriptionIdPatchResponses];
export type ListSourcesV1StreamsStreamIdSourcesGetData = {
    body?: never;
    path: {
        /**
         * Stream Id
         */
        stream_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/streams/{stream_id}/sources';
};
export type ListSourcesV1StreamsStreamIdSourcesGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListSourcesV1StreamsStreamIdSourcesGetError = ListSourcesV1StreamsStreamIdSourcesGetErrors[keyof ListSourcesV1StreamsStreamIdSourcesGetErrors];
export type ListSourcesV1StreamsStreamIdSourcesGetResponses = {
    /**
     * Response List Sources V1 Streams  Stream Id  Sources Get
     *
     * Successful Response
     */
    200: Array<StreamSourceResponse>;
};
export type ListSourcesV1StreamsStreamIdSourcesGetResponse = ListSourcesV1StreamsStreamIdSourcesGetResponses[keyof ListSourcesV1StreamsStreamIdSourcesGetResponses];
export type AddSourceV1StreamsStreamIdSourcesPostData = {
    body: SourceCreate;
    path: {
        /**
         * Stream Id
         */
        stream_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/streams/{stream_id}/sources';
};
export type AddSourceV1StreamsStreamIdSourcesPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type AddSourceV1StreamsStreamIdSourcesPostError = AddSourceV1StreamsStreamIdSourcesPostErrors[keyof AddSourceV1StreamsStreamIdSourcesPostErrors];
export type AddSourceV1StreamsStreamIdSourcesPostResponses = {
    /**
     * Successful Response
     */
    201: SourceCreated;
};
export type AddSourceV1StreamsStreamIdSourcesPostResponse = AddSourceV1StreamsStreamIdSourcesPostResponses[keyof AddSourceV1StreamsStreamIdSourcesPostResponses];
export type DeleteSourceV1StreamsStreamIdSourcesSourceIdDeleteData = {
    body?: never;
    path: {
        /**
         * Stream Id
         */
        stream_id: string;
        /**
         * Source Id
         */
        source_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/streams/{stream_id}/sources/{source_id}';
};
export type DeleteSourceV1StreamsStreamIdSourcesSourceIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteSourceV1StreamsStreamIdSourcesSourceIdDeleteError = DeleteSourceV1StreamsStreamIdSourcesSourceIdDeleteErrors[keyof DeleteSourceV1StreamsStreamIdSourcesSourceIdDeleteErrors];
export type DeleteSourceV1StreamsStreamIdSourcesSourceIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeleteSourceV1StreamsStreamIdSourcesSourceIdDeleteResponse = DeleteSourceV1StreamsStreamIdSourcesSourceIdDeleteResponses[keyof DeleteSourceV1StreamsStreamIdSourcesSourceIdDeleteResponses];
export type PatchSourceV1StreamsStreamIdSourcesSourceIdPatchData = {
    body: SourceUpdate;
    path: {
        /**
         * Stream Id
         */
        stream_id: string;
        /**
         * Source Id
         */
        source_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/streams/{stream_id}/sources/{source_id}';
};
export type PatchSourceV1StreamsStreamIdSourcesSourceIdPatchErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type PatchSourceV1StreamsStreamIdSourcesSourceIdPatchError = PatchSourceV1StreamsStreamIdSourcesSourceIdPatchErrors[keyof PatchSourceV1StreamsStreamIdSourcesSourceIdPatchErrors];
export type PatchSourceV1StreamsStreamIdSourcesSourceIdPatchResponses = {
    /**
     * Successful Response
     */
    200: StreamSourceResponse;
};
export type PatchSourceV1StreamsStreamIdSourcesSourceIdPatchResponse = PatchSourceV1StreamsStreamIdSourcesSourceIdPatchResponses[keyof PatchSourceV1StreamsStreamIdSourcesSourceIdPatchResponses];
export type ResumeSourceV1StreamsStreamIdSourcesSourceIdResumePostData = {
    body?: never;
    path: {
        /**
         * Stream Id
         */
        stream_id: string;
        /**
         * Source Id
         */
        source_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/streams/{stream_id}/sources/{source_id}/resume';
};
export type ResumeSourceV1StreamsStreamIdSourcesSourceIdResumePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ResumeSourceV1StreamsStreamIdSourcesSourceIdResumePostError = ResumeSourceV1StreamsStreamIdSourcesSourceIdResumePostErrors[keyof ResumeSourceV1StreamsStreamIdSourcesSourceIdResumePostErrors];
export type ResumeSourceV1StreamsStreamIdSourcesSourceIdResumePostResponses = {
    /**
     * Successful Response
     */
    200: StreamSourceResponse;
};
export type ResumeSourceV1StreamsStreamIdSourcesSourceIdResumePostResponse = ResumeSourceV1StreamsStreamIdSourcesSourceIdResumePostResponses[keyof ResumeSourceV1StreamsStreamIdSourcesSourceIdResumePostResponses];
export type ListSubscriptionsV1StreamsStreamIdSubscriptionsGetData = {
    body?: never;
    path: {
        /**
         * Stream Id
         */
        stream_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/streams/{stream_id}/subscriptions';
};
export type ListSubscriptionsV1StreamsStreamIdSubscriptionsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListSubscriptionsV1StreamsStreamIdSubscriptionsGetError = ListSubscriptionsV1StreamsStreamIdSubscriptionsGetErrors[keyof ListSubscriptionsV1StreamsStreamIdSubscriptionsGetErrors];
export type ListSubscriptionsV1StreamsStreamIdSubscriptionsGetResponses = {
    /**
     * Response List Subscriptions V1 Streams  Stream Id  Subscriptions Get
     *
     * Successful Response
     */
    200: Array<SubscriptionResponse>;
};
export type ListSubscriptionsV1StreamsStreamIdSubscriptionsGetResponse = ListSubscriptionsV1StreamsStreamIdSubscriptionsGetResponses[keyof ListSubscriptionsV1StreamsStreamIdSubscriptionsGetResponses];
export type DeleteForwardV1StreamsStreamIdSubscriptionsSubscriptionIdDeleteData = {
    body?: never;
    path: {
        /**
         * Stream Id
         */
        stream_id: string;
        /**
         * Subscription Id
         */
        subscription_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/streams/{stream_id}/subscriptions/{subscription_id}';
};
export type DeleteForwardV1StreamsStreamIdSubscriptionsSubscriptionIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteForwardV1StreamsStreamIdSubscriptionsSubscriptionIdDeleteError = DeleteForwardV1StreamsStreamIdSubscriptionsSubscriptionIdDeleteErrors[keyof DeleteForwardV1StreamsStreamIdSubscriptionsSubscriptionIdDeleteErrors];
export type DeleteForwardV1StreamsStreamIdSubscriptionsSubscriptionIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeleteForwardV1StreamsStreamIdSubscriptionsSubscriptionIdDeleteResponse = DeleteForwardV1StreamsStreamIdSubscriptionsSubscriptionIdDeleteResponses[keyof DeleteForwardV1StreamsStreamIdSubscriptionsSubscriptionIdDeleteResponses];
export type ListOutcomesV1StreamsStreamIdSubscriptionsSubscriptionIdOutcomesGetData = {
    body?: never;
    path: {
        /**
         * Stream Id
         */
        stream_id: string;
        /**
         * Subscription Id
         */
        subscription_id: string;
    };
    query?: {
        /**
         * Limit
         */
        limit?: number;
    };
    url: '/v1/workspaces/{workspace}/streams/{stream_id}/subscriptions/{subscription_id}/outcomes';
};
export type ListOutcomesV1StreamsStreamIdSubscriptionsSubscriptionIdOutcomesGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListOutcomesV1StreamsStreamIdSubscriptionsSubscriptionIdOutcomesGetError = ListOutcomesV1StreamsStreamIdSubscriptionsSubscriptionIdOutcomesGetErrors[keyof ListOutcomesV1StreamsStreamIdSubscriptionsSubscriptionIdOutcomesGetErrors];
export type ListOutcomesV1StreamsStreamIdSubscriptionsSubscriptionIdOutcomesGetResponses = {
    /**
     * Response List Outcomes V1 Streams  Stream Id  Subscriptions  Subscription Id  Outcomes Get
     *
     * Successful Response
     */
    200: Array<OutcomeResponse>;
};
export type ListOutcomesV1StreamsStreamIdSubscriptionsSubscriptionIdOutcomesGetResponse = ListOutcomesV1StreamsStreamIdSubscriptionsSubscriptionIdOutcomesGetResponses[keyof ListOutcomesV1StreamsStreamIdSubscriptionsSubscriptionIdOutcomesGetResponses];
export type ListTaskDefinitionsV1TaskDefinitionsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Agent Id
         *
         * Only this agent's saved tasks
         */
        agent_id?: string | null;
        /**
         * Limit
         *
         * Most saved tasks to return
         */
        limit?: number;
    };
    url: '/v1/workspaces/{workspace}/task-definitions/';
};
export type ListTaskDefinitionsV1TaskDefinitionsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListTaskDefinitionsV1TaskDefinitionsGetError = ListTaskDefinitionsV1TaskDefinitionsGetErrors[keyof ListTaskDefinitionsV1TaskDefinitionsGetErrors];
export type ListTaskDefinitionsV1TaskDefinitionsGetResponses = {
    /**
     * Response List Task Definitions V1 Task Definitions  Get
     *
     * Successful Response
     */
    200: Array<TaskDefinitionResponse>;
};
export type ListTaskDefinitionsV1TaskDefinitionsGetResponse = ListTaskDefinitionsV1TaskDefinitionsGetResponses[keyof ListTaskDefinitionsV1TaskDefinitionsGetResponses];
export type CreateTaskDefinitionV1TaskDefinitionsPostData = {
    body: TaskDefinitionCreate;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/task-definitions/';
};
export type CreateTaskDefinitionV1TaskDefinitionsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateTaskDefinitionV1TaskDefinitionsPostError = CreateTaskDefinitionV1TaskDefinitionsPostErrors[keyof CreateTaskDefinitionV1TaskDefinitionsPostErrors];
export type CreateTaskDefinitionV1TaskDefinitionsPostResponses = {
    /**
     * Successful Response
     */
    201: TaskDefinitionResponse;
};
export type CreateTaskDefinitionV1TaskDefinitionsPostResponse = CreateTaskDefinitionV1TaskDefinitionsPostResponses[keyof CreateTaskDefinitionV1TaskDefinitionsPostResponses];
export type DeleteTaskDefinitionV1TaskDefinitionsDefinitionIdDeleteData = {
    body?: never;
    path: {
        /**
         * Definition Id
         */
        definition_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/task-definitions/{definition_id}';
};
export type DeleteTaskDefinitionV1TaskDefinitionsDefinitionIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteTaskDefinitionV1TaskDefinitionsDefinitionIdDeleteError = DeleteTaskDefinitionV1TaskDefinitionsDefinitionIdDeleteErrors[keyof DeleteTaskDefinitionV1TaskDefinitionsDefinitionIdDeleteErrors];
export type DeleteTaskDefinitionV1TaskDefinitionsDefinitionIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeleteTaskDefinitionV1TaskDefinitionsDefinitionIdDeleteResponse = DeleteTaskDefinitionV1TaskDefinitionsDefinitionIdDeleteResponses[keyof DeleteTaskDefinitionV1TaskDefinitionsDefinitionIdDeleteResponses];
export type GetTaskDefinitionV1TaskDefinitionsDefinitionIdGetData = {
    body?: never;
    path: {
        /**
         * Definition Id
         */
        definition_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/task-definitions/{definition_id}';
};
export type GetTaskDefinitionV1TaskDefinitionsDefinitionIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetTaskDefinitionV1TaskDefinitionsDefinitionIdGetError = GetTaskDefinitionV1TaskDefinitionsDefinitionIdGetErrors[keyof GetTaskDefinitionV1TaskDefinitionsDefinitionIdGetErrors];
export type GetTaskDefinitionV1TaskDefinitionsDefinitionIdGetResponses = {
    /**
     * Successful Response
     */
    200: TaskDefinitionResponse;
};
export type GetTaskDefinitionV1TaskDefinitionsDefinitionIdGetResponse = GetTaskDefinitionV1TaskDefinitionsDefinitionIdGetResponses[keyof GetTaskDefinitionV1TaskDefinitionsDefinitionIdGetResponses];
export type UpdateTaskDefinitionV1TaskDefinitionsDefinitionIdPutData = {
    body: TaskDefinitionUpdate;
    path: {
        /**
         * Definition Id
         */
        definition_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/task-definitions/{definition_id}';
};
export type UpdateTaskDefinitionV1TaskDefinitionsDefinitionIdPutErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateTaskDefinitionV1TaskDefinitionsDefinitionIdPutError = UpdateTaskDefinitionV1TaskDefinitionsDefinitionIdPutErrors[keyof UpdateTaskDefinitionV1TaskDefinitionsDefinitionIdPutErrors];
export type UpdateTaskDefinitionV1TaskDefinitionsDefinitionIdPutResponses = {
    /**
     * Successful Response
     */
    200: TaskDefinitionResponse;
};
export type UpdateTaskDefinitionV1TaskDefinitionsDefinitionIdPutResponse = UpdateTaskDefinitionV1TaskDefinitionsDefinitionIdPutResponses[keyof UpdateTaskDefinitionV1TaskDefinitionsDefinitionIdPutResponses];
export type RunTaskDefinitionV1TaskDefinitionsDefinitionIdRunPostData = {
    /**
     * Payload
     */
    body?: TaskDefinitionRun | null;
    path: {
        /**
         * Definition Id
         */
        definition_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/task-definitions/{definition_id}/run';
};
export type RunTaskDefinitionV1TaskDefinitionsDefinitionIdRunPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RunTaskDefinitionV1TaskDefinitionsDefinitionIdRunPostError = RunTaskDefinitionV1TaskDefinitionsDefinitionIdRunPostErrors[keyof RunTaskDefinitionV1TaskDefinitionsDefinitionIdRunPostErrors];
export type RunTaskDefinitionV1TaskDefinitionsDefinitionIdRunPostResponses = {
    /**
     * Successful Response
     */
    201: TaskResponse;
};
export type RunTaskDefinitionV1TaskDefinitionsDefinitionIdRunPostResponse = RunTaskDefinitionV1TaskDefinitionsDefinitionIdRunPostResponses[keyof RunTaskDefinitionV1TaskDefinitionsDefinitionIdRunPostResponses];
export type GetAllTasksV1TasksGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Status
         *
         * Filter to tasks in any of these statuses
         */
        status?: Array<'submitted' | 'pending' | 'preparing' | 'scheduled' | 'running' | 'working' | 'waiting_for_input' | 'waiting_for_approval' | 'waiting_for_continuation' | 'waiting_for_infrastructure' | 'blocked' | 'completed' | 'failed' | 'cancelled'> | null;
        /**
         * Created By
         *
         * Filter by the principal that started it
         */
        created_by?: string | null;
        /**
         * Agent Id
         *
         * Only this agent's tasks
         */
        agent_id?: string | null;
        /**
         * Search
         *
         * Case-insensitive match on the description or the agent name
         */
        search?: string | null;
        /**
         * Top Level
         *
         * Only tasks nobody delegated: a subtask shows inside the task that handed it off.
         */
        top_level?: boolean;
        /**
         * Limit
         *
         * Maximum number of tasks to return
         */
        limit?: number;
        /**
         * Offset
         *
         * Number of tasks to skip
         */
        offset?: number;
    };
    url: '/v1/workspaces/{workspace}/tasks/';
};
export type GetAllTasksV1TasksGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetAllTasksV1TasksGetError = GetAllTasksV1TasksGetErrors[keyof GetAllTasksV1TasksGetErrors];
export type GetAllTasksV1TasksGetResponses = {
    /**
     * Response Get All Tasks V1 Tasks  Get
     *
     * Successful Response
     */
    200: Array<TaskWithAgent>;
};
export type GetAllTasksV1TasksGetResponse = GetAllTasksV1TasksGetResponses[keyof GetAllTasksV1TasksGetResponses];
export type GetTaskByIdV1TasksTaskIdGetData = {
    body?: never;
    path: {
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/tasks/{task_id}';
};
export type GetTaskByIdV1TasksTaskIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetTaskByIdV1TasksTaskIdGetError = GetTaskByIdV1TasksTaskIdGetErrors[keyof GetTaskByIdV1TasksTaskIdGetErrors];
export type GetTaskByIdV1TasksTaskIdGetResponses = {
    /**
     * Successful Response
     */
    200: TaskWithAgent;
};
export type GetTaskByIdV1TasksTaskIdGetResponse = GetTaskByIdV1TasksTaskIdGetResponses[keyof GetTaskByIdV1TasksTaskIdGetResponses];
export type ContinueTaskExecutionV1TasksTaskIdContinuePostData = {
    body: ContinueTaskPayload;
    path: {
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/tasks/{task_id}/continue';
};
export type ContinueTaskExecutionV1TasksTaskIdContinuePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ContinueTaskExecutionV1TasksTaskIdContinuePostError = ContinueTaskExecutionV1TasksTaskIdContinuePostErrors[keyof ContinueTaskExecutionV1TasksTaskIdContinuePostErrors];
export type ContinueTaskExecutionV1TasksTaskIdContinuePostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type ListToolCallApprovalsV1ToolCallApprovalsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Status
         */
        status?: ToolCallApprovalStatus | null;
        /**
         * Page
         */
        page?: number;
        /**
         * Page Size
         */
        page_size?: number;
    };
    url: '/v1/workspaces/{workspace}/tool-call-approvals';
};
export type ListToolCallApprovalsV1ToolCallApprovalsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListToolCallApprovalsV1ToolCallApprovalsGetError = ListToolCallApprovalsV1ToolCallApprovalsGetErrors[keyof ListToolCallApprovalsV1ToolCallApprovalsGetErrors];
export type ListToolCallApprovalsV1ToolCallApprovalsGetResponses = {
    /**
     * Successful Response
     */
    200: ToolCallApprovalListResponse;
};
export type ListToolCallApprovalsV1ToolCallApprovalsGetResponse = ListToolCallApprovalsV1ToolCallApprovalsGetResponses[keyof ListToolCallApprovalsV1ToolCallApprovalsGetResponses];
export type GetToolCallApprovalV1ToolCallApprovalsApprovalIdGetData = {
    body?: never;
    path: {
        /**
         * Approval Id
         */
        approval_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/tool-call-approvals/{approval_id}';
};
export type GetToolCallApprovalV1ToolCallApprovalsApprovalIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetToolCallApprovalV1ToolCallApprovalsApprovalIdGetError = GetToolCallApprovalV1ToolCallApprovalsApprovalIdGetErrors[keyof GetToolCallApprovalV1ToolCallApprovalsApprovalIdGetErrors];
export type GetToolCallApprovalV1ToolCallApprovalsApprovalIdGetResponses = {
    /**
     * Successful Response
     */
    200: ToolCallApprovalResponse;
};
export type GetToolCallApprovalV1ToolCallApprovalsApprovalIdGetResponse = GetToolCallApprovalV1ToolCallApprovalsApprovalIdGetResponses[keyof GetToolCallApprovalV1ToolCallApprovalsApprovalIdGetResponses];
export type DecideToolCallApprovalV1ToolCallApprovalsApprovalIdDecidePostData = {
    body: ToolCallApprovalDecision;
    path: {
        /**
         * Approval Id
         */
        approval_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/tool-call-approvals/{approval_id}/decide';
};
export type DecideToolCallApprovalV1ToolCallApprovalsApprovalIdDecidePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DecideToolCallApprovalV1ToolCallApprovalsApprovalIdDecidePostError = DecideToolCallApprovalV1ToolCallApprovalsApprovalIdDecidePostErrors[keyof DecideToolCallApprovalV1ToolCallApprovalsApprovalIdDecidePostErrors];
export type DecideToolCallApprovalV1ToolCallApprovalsApprovalIdDecidePostResponses = {
    /**
     * Successful Response
     */
    200: ToolCallApprovalResponse;
};
export type DecideToolCallApprovalV1ToolCallApprovalsApprovalIdDecidePostResponse = DecideToolCallApprovalV1ToolCallApprovalsApprovalIdDecidePostResponses[keyof DecideToolCallApprovalV1ToolCallApprovalsApprovalIdDecidePostResponses];
export type ListTriggersV1TriggersGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Agent Id
         *
         * Filter by agent ID
         */
        agent_id?: string | null;
        /**
         * Trigger Type
         *
         * Filter by trigger type (cron, stream)
         */
        trigger_type?: TriggerType | null;
        /**
         * Active Only
         *
         * Only return active triggers
         */
        active_only?: boolean;
        /**
         * Limit
         *
         * Maximum number of triggers to return
         */
        limit?: number;
    };
    url: '/v1/workspaces/{workspace}/triggers/';
};
export type ListTriggersV1TriggersGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListTriggersV1TriggersGetError = ListTriggersV1TriggersGetErrors[keyof ListTriggersV1TriggersGetErrors];
export type ListTriggersV1TriggersGetResponses = {
    /**
     * Response List Triggers V1 Triggers  Get
     *
     * Successful Response
     */
    200: Array<TriggerResponse>;
};
export type ListTriggersV1TriggersGetResponse = ListTriggersV1TriggersGetResponses[keyof ListTriggersV1TriggersGetResponses];
export type CreateTriggerV1TriggersPostData = {
    body: TriggerCreate;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/triggers/';
};
export type CreateTriggerV1TriggersPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateTriggerV1TriggersPostError = CreateTriggerV1TriggersPostErrors[keyof CreateTriggerV1TriggersPostErrors];
export type CreateTriggerV1TriggersPostResponses = {
    /**
     * Successful Response
     */
    201: TriggerResponse;
};
export type CreateTriggerV1TriggersPostResponse = CreateTriggerV1TriggersPostResponses[keyof CreateTriggerV1TriggersPostResponses];
export type TriggersHealthCheckV1TriggersHealthGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/triggers/health';
};
export type TriggersHealthCheckV1TriggersHealthGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type TriggersHealthCheckV1TriggersHealthGetError = TriggersHealthCheckV1TriggersHealthGetErrors[keyof TriggersHealthCheckV1TriggersHealthGetErrors];
export type TriggersHealthCheckV1TriggersHealthGetResponses = {
    /**
     * Response Triggers Health Check V1 Triggers Health Get
     *
     * Successful Response
     */
    200: {
        [key: string]: unknown;
    };
};
export type TriggersHealthCheckV1TriggersHealthGetResponse = TriggersHealthCheckV1TriggersHealthGetResponses[keyof TriggersHealthCheckV1TriggersHealthGetResponses];
export type DeleteTriggerV1TriggersTriggerIdDeleteData = {
    body?: never;
    path: {
        /**
         * Trigger Id
         */
        trigger_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/triggers/{trigger_id}';
};
export type DeleteTriggerV1TriggersTriggerIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteTriggerV1TriggersTriggerIdDeleteError = DeleteTriggerV1TriggersTriggerIdDeleteErrors[keyof DeleteTriggerV1TriggersTriggerIdDeleteErrors];
export type DeleteTriggerV1TriggersTriggerIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeleteTriggerV1TriggersTriggerIdDeleteResponse = DeleteTriggerV1TriggersTriggerIdDeleteResponses[keyof DeleteTriggerV1TriggersTriggerIdDeleteResponses];
export type GetTriggerV1TriggersTriggerIdGetData = {
    body?: never;
    path: {
        /**
         * Trigger Id
         */
        trigger_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/triggers/{trigger_id}';
};
export type GetTriggerV1TriggersTriggerIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetTriggerV1TriggersTriggerIdGetError = GetTriggerV1TriggersTriggerIdGetErrors[keyof GetTriggerV1TriggersTriggerIdGetErrors];
export type GetTriggerV1TriggersTriggerIdGetResponses = {
    /**
     * Successful Response
     */
    200: TriggerResponse;
};
export type GetTriggerV1TriggersTriggerIdGetResponse = GetTriggerV1TriggersTriggerIdGetResponses[keyof GetTriggerV1TriggersTriggerIdGetResponses];
export type UpdateTriggerV1TriggersTriggerIdPutData = {
    body: TriggerUpdate;
    path: {
        /**
         * Trigger Id
         */
        trigger_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/triggers/{trigger_id}';
};
export type UpdateTriggerV1TriggersTriggerIdPutErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateTriggerV1TriggersTriggerIdPutError = UpdateTriggerV1TriggersTriggerIdPutErrors[keyof UpdateTriggerV1TriggersTriggerIdPutErrors];
export type UpdateTriggerV1TriggersTriggerIdPutResponses = {
    /**
     * Successful Response
     */
    200: TriggerResponse;
};
export type UpdateTriggerV1TriggersTriggerIdPutResponse = UpdateTriggerV1TriggersTriggerIdPutResponses[keyof UpdateTriggerV1TriggersTriggerIdPutResponses];
export type GetExecutionCorrelationsV1TriggersTriggerIdCorrelationsGetData = {
    body?: never;
    path: {
        /**
         * Trigger Id
         */
        trigger_id: string;
    };
    query?: {
        /**
         * Page
         *
         * Page number
         */
        page?: number;
        /**
         * Page Size
         *
         * Number of executions per page
         */
        page_size?: number;
    };
    url: '/v1/workspaces/{workspace}/triggers/{trigger_id}/correlations';
};
export type GetExecutionCorrelationsV1TriggersTriggerIdCorrelationsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetExecutionCorrelationsV1TriggersTriggerIdCorrelationsGetError = GetExecutionCorrelationsV1TriggersTriggerIdCorrelationsGetErrors[keyof GetExecutionCorrelationsV1TriggersTriggerIdCorrelationsGetErrors];
export type GetExecutionCorrelationsV1TriggersTriggerIdCorrelationsGetResponses = {
    /**
     * Successful Response
     */
    200: ExecutionCorrelationResponse;
};
export type GetExecutionCorrelationsV1TriggersTriggerIdCorrelationsGetResponse = GetExecutionCorrelationsV1TriggersTriggerIdCorrelationsGetResponses[keyof GetExecutionCorrelationsV1TriggersTriggerIdCorrelationsGetResponses];
export type DisableTriggerV1TriggersTriggerIdDisablePostData = {
    body?: never;
    path: {
        /**
         * Trigger Id
         */
        trigger_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/triggers/{trigger_id}/disable';
};
export type DisableTriggerV1TriggersTriggerIdDisablePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DisableTriggerV1TriggersTriggerIdDisablePostError = DisableTriggerV1TriggersTriggerIdDisablePostErrors[keyof DisableTriggerV1TriggersTriggerIdDisablePostErrors];
export type DisableTriggerV1TriggersTriggerIdDisablePostResponses = {
    /**
     * Response Disable Trigger V1 Triggers  Trigger Id  Disable Post
     *
     * Successful Response
     */
    200: {
        [key: string]: unknown;
    };
};
export type DisableTriggerV1TriggersTriggerIdDisablePostResponse = DisableTriggerV1TriggersTriggerIdDisablePostResponses[keyof DisableTriggerV1TriggersTriggerIdDisablePostResponses];
export type EnableTriggerV1TriggersTriggerIdEnablePostData = {
    body?: never;
    path: {
        /**
         * Trigger Id
         */
        trigger_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/triggers/{trigger_id}/enable';
};
export type EnableTriggerV1TriggersTriggerIdEnablePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type EnableTriggerV1TriggersTriggerIdEnablePostError = EnableTriggerV1TriggersTriggerIdEnablePostErrors[keyof EnableTriggerV1TriggersTriggerIdEnablePostErrors];
export type EnableTriggerV1TriggersTriggerIdEnablePostResponses = {
    /**
     * Response Enable Trigger V1 Triggers  Trigger Id  Enable Post
     *
     * Successful Response
     */
    200: {
        [key: string]: unknown;
    };
};
export type EnableTriggerV1TriggersTriggerIdEnablePostResponse = EnableTriggerV1TriggersTriggerIdEnablePostResponses[keyof EnableTriggerV1TriggersTriggerIdEnablePostResponses];
export type ExecuteTriggerV1TriggersTriggerIdExecutePostData = {
    body: TriggerExecuteRequest;
    path: {
        /**
         * Trigger Id
         */
        trigger_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/triggers/{trigger_id}/execute';
};
export type ExecuteTriggerV1TriggersTriggerIdExecutePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ExecuteTriggerV1TriggersTriggerIdExecutePostError = ExecuteTriggerV1TriggersTriggerIdExecutePostErrors[keyof ExecuteTriggerV1TriggersTriggerIdExecutePostErrors];
export type ExecuteTriggerV1TriggersTriggerIdExecutePostResponses = {
    /**
     * Response Execute Trigger V1 Triggers  Trigger Id  Execute Post
     *
     * Successful Response
     */
    200: {
        [key: string]: unknown;
    };
};
export type ExecuteTriggerV1TriggersTriggerIdExecutePostResponse = ExecuteTriggerV1TriggersTriggerIdExecutePostResponses[keyof ExecuteTriggerV1TriggersTriggerIdExecutePostResponses];
export type GetExecutionHistoryV1TriggersTriggerIdExecutionsGetData = {
    body?: never;
    path: {
        /**
         * Trigger Id
         */
        trigger_id: string;
    };
    query?: {
        /**
         * Page
         *
         * Page number
         */
        page?: number;
        /**
         * Page Size
         *
         * Number of executions per page
         */
        page_size?: number;
        /**
         * Status
         *
         * Filter by execution status (success, failed, timeout, cancelled, skipped)
         */
        status?: string | null;
        /**
         * Start Time
         *
         * Filter executions after this time
         */
        start_time?: string | null;
        /**
         * End Time
         *
         * Filter executions before this time
         */
        end_time?: string | null;
    };
    url: '/v1/workspaces/{workspace}/triggers/{trigger_id}/executions';
};
export type GetExecutionHistoryV1TriggersTriggerIdExecutionsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetExecutionHistoryV1TriggersTriggerIdExecutionsGetError = GetExecutionHistoryV1TriggersTriggerIdExecutionsGetErrors[keyof GetExecutionHistoryV1TriggersTriggerIdExecutionsGetErrors];
export type GetExecutionHistoryV1TriggersTriggerIdExecutionsGetResponses = {
    /**
     * Successful Response
     */
    200: ExecutionHistoryResponse;
};
export type GetExecutionHistoryV1TriggersTriggerIdExecutionsGetResponse = GetExecutionHistoryV1TriggersTriggerIdExecutionsGetResponses[keyof GetExecutionHistoryV1TriggersTriggerIdExecutionsGetResponses];
export type GetExecutionMetricsV1TriggersTriggerIdMetricsGetData = {
    body?: never;
    path: {
        /**
         * Trigger Id
         */
        trigger_id: string;
    };
    query?: {
        /**
         * Hours
         *
         * Time period in hours (max 1 year). Omit for the trigger's whole history.
         */
        hours?: number | null;
    };
    url: '/v1/workspaces/{workspace}/triggers/{trigger_id}/metrics';
};
export type GetExecutionMetricsV1TriggersTriggerIdMetricsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetExecutionMetricsV1TriggersTriggerIdMetricsGetError = GetExecutionMetricsV1TriggersTriggerIdMetricsGetErrors[keyof GetExecutionMetricsV1TriggersTriggerIdMetricsGetErrors];
export type GetExecutionMetricsV1TriggersTriggerIdMetricsGetResponses = {
    /**
     * Successful Response
     */
    200: ExecutionMetricsResponse;
};
export type GetExecutionMetricsV1TriggersTriggerIdMetricsGetResponse = GetExecutionMetricsV1TriggersTriggerIdMetricsGetResponses[keyof GetExecutionMetricsV1TriggersTriggerIdMetricsGetResponses];
export type RunTriggerNowV1TriggersTriggerIdRunPostData = {
    body?: never;
    path: {
        /**
         * Trigger Id
         */
        trigger_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/triggers/{trigger_id}/run';
};
export type RunTriggerNowV1TriggersTriggerIdRunPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RunTriggerNowV1TriggersTriggerIdRunPostError = RunTriggerNowV1TriggersTriggerIdRunPostErrors[keyof RunTriggerNowV1TriggersTriggerIdRunPostErrors];
export type RunTriggerNowV1TriggersTriggerIdRunPostResponses = {
    /**
     * Successful Response
     */
    200: TriggerRunResponse;
};
export type RunTriggerNowV1TriggersTriggerIdRunPostResponse = RunTriggerNowV1TriggersTriggerIdRunPostResponses[keyof RunTriggerNowV1TriggersTriggerIdRunPostResponses];
export type GetTriggerStatusV1TriggersTriggerIdStatusGetData = {
    body?: never;
    path: {
        /**
         * Trigger Id
         */
        trigger_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/triggers/{trigger_id}/status';
};
export type GetTriggerStatusV1TriggersTriggerIdStatusGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetTriggerStatusV1TriggersTriggerIdStatusGetError = GetTriggerStatusV1TriggersTriggerIdStatusGetErrors[keyof GetTriggerStatusV1TriggersTriggerIdStatusGetErrors];
export type GetTriggerStatusV1TriggersTriggerIdStatusGetResponses = {
    /**
     * Successful Response
     */
    200: TriggerStatusResponse;
};
export type GetTriggerStatusV1TriggersTriggerIdStatusGetResponse = GetTriggerStatusV1TriggersTriggerIdStatusGetResponses[keyof GetTriggerStatusV1TriggersTriggerIdStatusGetResponses];
export type GetExecutionTimelineV1TriggersTriggerIdTimelineGetData = {
    body?: never;
    path: {
        /**
         * Trigger Id
         */
        trigger_id: string;
    };
    query?: {
        /**
         * Hours
         *
         * Time period in hours (max 7 days)
         */
        hours?: number;
        /**
         * Bucket Size Minutes
         *
         * Time bucket size in minutes
         */
        bucket_size_minutes?: number;
    };
    url: '/v1/workspaces/{workspace}/triggers/{trigger_id}/timeline';
};
export type GetExecutionTimelineV1TriggersTriggerIdTimelineGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetExecutionTimelineV1TriggersTriggerIdTimelineGetError = GetExecutionTimelineV1TriggersTriggerIdTimelineGetErrors[keyof GetExecutionTimelineV1TriggersTriggerIdTimelineGetErrors];
export type GetExecutionTimelineV1TriggersTriggerIdTimelineGetResponses = {
    /**
     * Successful Response
     */
    200: ExecutionTimelineResponse;
};
export type GetExecutionTimelineV1TriggersTriggerIdTimelineGetResponse = GetExecutionTimelineV1TriggersTriggerIdTimelineGetResponses[keyof GetExecutionTimelineV1TriggersTriggerIdTimelineGetResponses];
export type ListWorkspaceRegistriesV1WorkspaceRegistriesGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/workspace-registries';
};
export type ListWorkspaceRegistriesV1WorkspaceRegistriesGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListWorkspaceRegistriesV1WorkspaceRegistriesGetError = ListWorkspaceRegistriesV1WorkspaceRegistriesGetErrors[keyof ListWorkspaceRegistriesV1WorkspaceRegistriesGetErrors];
export type ListWorkspaceRegistriesV1WorkspaceRegistriesGetResponses = {
    /**
     * Response List Workspace Registries V1 Workspace Registries Get
     *
     * Successful Response
     */
    200: Array<RegistryResponse>;
};
export type ListWorkspaceRegistriesV1WorkspaceRegistriesGetResponse = ListWorkspaceRegistriesV1WorkspaceRegistriesGetResponses[keyof ListWorkspaceRegistriesV1WorkspaceRegistriesGetResponses];
export type CreateWorkspaceRegistryV1WorkspaceRegistriesPostData = {
    body: WorkspaceRegistryCreate;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/workspace-registries';
};
export type CreateWorkspaceRegistryV1WorkspaceRegistriesPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateWorkspaceRegistryV1WorkspaceRegistriesPostError = CreateWorkspaceRegistryV1WorkspaceRegistriesPostErrors[keyof CreateWorkspaceRegistryV1WorkspaceRegistriesPostErrors];
export type CreateWorkspaceRegistryV1WorkspaceRegistriesPostResponses = {
    /**
     * Successful Response
     */
    201: RegistryResponse;
};
export type CreateWorkspaceRegistryV1WorkspaceRegistriesPostResponse = CreateWorkspaceRegistryV1WorkspaceRegistriesPostResponses[keyof CreateWorkspaceRegistryV1WorkspaceRegistriesPostResponses];
export type DeleteWorkspaceRegistryV1WorkspaceRegistriesRegistryIdDeleteData = {
    body?: never;
    path: {
        /**
         * Registry Id
         */
        registry_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/workspace-registries/{registry_id}';
};
export type DeleteWorkspaceRegistryV1WorkspaceRegistriesRegistryIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteWorkspaceRegistryV1WorkspaceRegistriesRegistryIdDeleteError = DeleteWorkspaceRegistryV1WorkspaceRegistriesRegistryIdDeleteErrors[keyof DeleteWorkspaceRegistryV1WorkspaceRegistriesRegistryIdDeleteErrors];
export type DeleteWorkspaceRegistryV1WorkspaceRegistriesRegistryIdDeleteResponses = {
    /**
     * Successful Response
     */
    200: WorkspaceRegistryRemoved;
};
export type DeleteWorkspaceRegistryV1WorkspaceRegistriesRegistryIdDeleteResponse = DeleteWorkspaceRegistryV1WorkspaceRegistriesRegistryIdDeleteResponses[keyof DeleteWorkspaceRegistryV1WorkspaceRegistriesRegistryIdDeleteResponses];
export type GetWorkspaceRegistryV1WorkspaceRegistriesRegistryIdGetData = {
    body?: never;
    path: {
        /**
         * Registry Id
         */
        registry_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/workspace-registries/{registry_id}';
};
export type GetWorkspaceRegistryV1WorkspaceRegistriesRegistryIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetWorkspaceRegistryV1WorkspaceRegistriesRegistryIdGetError = GetWorkspaceRegistryV1WorkspaceRegistriesRegistryIdGetErrors[keyof GetWorkspaceRegistryV1WorkspaceRegistriesRegistryIdGetErrors];
export type GetWorkspaceRegistryV1WorkspaceRegistriesRegistryIdGetResponses = {
    /**
     * Successful Response
     */
    200: RegistryResponse;
};
export type GetWorkspaceRegistryV1WorkspaceRegistriesRegistryIdGetResponse = GetWorkspaceRegistryV1WorkspaceRegistriesRegistryIdGetResponses[keyof GetWorkspaceRegistryV1WorkspaceRegistriesRegistryIdGetResponses];
export type UpdateWorkspaceRegistryV1WorkspaceRegistriesRegistryIdPatchData = {
    body: WorkspaceRegistryUpdate;
    path: {
        /**
         * Registry Id
         */
        registry_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/workspace-registries/{registry_id}';
};
export type UpdateWorkspaceRegistryV1WorkspaceRegistriesRegistryIdPatchErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateWorkspaceRegistryV1WorkspaceRegistriesRegistryIdPatchError = UpdateWorkspaceRegistryV1WorkspaceRegistriesRegistryIdPatchErrors[keyof UpdateWorkspaceRegistryV1WorkspaceRegistriesRegistryIdPatchErrors];
export type UpdateWorkspaceRegistryV1WorkspaceRegistriesRegistryIdPatchResponses = {
    /**
     * Successful Response
     */
    200: RegistryResponse;
};
export type UpdateWorkspaceRegistryV1WorkspaceRegistriesRegistryIdPatchResponse = UpdateWorkspaceRegistryV1WorkspaceRegistriesRegistryIdPatchResponses[keyof UpdateWorkspaceRegistryV1WorkspaceRegistriesRegistryIdPatchResponses];
export type SyncWorkspaceRegistryV1WorkspaceRegistriesRegistryIdSyncPostData = {
    body?: never;
    path: {
        /**
         * Registry Id
         */
        registry_id: string;
    };
    query?: {
        /**
         * Force
         */
        force?: boolean;
    };
    url: '/v1/workspaces/{workspace}/workspace-registries/{registry_id}/sync';
};
export type SyncWorkspaceRegistryV1WorkspaceRegistriesRegistryIdSyncPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type SyncWorkspaceRegistryV1WorkspaceRegistriesRegistryIdSyncPostError = SyncWorkspaceRegistryV1WorkspaceRegistriesRegistryIdSyncPostErrors[keyof SyncWorkspaceRegistryV1WorkspaceRegistriesRegistryIdSyncPostErrors];
export type SyncWorkspaceRegistryV1WorkspaceRegistriesRegistryIdSyncPostResponses = {
    /**
     * Successful Response
     */
    200: AgentareaApiApiV1RegistriesSyncResponse;
};
export type SyncWorkspaceRegistryV1WorkspaceRegistriesRegistryIdSyncPostResponse = SyncWorkspaceRegistryV1WorkspaceRegistriesRegistryIdSyncPostResponses[keyof SyncWorkspaceRegistryV1WorkspaceRegistriesRegistryIdSyncPostResponses];
export type WebhookHealthCheckWebhooksHealthGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/webhooks/health';
};
export type WebhookHealthCheckWebhooksHealthGetResponses = {
    /**
     * Response Webhook Health Check Webhooks Health Get
     *
     * Successful Response
     */
    200: {
        [key: string]: unknown;
    };
};
export type WebhookHealthCheckWebhooksHealthGetResponse = WebhookHealthCheckWebhooksHealthGetResponses[keyof WebhookHealthCheckWebhooksHealthGetResponses];
export type HandleWebhookWebhooksWebhookIdPostData = {
    body?: never;
    path: {
        /**
         * Webhook Id
         */
        webhook_id: string;
    };
    query?: never;
    url: '/webhooks/{webhook_id}';
};
export type HandleWebhookWebhooksWebhookIdPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type HandleWebhookWebhooksWebhookIdPostError = HandleWebhookWebhooksWebhookIdPostErrors[keyof HandleWebhookWebhooksWebhookIdPostErrors];
export type HandleWebhookWebhooksWebhookIdPostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type OauthConsentV1OauthConsentGetData = {
    body?: never;
    path?: never;
    query: {
        /**
         * Challenge
         */
        challenge: string;
    };
    url: '/v1/oauth/consent';
};
export type OauthConsentV1OauthConsentGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type OauthConsentV1OauthConsentGetError = OauthConsentV1OauthConsentGetErrors[keyof OauthConsentV1OauthConsentGetErrors];
export type OauthConsentV1OauthConsentGetResponses = {
    /**
     * Successful Response
     */
    200: OAuthConsentResponse;
};
export type OauthConsentV1OauthConsentGetResponse = OauthConsentV1OauthConsentGetResponses[keyof OauthConsentV1OauthConsentGetResponses];
export type OauthConsentDecideV1OauthConsentPostData = {
    body: OAuthConsentDecision;
    path?: never;
    query?: never;
    url: '/v1/oauth/consent';
};
export type OauthConsentDecideV1OauthConsentPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type OauthConsentDecideV1OauthConsentPostError = OauthConsentDecideV1OauthConsentPostErrors[keyof OauthConsentDecideV1OauthConsentPostErrors];
export type OauthConsentDecideV1OauthConsentPostResponses = {
    /**
     * Successful Response
     */
    200: OAuthConsentRedirect;
};
export type OauthConsentDecideV1OauthConsentPostResponse = OauthConsentDecideV1OauthConsentPostResponses[keyof OauthConsentDecideV1OauthConsentPostResponses];
export type ListFolderPermissionsV1ProjectsProjectIdPermissionsGetData = {
    body?: never;
    path: {
        /**
         * Project Id
         */
        project_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/permissions';
};
export type ListFolderPermissionsV1ProjectsProjectIdPermissionsGetErrors = {
    /**
     * The caller reads the folder but does not manage it
     */
    403: unknown;
    /**
     * Folder not found
     */
    404: unknown;
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListFolderPermissionsV1ProjectsProjectIdPermissionsGetError = ListFolderPermissionsV1ProjectsProjectIdPermissionsGetErrors[keyof ListFolderPermissionsV1ProjectsProjectIdPermissionsGetErrors];
export type ListFolderPermissionsV1ProjectsProjectIdPermissionsGetResponses = {
    /**
     * Response List Folder Permissions V1 Projects  Project Id  Permissions Get
     *
     * Successful Response
     */
    200: Array<FolderPermissionResponse>;
};
export type ListFolderPermissionsV1ProjectsProjectIdPermissionsGetResponse = ListFolderPermissionsV1ProjectsProjectIdPermissionsGetResponses[keyof ListFolderPermissionsV1ProjectsProjectIdPermissionsGetResponses];
export type GrantFolderPermissionV1ProjectsProjectIdPermissionsPostData = {
    body: FolderPermissionCreate;
    path: {
        /**
         * Project Id
         */
        project_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/permissions';
};
export type GrantFolderPermissionV1ProjectsProjectIdPermissionsPostErrors = {
    /**
     * The caller does not manage the folder
     */
    403: unknown;
    /**
     * Folder, or the person, not found
     */
    404: unknown;
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GrantFolderPermissionV1ProjectsProjectIdPermissionsPostError = GrantFolderPermissionV1ProjectsProjectIdPermissionsPostErrors[keyof GrantFolderPermissionV1ProjectsProjectIdPermissionsPostErrors];
export type GrantFolderPermissionV1ProjectsProjectIdPermissionsPostResponses = {
    /**
     * Successful Response
     */
    201: FolderPermissionResponse;
    /**
     * An invitation was made; the permission is pending
     */
    202: unknown;
};
export type GrantFolderPermissionV1ProjectsProjectIdPermissionsPostResponse = GrantFolderPermissionV1ProjectsProjectIdPermissionsPostResponses[keyof GrantFolderPermissionV1ProjectsProjectIdPermissionsPostResponses];
export type RevokeFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdDeleteData = {
    body?: never;
    path: {
        /**
         * Permission Id
         */
        permission_id: string;
        /**
         * Project Id
         */
        project_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/permissions/{permission_id}';
};
export type RevokeFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdDeleteErrors = {
    /**
     * The caller does not manage the folder
     */
    403: unknown;
    /**
     * Folder or permission not found
     */
    404: unknown;
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RevokeFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdDeleteError = RevokeFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdDeleteErrors[keyof RevokeFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdDeleteErrors];
export type RevokeFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type RevokeFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdDeleteResponse = RevokeFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdDeleteResponses[keyof RevokeFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdDeleteResponses];
export type UpdateFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdPatchData = {
    body: FolderPermissionUpdate;
    path: {
        /**
         * Permission Id
         */
        permission_id: string;
        /**
         * Project Id
         */
        project_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/permissions/{permission_id}';
};
export type UpdateFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdPatchErrors = {
    /**
     * The caller does not manage the folder
     */
    403: unknown;
    /**
     * Folder or permission not found
     */
    404: unknown;
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdPatchError = UpdateFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdPatchErrors[keyof UpdateFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdPatchErrors];
export type UpdateFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdPatchResponses = {
    /**
     * Successful Response
     */
    200: FolderPermissionResponse;
};
export type UpdateFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdPatchResponse = UpdateFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdPatchResponses[keyof UpdateFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdPatchResponses];
export type RevokeFolderLinkV1ProjectsProjectIdLinkDeleteData = {
    body?: never;
    path: {
        /**
         * Project Id
         */
        project_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/link';
};
export type RevokeFolderLinkV1ProjectsProjectIdLinkDeleteErrors = {
    /**
     * The caller does not manage the folder
     */
    403: unknown;
    /**
     * Folder or link not found
     */
    404: unknown;
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RevokeFolderLinkV1ProjectsProjectIdLinkDeleteError = RevokeFolderLinkV1ProjectsProjectIdLinkDeleteErrors[keyof RevokeFolderLinkV1ProjectsProjectIdLinkDeleteErrors];
export type RevokeFolderLinkV1ProjectsProjectIdLinkDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type RevokeFolderLinkV1ProjectsProjectIdLinkDeleteResponse = RevokeFolderLinkV1ProjectsProjectIdLinkDeleteResponses[keyof RevokeFolderLinkV1ProjectsProjectIdLinkDeleteResponses];
export type GetFolderLinkV1ProjectsProjectIdLinkGetData = {
    body?: never;
    path: {
        /**
         * Project Id
         */
        project_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/link';
};
export type GetFolderLinkV1ProjectsProjectIdLinkGetErrors = {
    /**
     * The caller does not manage the folder
     */
    403: unknown;
    /**
     * Folder not found
     */
    404: unknown;
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetFolderLinkV1ProjectsProjectIdLinkGetError = GetFolderLinkV1ProjectsProjectIdLinkGetErrors[keyof GetFolderLinkV1ProjectsProjectIdLinkGetErrors];
export type GetFolderLinkV1ProjectsProjectIdLinkGetResponses = {
    /**
     * Successful Response
     */
    200: FolderLinkState;
};
export type GetFolderLinkV1ProjectsProjectIdLinkGetResponse = GetFolderLinkV1ProjectsProjectIdLinkGetResponses[keyof GetFolderLinkV1ProjectsProjectIdLinkGetResponses];
export type SetFolderLinkV1ProjectsProjectIdLinkPutData = {
    body: FolderLinkSet;
    path: {
        /**
         * Project Id
         */
        project_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/link';
};
export type SetFolderLinkV1ProjectsProjectIdLinkPutErrors = {
    /**
     * The caller does not manage the folder
     */
    403: unknown;
    /**
     * Folder not found
     */
    404: unknown;
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type SetFolderLinkV1ProjectsProjectIdLinkPutError = SetFolderLinkV1ProjectsProjectIdLinkPutErrors[keyof SetFolderLinkV1ProjectsProjectIdLinkPutErrors];
export type SetFolderLinkV1ProjectsProjectIdLinkPutResponses = {
    /**
     * Successful Response
     */
    200: FolderLinkResponse;
};
export type SetFolderLinkV1ProjectsProjectIdLinkPutResponse = SetFolderLinkV1ProjectsProjectIdLinkPutResponses[keyof SetFolderLinkV1ProjectsProjectIdLinkPutResponses];
export type PreviewFolderLinkV1FolderLinksTokenGetData = {
    body?: never;
    path: {
        /**
         * Token
         */
        token: string;
    };
    query?: never;
    url: '/v1/folder-links/{token}';
};
export type PreviewFolderLinkV1FolderLinksTokenGetErrors = {
    /**
     * The link is turned off or does not exist
     */
    404: unknown;
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type PreviewFolderLinkV1FolderLinksTokenGetError = PreviewFolderLinkV1FolderLinksTokenGetErrors[keyof PreviewFolderLinkV1FolderLinksTokenGetErrors];
export type PreviewFolderLinkV1FolderLinksTokenGetResponses = {
    /**
     * Successful Response
     */
    200: FolderLinkJoin;
};
export type PreviewFolderLinkV1FolderLinksTokenGetResponse = PreviewFolderLinkV1FolderLinksTokenGetResponses[keyof PreviewFolderLinkV1FolderLinksTokenGetResponses];
export type JoinFolderLinkV1FolderLinksTokenJoinPostData = {
    body?: never;
    path: {
        /**
         * Token
         */
        token: string;
    };
    query?: never;
    url: '/v1/folder-links/{token}/join';
};
export type JoinFolderLinkV1FolderLinksTokenJoinPostErrors = {
    /**
     * Not a browser session, or the address is outside the link's domain
     */
    403: unknown;
    /**
     * The link is turned off or does not exist
     */
    404: unknown;
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type JoinFolderLinkV1FolderLinksTokenJoinPostError = JoinFolderLinkV1FolderLinksTokenJoinPostErrors[keyof JoinFolderLinkV1FolderLinksTokenJoinPostErrors];
export type JoinFolderLinkV1FolderLinksTokenJoinPostResponses = {
    /**
     * Successful Response
     */
    200: FolderLinkJoin;
};
export type JoinFolderLinkV1FolderLinksTokenJoinPostResponse = JoinFolderLinkV1FolderLinksTokenJoinPostResponses[keyof JoinFolderLinkV1FolderLinksTokenJoinPostResponses];
export type ListMyAlertsV1MeAlertsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Workspace
         *
         * Only this workspace, by id or slug; one the caller does not read is refused
         */
        workspace?: string | null;
        /**
         * Watched Stream Id
         *
         * Of these streams every event counts as an alert, not only the kinds alert.*
         */
        watched_stream_id?: Array<string> | null;
        /**
         * Since
         *
         * Only what came at or after this; the last 7 days without it.
         */
        since?: string | null;
        /**
         * Limit
         */
        limit?: number;
    };
    url: '/v1/me/alerts';
};
export type ListMyAlertsV1MeAlertsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListMyAlertsV1MeAlertsGetError = ListMyAlertsV1MeAlertsGetErrors[keyof ListMyAlertsV1MeAlertsGetErrors];
export type ListMyAlertsV1MeAlertsGetResponses = {
    /**
     * Successful Response
     */
    200: MyAlertList;
};
export type ListMyAlertsV1MeAlertsGetResponse = ListMyAlertsV1MeAlertsGetResponses[keyof ListMyAlertsV1MeAlertsGetResponses];
export type ListMyEventsV1MeEventsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Workspace
         *
         * Only this workspace, by id or slug; one the caller does not read is refused
         */
        workspace?: string | null;
        /**
         * Before
         *
         * Newest first, before this sequence.
         */
        before?: number | null;
        /**
         * Limit
         */
        limit?: number;
        /**
         * Stream Id
         */
        stream_id?: string | null;
        /**
         * Kind
         *
         * An event kind, or a prefix ending in .* (order.*).
         */
        kind?: string | null;
        /**
         * Since
         *
         * Received at or after.
         */
        since?: string | null;
        /**
         * Platform
         *
         * False leaves out the platform's own events (source type platform).
         */
        platform?: boolean;
    };
    url: '/v1/me/events';
};
export type ListMyEventsV1MeEventsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListMyEventsV1MeEventsGetError = ListMyEventsV1MeEventsGetErrors[keyof ListMyEventsV1MeEventsGetErrors];
export type ListMyEventsV1MeEventsGetResponses = {
    /**
     * Successful Response
     */
    200: MyEventPage;
};
export type ListMyEventsV1MeEventsGetResponse = ListMyEventsV1MeEventsGetResponses[keyof ListMyEventsV1MeEventsGetResponses];
export type ListMyInboxV1MeInboxGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Workspace
         *
         * Only this workspace, by id or slug; one the caller does not read is refused
         */
        workspace?: string | null;
    };
    url: '/v1/me/inbox';
};
export type ListMyInboxV1MeInboxGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListMyInboxV1MeInboxGetError = ListMyInboxV1MeInboxGetErrors[keyof ListMyInboxV1MeInboxGetErrors];
export type ListMyInboxV1MeInboxGetResponses = {
    /**
     * Successful Response
     */
    200: MyInboxResponse;
};
export type ListMyInboxV1MeInboxGetResponse = ListMyInboxV1MeInboxGetResponses[keyof ListMyInboxV1MeInboxGetResponses];
export type ListMyTasksV1MeTasksGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Workspace
         *
         * Only this workspace, by id or slug; one the caller does not read is refused
         */
        workspace?: string | null;
        /**
         * Status
         *
         * Filter to tasks in any of these statuses
         */
        status?: Array<'submitted' | 'pending' | 'preparing' | 'scheduled' | 'running' | 'working' | 'waiting_for_input' | 'waiting_for_approval' | 'waiting_for_continuation' | 'waiting_for_infrastructure' | 'blocked' | 'completed' | 'failed' | 'cancelled'> | null;
        /**
         * Top Level
         *
         * Only tasks nobody delegated: a subtask shows inside the task that handed it off.
         */
        top_level?: boolean;
        /**
         * Limit
         *
         * Maximum number of tasks to return
         */
        limit?: number;
    };
    url: '/v1/me/tasks';
};
export type ListMyTasksV1MeTasksGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListMyTasksV1MeTasksGetError = ListMyTasksV1MeTasksGetErrors[keyof ListMyTasksV1MeTasksGetErrors];
export type ListMyTasksV1MeTasksGetResponses = {
    /**
     * Response List My Tasks V1 Me Tasks Get
     *
     * Successful Response
     */
    200: Array<WorkspaceTask>;
};
export type ListMyTasksV1MeTasksGetResponse = ListMyTasksV1MeTasksGetResponses[keyof ListMyTasksV1MeTasksGetResponses];
export type ListMyPinsV1MePinsGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/me/pins';
};
export type ListMyPinsV1MePinsGetErrors = {
    /**
     * An agent's turn has no sidebar
     */
    403: unknown;
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListMyPinsV1MePinsGetError = ListMyPinsV1MePinsGetErrors[keyof ListMyPinsV1MePinsGetErrors];
export type ListMyPinsV1MePinsGetResponses = {
    /**
     * Successful Response
     */
    200: SidebarPins;
};
export type ListMyPinsV1MePinsGetResponse = ListMyPinsV1MePinsGetResponses[keyof ListMyPinsV1MePinsGetResponses];
export type SetMyPinsV1MePinsPutData = {
    body: SidebarPins;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/me/pins';
};
export type SetMyPinsV1MePinsPutErrors = {
    /**
     * An agent's turn has no sidebar
     */
    403: unknown;
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type SetMyPinsV1MePinsPutError = SetMyPinsV1MePinsPutErrors[keyof SetMyPinsV1MePinsPutErrors];
export type SetMyPinsV1MePinsPutResponses = {
    /**
     * Successful Response
     */
    200: SidebarPins;
};
export type SetMyPinsV1MePinsPutResponse = SetMyPinsV1MePinsPutResponses[keyof SetMyPinsV1MePinsPutResponses];
export type ListWorkspacePinsV1PinsGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/pins';
};
export type ListWorkspacePinsV1PinsGetErrors = {
    /**
     * An agent's turn has no pins
     */
    403: unknown;
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListWorkspacePinsV1PinsGetError = ListWorkspacePinsV1PinsGetErrors[keyof ListWorkspacePinsV1PinsGetErrors];
export type ListWorkspacePinsV1PinsGetResponses = {
    /**
     * Successful Response
     */
    200: SidebarPins;
};
export type ListWorkspacePinsV1PinsGetResponse = ListWorkspacePinsV1PinsGetResponses[keyof ListWorkspacePinsV1PinsGetResponses];
export type SetWorkspacePinsV1PinsPutData = {
    body: SidebarPins;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/pins';
};
export type SetWorkspacePinsV1PinsPutErrors = {
    /**
     * Not an administrator, or an agent's turn
     */
    403: unknown;
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type SetWorkspacePinsV1PinsPutError = SetWorkspacePinsV1PinsPutErrors[keyof SetWorkspacePinsV1PinsPutErrors];
export type SetWorkspacePinsV1PinsPutResponses = {
    /**
     * Successful Response
     */
    200: SidebarPins;
};
export type SetWorkspacePinsV1PinsPutResponse = SetWorkspacePinsV1PinsPutResponses[keyof SetWorkspacePinsV1PinsPutResponses];
export type ListConnectionsV1ConnectionsGetData = {
    body?: never;
    path?: never;
    query?: {
        /**
         * Kind
         *
         * Only connections of this kind; both when omitted.
         */
        kind?: 'mcp' | 'openapi' | null;
        /**
         * Limit
         */
        limit?: number;
        /**
         * Offset
         */
        offset?: number;
    };
    url: '/v1/workspaces/{workspace}/connections/';
};
export type ListConnectionsV1ConnectionsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListConnectionsV1ConnectionsGetError = ListConnectionsV1ConnectionsGetErrors[keyof ListConnectionsV1ConnectionsGetErrors];
export type ListConnectionsV1ConnectionsGetResponses = {
    /**
     * Successful Response
     */
    200: ConnectionList;
};
export type ListConnectionsV1ConnectionsGetResponse = ListConnectionsV1ConnectionsGetResponses[keyof ListConnectionsV1ConnectionsGetResponses];
export type CreateConnectionV1ConnectionsPostData = {
    body: ConnectionCreate;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/';
};
export type CreateConnectionV1ConnectionsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateConnectionV1ConnectionsPostError = CreateConnectionV1ConnectionsPostErrors[keyof CreateConnectionV1ConnectionsPostErrors];
export type CreateConnectionV1ConnectionsPostResponses = {
    /**
     * Successful Response
     */
    201: ConnectionResponse;
};
export type CreateConnectionV1ConnectionsPostResponse = CreateConnectionV1ConnectionsPostResponses[keyof CreateConnectionV1ConnectionsPostResponses];
export type DeleteConnectionV1ConnectionsConnectionIdDeleteData = {
    body?: never;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}';
};
export type DeleteConnectionV1ConnectionsConnectionIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteConnectionV1ConnectionsConnectionIdDeleteError = DeleteConnectionV1ConnectionsConnectionIdDeleteErrors[keyof DeleteConnectionV1ConnectionsConnectionIdDeleteErrors];
export type DeleteConnectionV1ConnectionsConnectionIdDeleteResponses = {
    /**
     * Response Delete Connection V1 Connections  Connection Id  Delete
     *
     * Successful Response
     */
    200: {
        [key: string]: unknown;
    };
};
export type DeleteConnectionV1ConnectionsConnectionIdDeleteResponse = DeleteConnectionV1ConnectionsConnectionIdDeleteResponses[keyof DeleteConnectionV1ConnectionsConnectionIdDeleteResponses];
export type GetConnectionV1ConnectionsConnectionIdGetData = {
    body?: never;
    path: {
        /**
         * Connection Id
         *
         * The connection's id, or an app's slug
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}';
};
export type GetConnectionV1ConnectionsConnectionIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetConnectionV1ConnectionsConnectionIdGetError = GetConnectionV1ConnectionsConnectionIdGetErrors[keyof GetConnectionV1ConnectionsConnectionIdGetErrors];
export type GetConnectionV1ConnectionsConnectionIdGetResponses = {
    /**
     * Successful Response
     */
    200: ConnectionResponse;
};
export type GetConnectionV1ConnectionsConnectionIdGetResponse = GetConnectionV1ConnectionsConnectionIdGetResponses[keyof GetConnectionV1ConnectionsConnectionIdGetResponses];
export type UpdateConnectionV1ConnectionsConnectionIdPatchData = {
    body: ConnectionUpdate;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}';
};
export type UpdateConnectionV1ConnectionsConnectionIdPatchErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type UpdateConnectionV1ConnectionsConnectionIdPatchError = UpdateConnectionV1ConnectionsConnectionIdPatchErrors[keyof UpdateConnectionV1ConnectionsConnectionIdPatchErrors];
export type UpdateConnectionV1ConnectionsConnectionIdPatchResponses = {
    /**
     * Successful Response
     */
    200: ConnectionResponse;
};
export type UpdateConnectionV1ConnectionsConnectionIdPatchResponse = UpdateConnectionV1ConnectionsConnectionIdPatchResponses[keyof UpdateConnectionV1ConnectionsConnectionIdPatchResponses];
export type VerifyConnectionV1ConnectionsConnectionIdVerifyPostData = {
    body?: never;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/verify';
};
export type VerifyConnectionV1ConnectionsConnectionIdVerifyPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type VerifyConnectionV1ConnectionsConnectionIdVerifyPostError = VerifyConnectionV1ConnectionsConnectionIdVerifyPostErrors[keyof VerifyConnectionV1ConnectionsConnectionIdVerifyPostErrors];
export type VerifyConnectionV1ConnectionsConnectionIdVerifyPostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type DeleteConnectionFilesV1ConnectionsConnectionIdFilesDeleteData = {
    body?: never;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/files';
};
export type DeleteConnectionFilesV1ConnectionsConnectionIdFilesDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteConnectionFilesV1ConnectionsConnectionIdFilesDeleteError = DeleteConnectionFilesV1ConnectionsConnectionIdFilesDeleteErrors[keyof DeleteConnectionFilesV1ConnectionsConnectionIdFilesDeleteErrors];
export type DeleteConnectionFilesV1ConnectionsConnectionIdFilesDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeleteConnectionFilesV1ConnectionsConnectionIdFilesDeleteResponse = DeleteConnectionFilesV1ConnectionsConnectionIdFilesDeleteResponses[keyof DeleteConnectionFilesV1ConnectionsConnectionIdFilesDeleteResponses];
export type AddConnectionFilesV1ConnectionsConnectionIdFilesPostData = {
    body: Blob | File;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/files';
};
export type AddConnectionFilesV1ConnectionsConnectionIdFilesPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type AddConnectionFilesV1ConnectionsConnectionIdFilesPostError = AddConnectionFilesV1ConnectionsConnectionIdFilesPostErrors[keyof AddConnectionFilesV1ConnectionsConnectionIdFilesPostErrors];
export type AddConnectionFilesV1ConnectionsConnectionIdFilesPostResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type AddConnectionFilesV1ConnectionsConnectionIdFilesPostResponse = AddConnectionFilesV1ConnectionsConnectionIdFilesPostResponses[keyof AddConnectionFilesV1ConnectionsConnectionIdFilesPostResponses];
export type PushConnectionFilesV1ConnectionsConnectionIdFilesPutData = {
    body: Blob | File;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/files';
};
export type PushConnectionFilesV1ConnectionsConnectionIdFilesPutErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type PushConnectionFilesV1ConnectionsConnectionIdFilesPutError = PushConnectionFilesV1ConnectionsConnectionIdFilesPutErrors[keyof PushConnectionFilesV1ConnectionsConnectionIdFilesPutErrors];
export type PushConnectionFilesV1ConnectionsConnectionIdFilesPutResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type PushConnectionFilesV1ConnectionsConnectionIdFilesPutResponse = PushConnectionFilesV1ConnectionsConnectionIdFilesPutResponses[keyof PushConnectionFilesV1ConnectionsConnectionIdFilesPutResponses];
export type KeepTaskFilesV1ConnectionsConnectionIdFilesFromTaskTaskIdPostData = {
    body?: never;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
        /**
         * Task Id
         */
        task_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/files/from-task/{task_id}';
};
export type KeepTaskFilesV1ConnectionsConnectionIdFilesFromTaskTaskIdPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type KeepTaskFilesV1ConnectionsConnectionIdFilesFromTaskTaskIdPostError = KeepTaskFilesV1ConnectionsConnectionIdFilesFromTaskTaskIdPostErrors[keyof KeepTaskFilesV1ConnectionsConnectionIdFilesFromTaskTaskIdPostErrors];
export type KeepTaskFilesV1ConnectionsConnectionIdFilesFromTaskTaskIdPostResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type KeepTaskFilesV1ConnectionsConnectionIdFilesFromTaskTaskIdPostResponse = KeepTaskFilesV1ConnectionsConnectionIdFilesFromTaskTaskIdPostResponses[keyof KeepTaskFilesV1ConnectionsConnectionIdFilesFromTaskTaskIdPostResponses];
export type ProbeConnectionV1ConnectionsConnectionIdProbePostData = {
    body?: never;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/probe';
};
export type ProbeConnectionV1ConnectionsConnectionIdProbePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ProbeConnectionV1ConnectionsConnectionIdProbePostError = ProbeConnectionV1ConnectionsConnectionIdProbePostErrors[keyof ProbeConnectionV1ConnectionsConnectionIdProbePostErrors];
export type ProbeConnectionV1ConnectionsConnectionIdProbePostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type TestConnectionAuthV1ConnectionsConnectionIdTestAuthPostData = {
    body?: never;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/test-auth';
};
export type TestConnectionAuthV1ConnectionsConnectionIdTestAuthPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type TestConnectionAuthV1ConnectionsConnectionIdTestAuthPostError = TestConnectionAuthV1ConnectionsConnectionIdTestAuthPostErrors[keyof TestConnectionAuthV1ConnectionsConnectionIdTestAuthPostErrors];
export type TestConnectionAuthV1ConnectionsConnectionIdTestAuthPostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type DiscoverConnectionToolsV1ConnectionsConnectionIdDiscoverToolsPostData = {
    body?: never;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/discover-tools';
};
export type DiscoverConnectionToolsV1ConnectionsConnectionIdDiscoverToolsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DiscoverConnectionToolsV1ConnectionsConnectionIdDiscoverToolsPostError = DiscoverConnectionToolsV1ConnectionsConnectionIdDiscoverToolsPostErrors[keyof DiscoverConnectionToolsV1ConnectionsConnectionIdDiscoverToolsPostErrors];
export type DiscoverConnectionToolsV1ConnectionsConnectionIdDiscoverToolsPostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type SetConnectionSharingV1ConnectionsConnectionIdSharingPutData = {
    body: ConnectionSharingRequest;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/sharing';
};
export type SetConnectionSharingV1ConnectionsConnectionIdSharingPutErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type SetConnectionSharingV1ConnectionsConnectionIdSharingPutError = SetConnectionSharingV1ConnectionsConnectionIdSharingPutErrors[keyof SetConnectionSharingV1ConnectionsConnectionIdSharingPutErrors];
export type SetConnectionSharingV1ConnectionsConnectionIdSharingPutResponses = {
    /**
     * Successful Response
     */
    200: ConnectionResponse;
};
export type SetConnectionSharingV1ConnectionsConnectionIdSharingPutResponse = SetConnectionSharingV1ConnectionsConnectionIdSharingPutResponses[keyof SetConnectionSharingV1ConnectionsConnectionIdSharingPutResponses];
export type ListConnectionPeopleV1ConnectionsConnectionIdPeopleGetData = {
    body?: never;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/people';
};
export type ListConnectionPeopleV1ConnectionsConnectionIdPeopleGetErrors = {
    /**
     * Only whoever added the connection may
     */
    403: unknown;
    /**
     * Connection or member not found
     */
    404: unknown;
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListConnectionPeopleV1ConnectionsConnectionIdPeopleGetError = ListConnectionPeopleV1ConnectionsConnectionIdPeopleGetErrors[keyof ListConnectionPeopleV1ConnectionsConnectionIdPeopleGetErrors];
export type ListConnectionPeopleV1ConnectionsConnectionIdPeopleGetResponses = {
    /**
     * Successful Response
     */
    200: ConnectionPeopleResponse;
};
export type ListConnectionPeopleV1ConnectionsConnectionIdPeopleGetResponse = ListConnectionPeopleV1ConnectionsConnectionIdPeopleGetResponses[keyof ListConnectionPeopleV1ConnectionsConnectionIdPeopleGetResponses];
export type WithdrawConnectionFromPersonV1ConnectionsConnectionIdPeopleUserIdDeleteData = {
    body?: never;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
        /**
         * User Id
         */
        user_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/people/{user_id}';
};
export type WithdrawConnectionFromPersonV1ConnectionsConnectionIdPeopleUserIdDeleteErrors = {
    /**
     * Only whoever added the connection may
     */
    403: unknown;
    /**
     * Connection or member not found
     */
    404: unknown;
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type WithdrawConnectionFromPersonV1ConnectionsConnectionIdPeopleUserIdDeleteError = WithdrawConnectionFromPersonV1ConnectionsConnectionIdPeopleUserIdDeleteErrors[keyof WithdrawConnectionFromPersonV1ConnectionsConnectionIdPeopleUserIdDeleteErrors];
export type WithdrawConnectionFromPersonV1ConnectionsConnectionIdPeopleUserIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type WithdrawConnectionFromPersonV1ConnectionsConnectionIdPeopleUserIdDeleteResponse = WithdrawConnectionFromPersonV1ConnectionsConnectionIdPeopleUserIdDeleteResponses[keyof WithdrawConnectionFromPersonV1ConnectionsConnectionIdPeopleUserIdDeleteResponses];
export type LendConnectionToPersonV1ConnectionsConnectionIdPeopleUserIdPutData = {
    body?: never;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
        /**
         * User Id
         */
        user_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/people/{user_id}';
};
export type LendConnectionToPersonV1ConnectionsConnectionIdPeopleUserIdPutErrors = {
    /**
     * Only whoever added the connection may
     */
    403: unknown;
    /**
     * Connection or member not found
     */
    404: unknown;
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type LendConnectionToPersonV1ConnectionsConnectionIdPeopleUserIdPutError = LendConnectionToPersonV1ConnectionsConnectionIdPeopleUserIdPutErrors[keyof LendConnectionToPersonV1ConnectionsConnectionIdPeopleUserIdPutErrors];
export type LendConnectionToPersonV1ConnectionsConnectionIdPeopleUserIdPutResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type LendConnectionToPersonV1ConnectionsConnectionIdPeopleUserIdPutResponse = LendConnectionToPersonV1ConnectionsConnectionIdPeopleUserIdPutResponses[keyof LendConnectionToPersonV1ConnectionsConnectionIdPeopleUserIdPutResponses];
export type GetConnectionEnvironmentV1ConnectionsConnectionIdEnvironmentGetData = {
    body?: never;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/environment';
};
export type GetConnectionEnvironmentV1ConnectionsConnectionIdEnvironmentGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetConnectionEnvironmentV1ConnectionsConnectionIdEnvironmentGetError = GetConnectionEnvironmentV1ConnectionsConnectionIdEnvironmentGetErrors[keyof GetConnectionEnvironmentV1ConnectionsConnectionIdEnvironmentGetErrors];
export type GetConnectionEnvironmentV1ConnectionsConnectionIdEnvironmentGetResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type ListConnectionOauthLinksV1ConnectionsConnectionIdOauthLinksGetData = {
    body?: never;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/oauth-links';
};
export type ListConnectionOauthLinksV1ConnectionsConnectionIdOauthLinksGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListConnectionOauthLinksV1ConnectionsConnectionIdOauthLinksGetError = ListConnectionOauthLinksV1ConnectionsConnectionIdOauthLinksGetErrors[keyof ListConnectionOauthLinksV1ConnectionsConnectionIdOauthLinksGetErrors];
export type ListConnectionOauthLinksV1ConnectionsConnectionIdOauthLinksGetResponses = {
    /**
     * Response List Connection Oauth Links V1 Connections  Connection Id  Oauth Links Get
     *
     * Successful Response
     */
    200: Array<OAuthLinkResponse>;
};
export type ListConnectionOauthLinksV1ConnectionsConnectionIdOauthLinksGetResponse = ListConnectionOauthLinksV1ConnectionsConnectionIdOauthLinksGetResponses[keyof ListConnectionOauthLinksV1ConnectionsConnectionIdOauthLinksGetResponses];
export type ListConnectionConsumersV1ConnectionsConnectionIdConsumersGetData = {
    body?: never;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/consumers';
};
export type ListConnectionConsumersV1ConnectionsConnectionIdConsumersGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListConnectionConsumersV1ConnectionsConnectionIdConsumersGetError = ListConnectionConsumersV1ConnectionsConnectionIdConsumersGetErrors[keyof ListConnectionConsumersV1ConnectionsConnectionIdConsumersGetErrors];
export type ListConnectionConsumersV1ConnectionsConnectionIdConsumersGetResponses = {
    /**
     * Response List Connection Consumers V1 Connections  Connection Id  Consumers Get
     *
     * Successful Response
     */
    200: Array<ConnectionConsumer>;
};
export type ListConnectionConsumersV1ConnectionsConnectionIdConsumersGetResponse = ListConnectionConsumersV1ConnectionsConnectionIdConsumersGetResponses[keyof ListConnectionConsumersV1ConnectionsConnectionIdConsumersGetResponses];
export type GetConnectionToolPoliciesV1ConnectionsConnectionIdToolPoliciesGetData = {
    body?: never;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/tool-policies';
};
export type GetConnectionToolPoliciesV1ConnectionsConnectionIdToolPoliciesGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetConnectionToolPoliciesV1ConnectionsConnectionIdToolPoliciesGetError = GetConnectionToolPoliciesV1ConnectionsConnectionIdToolPoliciesGetErrors[keyof GetConnectionToolPoliciesV1ConnectionsConnectionIdToolPoliciesGetErrors];
export type GetConnectionToolPoliciesV1ConnectionsConnectionIdToolPoliciesGetResponses = {
    /**
     * Successful Response
     */
    200: ConnectionToolPolicies;
};
export type GetConnectionToolPoliciesV1ConnectionsConnectionIdToolPoliciesGetResponse = GetConnectionToolPoliciesV1ConnectionsConnectionIdToolPoliciesGetResponses[keyof GetConnectionToolPoliciesV1ConnectionsConnectionIdToolPoliciesGetResponses];
export type ListConnectionsToolPoliciesV1ConnectionsToolPoliciesGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/tool-policies';
};
export type ListConnectionsToolPoliciesV1ConnectionsToolPoliciesGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListConnectionsToolPoliciesV1ConnectionsToolPoliciesGetError = ListConnectionsToolPoliciesV1ConnectionsToolPoliciesGetErrors[keyof ListConnectionsToolPoliciesV1ConnectionsToolPoliciesGetErrors];
export type ListConnectionsToolPoliciesV1ConnectionsToolPoliciesGetResponses = {
    /**
     * Successful Response
     */
    200: ConnectionsToolPolicies;
};
export type ListConnectionsToolPoliciesV1ConnectionsToolPoliciesGetResponse = ListConnectionsToolPoliciesV1ConnectionsToolPoliciesGetResponses[keyof ListConnectionsToolPoliciesV1ConnectionsToolPoliciesGetResponses];
export type CreateMcpConnectionWithSpecV1ConnectionsMcpWithSpecPostData = {
    body: McpServerConnectionCreateRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/mcp/with-spec';
};
export type CreateMcpConnectionWithSpecV1ConnectionsMcpWithSpecPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateMcpConnectionWithSpecV1ConnectionsMcpWithSpecPostError = CreateMcpConnectionWithSpecV1ConnectionsMcpWithSpecPostErrors[keyof CreateMcpConnectionWithSpecV1ConnectionsMcpWithSpecPostErrors];
export type CreateMcpConnectionWithSpecV1ConnectionsMcpWithSpecPostResponses = {
    /**
     * Successful Response
     */
    201: ConnectionResponse;
};
export type CreateMcpConnectionWithSpecV1ConnectionsMcpWithSpecPostResponse = CreateMcpConnectionWithSpecV1ConnectionsMcpWithSpecPostResponses[keyof CreateMcpConnectionWithSpecV1ConnectionsMcpWithSpecPostResponses];
export type ValidateMcpServerV1ConnectionsMcpValidatePostData = {
    body: ValidateRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/mcp/validate';
};
export type ValidateMcpServerV1ConnectionsMcpValidatePostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ValidateMcpServerV1ConnectionsMcpValidatePostError = ValidateMcpServerV1ConnectionsMcpValidatePostErrors[keyof ValidateMcpServerV1ConnectionsMcpValidatePostErrors];
export type ValidateMcpServerV1ConnectionsMcpValidatePostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type ValidateMcpConnectionV1ConnectionsMcpValidateConnectionPostData = {
    /**
     * Data
     */
    body: {
        [key: string]: unknown;
    };
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/mcp/validate-connection';
};
export type ValidateMcpConnectionV1ConnectionsMcpValidateConnectionPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ValidateMcpConnectionV1ConnectionsMcpValidateConnectionPostError = ValidateMcpConnectionV1ConnectionsMcpValidateConnectionPostErrors[keyof ValidateMcpConnectionV1ConnectionsMcpValidateConnectionPostErrors];
export type ValidateMcpConnectionV1ConnectionsMcpValidateConnectionPostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type CheckMcpConfigurationV1ConnectionsMcpCheckPostData = {
    /**
     * Data
     */
    body: {
        [key: string]: unknown;
    };
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/mcp/check';
};
export type CheckMcpConfigurationV1ConnectionsMcpCheckPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
    /**
     * The MCP manager that validates configurations is unreachable
     */
    503: unknown;
};
export type CheckMcpConfigurationV1ConnectionsMcpCheckPostError = CheckMcpConfigurationV1ConnectionsMcpCheckPostErrors[keyof CheckMcpConfigurationV1ConnectionsMcpCheckPostErrors];
export type CheckMcpConfigurationV1ConnectionsMcpCheckPostResponses = {
    /**
     * Successful Response
     */
    200: unknown;
};
export type GetMcpContainersHealthV1ConnectionsMcpHealthContainersGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/mcp/health/containers';
};
export type GetMcpContainersHealthV1ConnectionsMcpHealthContainersGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetMcpContainersHealthV1ConnectionsMcpHealthContainersGetError = GetMcpContainersHealthV1ConnectionsMcpHealthContainersGetErrors[keyof GetMcpContainersHealthV1ConnectionsMcpHealthContainersGetErrors];
export type GetMcpContainersHealthV1ConnectionsMcpHealthContainersGetResponses = {
    /**
     * Successful Response
     */
    200: McpContainersHealthResponse;
};
export type GetMcpContainersHealthV1ConnectionsMcpHealthContainersGetResponse = GetMcpContainersHealthV1ConnectionsMcpHealthContainersGetResponses[keyof GetMcpContainersHealthV1ConnectionsMcpHealthContainersGetResponses];
export type PreviewOpenapiSpecV1ConnectionsOpenapiPreviewSpecPostData = {
    body: SpecPreviewRequest;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/openapi/preview-spec';
};
export type PreviewOpenapiSpecV1ConnectionsOpenapiPreviewSpecPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type PreviewOpenapiSpecV1ConnectionsOpenapiPreviewSpecPostError = PreviewOpenapiSpecV1ConnectionsOpenapiPreviewSpecPostErrors[keyof PreviewOpenapiSpecV1ConnectionsOpenapiPreviewSpecPostErrors];
export type PreviewOpenapiSpecV1ConnectionsOpenapiPreviewSpecPostResponses = {
    /**
     * Successful Response
     */
    200: SpecPreviewResponse;
};
export type PreviewOpenapiSpecV1ConnectionsOpenapiPreviewSpecPostResponse = PreviewOpenapiSpecV1ConnectionsOpenapiPreviewSpecPostResponses[keyof PreviewOpenapiSpecV1ConnectionsOpenapiPreviewSpecPostResponses];
export type GetCatalogConnectFormV1ConnectionsOpenapiFromCatalogCatalogItemIdGetData = {
    body?: never;
    path: {
        /**
         * Catalog Item Id
         */
        catalog_item_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/openapi/from-catalog/{catalog_item_id}';
};
export type GetCatalogConnectFormV1ConnectionsOpenapiFromCatalogCatalogItemIdGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type GetCatalogConnectFormV1ConnectionsOpenapiFromCatalogCatalogItemIdGetError = GetCatalogConnectFormV1ConnectionsOpenapiFromCatalogCatalogItemIdGetErrors[keyof GetCatalogConnectFormV1ConnectionsOpenapiFromCatalogCatalogItemIdGetErrors];
export type GetCatalogConnectFormV1ConnectionsOpenapiFromCatalogCatalogItemIdGetResponses = {
    /**
     * Successful Response
     */
    200: CatalogConnectFormResponse;
};
export type GetCatalogConnectFormV1ConnectionsOpenapiFromCatalogCatalogItemIdGetResponse = GetCatalogConnectFormV1ConnectionsOpenapiFromCatalogCatalogItemIdGetResponses[keyof GetCatalogConnectFormV1ConnectionsOpenapiFromCatalogCatalogItemIdGetResponses];
export type ConnectCatalogApiV1ConnectionsOpenapiFromCatalogCatalogItemIdPostData = {
    body: CatalogConnectRequest;
    path: {
        /**
         * Catalog Item Id
         */
        catalog_item_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/openapi/from-catalog/{catalog_item_id}';
};
export type ConnectCatalogApiV1ConnectionsOpenapiFromCatalogCatalogItemIdPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ConnectCatalogApiV1ConnectionsOpenapiFromCatalogCatalogItemIdPostError = ConnectCatalogApiV1ConnectionsOpenapiFromCatalogCatalogItemIdPostErrors[keyof ConnectCatalogApiV1ConnectionsOpenapiFromCatalogCatalogItemIdPostErrors];
export type ConnectCatalogApiV1ConnectionsOpenapiFromCatalogCatalogItemIdPostResponses = {
    /**
     * Successful Response
     */
    201: ConnectionResponse;
};
export type ConnectCatalogApiV1ConnectionsOpenapiFromCatalogCatalogItemIdPostResponse = ConnectCatalogApiV1ConnectionsOpenapiFromCatalogCatalogItemIdPostResponses[keyof ConnectCatalogApiV1ConnectionsOpenapiFromCatalogCatalogItemIdPostResponses];
export type AddConnectionToProjectV1ProjectsProjectIdConnectionsPostData = {
    body: AssociationBody;
    path: {
        /**
         * Project Id
         */
        project_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/connections';
};
export type AddConnectionToProjectV1ProjectsProjectIdConnectionsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type AddConnectionToProjectV1ProjectsProjectIdConnectionsPostError = AddConnectionToProjectV1ProjectsProjectIdConnectionsPostErrors[keyof AddConnectionToProjectV1ProjectsProjectIdConnectionsPostErrors];
export type AddConnectionToProjectV1ProjectsProjectIdConnectionsPostResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type AddConnectionToProjectV1ProjectsProjectIdConnectionsPostResponse = AddConnectionToProjectV1ProjectsProjectIdConnectionsPostResponses[keyof AddConnectionToProjectV1ProjectsProjectIdConnectionsPostResponses];
export type RemoveConnectionFromProjectV1ProjectsProjectIdConnectionsConnectionIdDeleteData = {
    body?: never;
    path: {
        /**
         * Project Id
         */
        project_id: string;
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/projects/{project_id}/connections/{connection_id}';
};
export type RemoveConnectionFromProjectV1ProjectsProjectIdConnectionsConnectionIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RemoveConnectionFromProjectV1ProjectsProjectIdConnectionsConnectionIdDeleteError = RemoveConnectionFromProjectV1ProjectsProjectIdConnectionsConnectionIdDeleteErrors[keyof RemoveConnectionFromProjectV1ProjectsProjectIdConnectionsConnectionIdDeleteErrors];
export type RemoveConnectionFromProjectV1ProjectsProjectIdConnectionsConnectionIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type RemoveConnectionFromProjectV1ProjectsProjectIdConnectionsConnectionIdDeleteResponse = RemoveConnectionFromProjectV1ProjectsProjectIdConnectionsConnectionIdDeleteResponses[keyof RemoveConnectionFromProjectV1ProjectsProjectIdConnectionsConnectionIdDeleteResponses];
export type AddConnectionToClientV1ClientsClientIdConnectionsPostData = {
    body: McpInstanceAssociationBody;
    path: {
        /**
         * Client Id
         */
        client_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/clients/{client_id}/connections';
};
export type AddConnectionToClientV1ClientsClientIdConnectionsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type AddConnectionToClientV1ClientsClientIdConnectionsPostError = AddConnectionToClientV1ClientsClientIdConnectionsPostErrors[keyof AddConnectionToClientV1ClientsClientIdConnectionsPostErrors];
export type AddConnectionToClientV1ClientsClientIdConnectionsPostResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type AddConnectionToClientV1ClientsClientIdConnectionsPostResponse = AddConnectionToClientV1ClientsClientIdConnectionsPostResponses[keyof AddConnectionToClientV1ClientsClientIdConnectionsPostResponses];
export type RemoveConnectionFromClientV1ClientsClientIdConnectionsConnectionIdDeleteData = {
    body?: never;
    path: {
        /**
         * Client Id
         */
        client_id: string;
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/clients/{client_id}/connections/{connection_id}';
};
export type RemoveConnectionFromClientV1ClientsClientIdConnectionsConnectionIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RemoveConnectionFromClientV1ClientsClientIdConnectionsConnectionIdDeleteError = RemoveConnectionFromClientV1ClientsClientIdConnectionsConnectionIdDeleteErrors[keyof RemoveConnectionFromClientV1ClientsClientIdConnectionsConnectionIdDeleteErrors];
export type RemoveConnectionFromClientV1ClientsClientIdConnectionsConnectionIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type RemoveConnectionFromClientV1ClientsClientIdConnectionsConnectionIdDeleteResponse = RemoveConnectionFromClientV1ClientsClientIdConnectionsConnectionIdDeleteResponses[keyof RemoveConnectionFromClientV1ClientsClientIdConnectionsConnectionIdDeleteResponses];
export type ListDataplanesV1DataplanesGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/dataplanes';
};
export type ListDataplanesV1DataplanesGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListDataplanesV1DataplanesGetError = ListDataplanesV1DataplanesGetErrors[keyof ListDataplanesV1DataplanesGetErrors];
export type ListDataplanesV1DataplanesGetResponses = {
    /**
     * Response List Dataplanes V1 Dataplanes Get
     *
     * Successful Response
     */
    200: Array<DataplaneResponse>;
};
export type ListDataplanesV1DataplanesGetResponse = ListDataplanesV1DataplanesGetResponses[keyof ListDataplanesV1DataplanesGetResponses];
export type ListDataplaneJoinTokensV1DataplanesJoinTokensGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/dataplanes/join-tokens';
};
export type ListDataplaneJoinTokensV1DataplanesJoinTokensGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListDataplaneJoinTokensV1DataplanesJoinTokensGetError = ListDataplaneJoinTokensV1DataplanesJoinTokensGetErrors[keyof ListDataplaneJoinTokensV1DataplanesJoinTokensGetErrors];
export type ListDataplaneJoinTokensV1DataplanesJoinTokensGetResponses = {
    /**
     * Response List Dataplane Join Tokens V1 Dataplanes Join Tokens Get
     *
     * Successful Response
     */
    200: Array<DataplaneJoinTokenResponse>;
};
export type ListDataplaneJoinTokensV1DataplanesJoinTokensGetResponse = ListDataplaneJoinTokensV1DataplanesJoinTokensGetResponses[keyof ListDataplaneJoinTokensV1DataplanesJoinTokensGetResponses];
export type CreateDataplaneJoinTokenV1DataplanesJoinTokensPostData = {
    body: DataplaneJoinTokenCreate;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/dataplanes/join-tokens';
};
export type CreateDataplaneJoinTokenV1DataplanesJoinTokensPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateDataplaneJoinTokenV1DataplanesJoinTokensPostError = CreateDataplaneJoinTokenV1DataplanesJoinTokensPostErrors[keyof CreateDataplaneJoinTokenV1DataplanesJoinTokensPostErrors];
export type CreateDataplaneJoinTokenV1DataplanesJoinTokensPostResponses = {
    /**
     * Successful Response
     */
    201: DataplaneJoinTokenCreated;
};
export type CreateDataplaneJoinTokenV1DataplanesJoinTokensPostResponse = CreateDataplaneJoinTokenV1DataplanesJoinTokensPostResponses[keyof CreateDataplaneJoinTokenV1DataplanesJoinTokensPostResponses];
export type RevokeDataplaneJoinTokenV1DataplanesJoinTokensTokenIdDeleteData = {
    body?: never;
    path: {
        /**
         * Token Id
         */
        token_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/dataplanes/join-tokens/{token_id}';
};
export type RevokeDataplaneJoinTokenV1DataplanesJoinTokensTokenIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RevokeDataplaneJoinTokenV1DataplanesJoinTokensTokenIdDeleteError = RevokeDataplaneJoinTokenV1DataplanesJoinTokensTokenIdDeleteErrors[keyof RevokeDataplaneJoinTokenV1DataplanesJoinTokensTokenIdDeleteErrors];
export type RevokeDataplaneJoinTokenV1DataplanesJoinTokensTokenIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type RevokeDataplaneJoinTokenV1DataplanesJoinTokensTokenIdDeleteResponse = RevokeDataplaneJoinTokenV1DataplanesJoinTokensTokenIdDeleteResponses[keyof RevokeDataplaneJoinTokenV1DataplanesJoinTokensTokenIdDeleteResponses];
export type RevokeDataplaneV1DataplanesDataplaneIdDeleteData = {
    body?: never;
    path: {
        /**
         * Dataplane Id
         */
        dataplane_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/dataplanes/{dataplane_id}';
};
export type RevokeDataplaneV1DataplanesDataplaneIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type RevokeDataplaneV1DataplanesDataplaneIdDeleteError = RevokeDataplaneV1DataplanesDataplaneIdDeleteErrors[keyof RevokeDataplaneV1DataplanesDataplaneIdDeleteErrors];
export type RevokeDataplaneV1DataplanesDataplaneIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type RevokeDataplaneV1DataplanesDataplaneIdDeleteResponse = RevokeDataplaneV1DataplanesDataplaneIdDeleteResponses[keyof RevokeDataplaneV1DataplanesDataplaneIdDeleteResponses];
export type ListDataplaneRegistryCredentialsV1DataplanesRegistryCredentialsGetData = {
    body?: never;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/dataplanes/registry-credentials';
};
export type ListDataplaneRegistryCredentialsV1DataplanesRegistryCredentialsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListDataplaneRegistryCredentialsV1DataplanesRegistryCredentialsGetError = ListDataplaneRegistryCredentialsV1DataplanesRegistryCredentialsGetErrors[keyof ListDataplaneRegistryCredentialsV1DataplanesRegistryCredentialsGetErrors];
export type ListDataplaneRegistryCredentialsV1DataplanesRegistryCredentialsGetResponses = {
    /**
     * Response List Dataplane Registry Credentials V1 Dataplanes Registry Credentials Get
     *
     * Successful Response
     */
    200: Array<DataplaneRegistryCredentialResponse>;
};
export type ListDataplaneRegistryCredentialsV1DataplanesRegistryCredentialsGetResponse = ListDataplaneRegistryCredentialsV1DataplanesRegistryCredentialsGetResponses[keyof ListDataplaneRegistryCredentialsV1DataplanesRegistryCredentialsGetResponses];
export type CreateDataplaneRegistryCredentialV1DataplanesRegistryCredentialsPostData = {
    body: DataplaneRegistryCredentialCreate;
    path?: never;
    query?: never;
    url: '/v1/workspaces/{workspace}/dataplanes/registry-credentials';
};
export type CreateDataplaneRegistryCredentialV1DataplanesRegistryCredentialsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateDataplaneRegistryCredentialV1DataplanesRegistryCredentialsPostError = CreateDataplaneRegistryCredentialV1DataplanesRegistryCredentialsPostErrors[keyof CreateDataplaneRegistryCredentialV1DataplanesRegistryCredentialsPostErrors];
export type CreateDataplaneRegistryCredentialV1DataplanesRegistryCredentialsPostResponses = {
    /**
     * Successful Response
     */
    201: DataplaneRegistryCredentialResponse;
};
export type CreateDataplaneRegistryCredentialV1DataplanesRegistryCredentialsPostResponse = CreateDataplaneRegistryCredentialV1DataplanesRegistryCredentialsPostResponses[keyof CreateDataplaneRegistryCredentialV1DataplanesRegistryCredentialsPostResponses];
export type DeleteDataplaneRegistryCredentialV1DataplanesRegistryCredentialsCredentialIdDeleteData = {
    body?: never;
    path: {
        /**
         * Credential Id
         */
        credential_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/dataplanes/registry-credentials/{credential_id}';
};
export type DeleteDataplaneRegistryCredentialV1DataplanesRegistryCredentialsCredentialIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteDataplaneRegistryCredentialV1DataplanesRegistryCredentialsCredentialIdDeleteError = DeleteDataplaneRegistryCredentialV1DataplanesRegistryCredentialsCredentialIdDeleteErrors[keyof DeleteDataplaneRegistryCredentialV1DataplanesRegistryCredentialsCredentialIdDeleteErrors];
export type DeleteDataplaneRegistryCredentialV1DataplanesRegistryCredentialsCredentialIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeleteDataplaneRegistryCredentialV1DataplanesRegistryCredentialsCredentialIdDeleteResponse = DeleteDataplaneRegistryCredentialV1DataplanesRegistryCredentialsCredentialIdDeleteResponses[keyof DeleteDataplaneRegistryCredentialV1DataplanesRegistryCredentialsCredentialIdDeleteResponses];
export type PutClientDataplaneV1ClientsClientIdDataplanePutData = {
    body: ClientDataplane;
    path: {
        /**
         * Client Id
         */
        client_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/clients/{client_id}/dataplane';
};
export type PutClientDataplaneV1ClientsClientIdDataplanePutErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type PutClientDataplaneV1ClientsClientIdDataplanePutError = PutClientDataplaneV1ClientsClientIdDataplanePutErrors[keyof PutClientDataplaneV1ClientsClientIdDataplanePutErrors];
export type PutClientDataplaneV1ClientsClientIdDataplanePutResponses = {
    /**
     * Successful Response
     */
    200: ClientResponse;
};
export type PutClientDataplaneV1ClientsClientIdDataplanePutResponse = PutClientDataplaneV1ClientsClientIdDataplanePutResponses[keyof PutClientDataplaneV1ClientsClientIdDataplanePutResponses];
export type ListConnectionAccountsV1ConnectionsConnectionIdAccountsGetData = {
    body?: never;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: {
        /**
         * End User Id
         */
        end_user_id?: string | null;
    };
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/accounts';
};
export type ListConnectionAccountsV1ConnectionsConnectionIdAccountsGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ListConnectionAccountsV1ConnectionsConnectionIdAccountsGetError = ListConnectionAccountsV1ConnectionsConnectionIdAccountsGetErrors[keyof ListConnectionAccountsV1ConnectionsConnectionIdAccountsGetErrors];
export type ListConnectionAccountsV1ConnectionsConnectionIdAccountsGetResponses = {
    /**
     * Successful Response
     */
    200: ConnectionAccountListResponse;
};
export type ListConnectionAccountsV1ConnectionsConnectionIdAccountsGetResponse = ListConnectionAccountsV1ConnectionsConnectionIdAccountsGetResponses[keyof ListConnectionAccountsV1ConnectionsConnectionIdAccountsGetResponses];
export type SetConnectionAccountsV1ConnectionsConnectionIdAccountsPutData = {
    body: ConnectionAccountsRequest;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/accounts';
};
export type SetConnectionAccountsV1ConnectionsConnectionIdAccountsPutErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type SetConnectionAccountsV1ConnectionsConnectionIdAccountsPutError = SetConnectionAccountsV1ConnectionsConnectionIdAccountsPutErrors[keyof SetConnectionAccountsV1ConnectionsConnectionIdAccountsPutErrors];
export type SetConnectionAccountsV1ConnectionsConnectionIdAccountsPutResponses = {
    /**
     * Successful Response
     */
    200: ConnectionAccountsModeResponse;
};
export type SetConnectionAccountsV1ConnectionsConnectionIdAccountsPutResponse = SetConnectionAccountsV1ConnectionsConnectionIdAccountsPutResponses[keyof SetConnectionAccountsV1ConnectionsConnectionIdAccountsPutResponses];
export type DeleteConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdDeleteData = {
    body?: never;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
        /**
         * Account Id
         */
        account_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/accounts/{account_id}';
};
export type DeleteConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdDeleteErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type DeleteConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdDeleteError = DeleteConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdDeleteErrors[keyof DeleteConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdDeleteErrors];
export type DeleteConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdDeleteResponses = {
    /**
     * Successful Response
     */
    204: void;
};
export type DeleteConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdDeleteResponse = DeleteConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdDeleteResponses[keyof DeleteConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdDeleteResponses];
export type ConfirmConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdConfirmPostData = {
    body: ConnectionAccountConfirmRequest;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
        /**
         * Account Id
         */
        account_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/accounts/{account_id}/confirm';
};
export type ConfirmConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdConfirmPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ConfirmConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdConfirmPostError = ConfirmConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdConfirmPostErrors[keyof ConfirmConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdConfirmPostErrors];
export type ConfirmConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdConfirmPostResponses = {
    /**
     * Successful Response
     */
    200: ConnectionAccountResponse;
};
export type ConfirmConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdConfirmPostResponse = ConfirmConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdConfirmPostResponses[keyof ConfirmConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdConfirmPostResponses];
export type CreateConnectSessionV1ConnectionsConnectionIdConnectSessionsPostData = {
    body: ConnectSessionRequest;
    path: {
        /**
         * Connection Id
         */
        connection_id: string;
    };
    query?: never;
    url: '/v1/workspaces/{workspace}/connections/{connection_id}/connect-sessions';
};
export type CreateConnectSessionV1ConnectionsConnectionIdConnectSessionsPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type CreateConnectSessionV1ConnectionsConnectionIdConnectSessionsPostError = CreateConnectSessionV1ConnectionsConnectionIdConnectSessionsPostErrors[keyof CreateConnectSessionV1ConnectionsConnectionIdConnectSessionsPostErrors];
export type CreateConnectSessionV1ConnectionsConnectionIdConnectSessionsPostResponses = {
    /**
     * Successful Response
     */
    201: ConnectSessionResponse;
};
export type CreateConnectSessionV1ConnectionsConnectionIdConnectSessionsPostResponse = CreateConnectSessionV1ConnectionsConnectionIdConnectSessionsPostResponses[keyof CreateConnectSessionV1ConnectionsConnectionIdConnectSessionsPostResponses];
export type ConnectPageV1ConnectTokenGetData = {
    body?: never;
    path: {
        /**
         * Token
         */
        token: string;
    };
    query?: {
        /**
         * Host
         *
         * The host the visitor has the page open on. A link opens only on the address it was made for.
         */
        host?: string;
    };
    url: '/v1/connect/{token}';
};
export type ConnectPageV1ConnectTokenGetErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ConnectPageV1ConnectTokenGetError = ConnectPageV1ConnectTokenGetErrors[keyof ConnectPageV1ConnectTokenGetErrors];
export type ConnectPageV1ConnectTokenGetResponses = {
    /**
     * Successful Response
     */
    200: ConnectPageResponse;
};
export type ConnectPageV1ConnectTokenGetResponse = ConnectPageV1ConnectTokenGetResponses[keyof ConnectPageV1ConnectTokenGetResponses];
export type ConnectStartV1ConnectTokenStartPostData = {
    body?: never;
    path: {
        /**
         * Token
         */
        token: string;
    };
    query?: {
        /**
         * Host
         *
         * The host the visitor has the page open on. A link opens only on the address it was made for.
         */
        host?: string;
    };
    url: '/v1/connect/{token}/start';
};
export type ConnectStartV1ConnectTokenStartPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ConnectStartV1ConnectTokenStartPostError = ConnectStartV1ConnectTokenStartPostErrors[keyof ConnectStartV1ConnectTokenStartPostErrors];
export type ConnectStartV1ConnectTokenStartPostResponses = {
    /**
     * Successful Response
     */
    200: ConnectStartResponse;
};
export type ConnectStartV1ConnectTokenStartPostResponse = ConnectStartV1ConnectTokenStartPostResponses[keyof ConnectStartV1ConnectTokenStartPostResponses];
export type ConnectFinishV1ConnectFinishPostData = {
    body: ConnectFinishRequest;
    path?: never;
    query?: never;
    url: '/v1/connect/finish';
};
export type ConnectFinishV1ConnectFinishPostErrors = {
    /**
     * Validation Error
     */
    422: HttpValidationError;
};
export type ConnectFinishV1ConnectFinishPostError = ConnectFinishV1ConnectFinishPostErrors[keyof ConnectFinishV1ConnectFinishPostErrors];
export type ConnectFinishV1ConnectFinishPostResponses = {
    /**
     * Successful Response
     */
    200: ConnectFinishResponse;
};
export type ConnectFinishV1ConnectFinishPostResponse = ConnectFinishV1ConnectFinishPostResponses[keyof ConnectFinishV1ConnectFinishPostResponses];

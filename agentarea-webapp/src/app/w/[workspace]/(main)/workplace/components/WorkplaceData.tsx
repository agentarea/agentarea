import { getTranslations } from "next-intl/server";
import type {
  AgentResponse,
  PolicyRuleResponse,
  ProjectResponse,
} from "@/api/client/types.gen";
import { getAgents } from "@/components/actions";
import { WorkplaceChat } from "@/components/Chat/WorkplaceChat";
import { WorkplaceOnboarding } from "@/components/Chat/WorkplaceOnboarding";
import { WorkplaceStart } from "@/components/Chat/WorkplaceStart";
import { FreeComputeNotice } from "@/components/FreeComputeNotice";
import {
  getConnection,
  listConnections,
  listModelInstances,
  listPolicies,
  listProjects,
} from "@/lib/api";
import { getBalance } from "@/lib/api-dashboard";
import { apiErrorMessage } from "@/lib/api-errors";
import { onlyOwnModelsRun } from "@/lib/free-compute";
import { loadRunOptions } from "@/lib/run-options";
import { getViewerCapabilities } from "@/lib/workspace-context";
import { loadWorkplaceSuggestions } from "./loadWorkplaceSuggestions";

/**
 * Server data loader for the workplace, isolated behind a <Suspense> boundary in
 * page.tsx. The page renders its ContentBlock shell instantly; this component
 * streams the chat in once the reads it genuinely blocks on resolve.
 *
 * Three groups, not one fan-out, because they are not owed to the user at the
 * same time:
 *  - these three decide whether the workplace can be used at all, so the first
 *    paint waits for them and they go together;
 *  - the model list only answers a question the onboarding screen asks, so
 *    it is read only when there are no agents;
 *  - the starter chips are a prompt, so their promise is handed down unawaited
 *    and a <Suspense> fills them in afterwards.
 */
export async function WorkplaceData({
  agentId,
  prompt,
  connectionId,
}: {
  /** The agent to start with, when the link names one. */
  agentId?: string;
  /** Text to put in the composer, when the link carries one. */
  prompt?: string;
  /** A connection to attach to the first task, when the link names one. */
  connectionId?: string;
} = {}) {
  const [tPage, tAdmin, { canAdminister }] = await Promise.all([
    getTranslations("WorkplacePage"),
    getTranslations("AdminOnly"),
    getViewerCapabilities(),
  ]);

  const [
    { data: agentsData, error },
    { data: projectsData },
    policiesRes,
    connectionRes,
  ] = await Promise.all([
    getAgents(),
    listProjects(),
    canAdminister ? listPolicies({ enabled: true }) : null,
    connectionId ? getConnection(connectionId) : null,
  ]);
  // A connection the caller cannot read is simply not attached.
  const initialConnections = connectionRes?.data
    ? [{ id: connectionRes.data.id, name: connectionRes.data.name }]
    : undefined;

  if (error) {
    return (
      <div className="flex h-full items-center justify-center">
        <p className="text-status-danger">{tPage("failedToLoadAgents")}</p>
      </div>
    );
  }

  type AgentWithDisplay = AgentResponse & { icon?: string | null };
  const [runOptions, balance] = await Promise.all([
    loadRunOptions(),
    getBalance(),
  ]);
  // Only the agents the viewer may run: picking one they may not only ends in
  // "Permission denied" on send. The workspace's AgentArea agent comes first.
  const runnable = (
    (agentsData as AgentWithDisplay[] | undefined) ?? []
  ).filter((agent) => agent.can_invoke);
  const agents = runnable.map((agent) => ({
    id: String(agent.id),
    name: agent.name,
    description: agent.description,
    icon: agent.icon ?? null,
    modelId: agent.model_id ?? null,
    client: agent.client ?? null,
    isPlatform: agent.is_platform ?? false,
  }));
  const platformAgentId = runnable.find((agent) => agent.is_platform)?.id;

  const projects =
    (projectsData as ProjectResponse[] | undefined)?.map((project) => ({
      id: String(project.id),
      name: project.name,
      description: project.description,
    })) || [];

  let policiesNotice: { text: string; isError: boolean } | null = null;
  if (!policiesRes) {
    policiesNotice = { text: tAdmin("hints.pickTaskPolicy"), isError: false };
  } else if (policiesRes.error || !policiesRes.data) {
    console.error("Failed to load task policies", policiesRes.error);
    policiesNotice = {
      text: apiErrorMessage(policiesRes, tPage("policiesLoadFailed")),
      isError: true,
    };
  }

  const taskPolicies =
    (policiesRes?.data as PolicyRuleResponse[] | undefined)?.map((policy) => ({
      id: String(policy.id),
      name: formatPolicyName(policy),
      description: formatPolicyDescription(policy),
      policy: {
        id: String(policy.id),
        target: policy.target,
        effect: policy.effect,
        params: policy.params ?? {},
      },
    })) || [];

  // Deliberately not awaited: the chat renders now, the chips arrive after.
  const badgeSuggestions = loadWorkplaceSuggestions(
    agents.map(({ id, name }) => ({ id, name }))
  );

  // A link may name the agent; otherwise the chat goes to the AgentArea agent,
  // and only a workspace without one falls back to the first agent.
  // With neither a plan nor money only an agent on a harness or on a model of
  // the workspace's own can run, so that one comes first, and without any the
  // composer gives way to what does work.
  const ownModels = new Set(
    runOptions?.models
      .filter((model) => model.instance.managed_by !== "platform")
      .map((model) => model.id)
  );
  const ownOnly =
    runOptions !== null &&
    balance.status === "ready" &&
    onlyOwnModelsRun(balance.balance);
  const runsOnOwn = agents.find(
    (agent) =>
      agent.client || (agent.modelId !== null && ownModels.has(agent.modelId))
  );
  const defaultAgent =
    agents.find((agent) => agent.id === agentId) ??
    (ownOnly ? runsOnOwn : undefined) ??
    agents.find((agent) => agent.id === platformAgentId) ??
    agents[0] ??
    null;

  // Only the onboarding screen asks whether a model exists, and it is the
  // screen nobody sees twice — so the read happens on that branch alone
  // instead of on every visit to a working workplace.
  const body =
    ownOnly && !runsOnOwn ? (
      <WorkplaceStart
        connectionCount={await countConnections()}
        hasOwnModel={ownModels.size > 0}
      />
    ) : defaultAgent ? (
      <WorkplaceChat
        initialAgent={defaultAgent}
        initialInput={prompt}
        initialConnections={initialConnections}
        availableAgents={agents}
        availableProjects={projects}
        availableTaskPolicies={taskPolicies}
        runOptions={runOptions}
        badgeSuggestions={badgeSuggestions}
      />
    ) : (
      <WorkplaceOnboarding
        hasModels={await hasAnyModel()}
        badgeSuggestions={badgeSuggestions}
      />
    );

  return (
    <div className="relative h-full w-full overflow-hidden">
      <div className="absolute inset-0 bg-[url('/lines.png')] dark:bg-[url('/lines-dark.png')] bg-[size:450px_450px] bg-center bg-repeat opacity-20 pointer-events-none" />
      <div className="relative z-1 flex h-full flex-col p-4">
        <FreeComputeNotice className="mx-auto w-full max-w-3xl shrink-0" />
        <div className="min-h-0 flex-1">{body}</div>
        {defaultAgent && !(ownOnly && !runsOnOwn) && policiesNotice && (
          <p
            role={policiesNotice.isError ? "alert" : undefined}
            className={
              policiesNotice.isError
                ? "shrink-0 pt-2 text-center text-caption text-status-danger"
                : "shrink-0 pt-2 text-center text-caption text-muted-foreground"
            }
          >
            {policiesNotice.text}
          </p>
        )}
      </div>
    </div>
  );
}

// A model instance, not a provider config: an agent is created against a model,
// so a provider with no models connected still leaves step one unfinished.
async function hasAnyModel(): Promise<boolean> {
  const { data } = await listModelInstances();
  return (data?.length ?? 0) > 0;
}

/** The connections people made here, without those the platform supplies. */
async function countConnections(): Promise<number> {
  const { data } = await listConnections();
  return (data ?? []).filter((connection) => !connection.managed_by).length;
}

function formatPolicyName(policy: PolicyRuleResponse) {
  const effect = String(policy.effect ?? "policy");
  const target = String(policy.target ?? "*");
  return `${effect} ${target}`;
}

function formatPolicyDescription(policy: PolicyRuleResponse) {
  const subjectType = String(policy.subject_type ?? "workspace");
  const priority = Number.isFinite(policy.priority) ? policy.priority : 0;
  return `${subjectType} - priority ${priority}`;
}

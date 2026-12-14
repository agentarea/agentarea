import { getTranslations } from "next-intl/server";
import type {
  AgentResponse,
  ExecutionHistoryResponse,
  ExecutionMetricsResponse,
  TriggerResponse,
} from "@/api/client/types.gen";
import {
  getAgent,
  getTrigger,
  getTriggerExecutions,
  getTriggerMetrics,
} from "@/lib/api";
import { nextCronRun } from "@/lib/cron/nextCronRun";
import { requireApiData } from "@/lib/server-resource";
import { getTriggerStatusPresentation } from "@/lib/status";
import { normalizeTaskParameters } from "../../components/taskParameters";
import {
  describeTriggerSchedule,
  describeTriggerSources,
  getTriggerDisplayName,
  getTriggerHealth,
} from "../../components/triggerDisplay";
import { triggerFeeds } from "../../components/triggerFeeds";
import {
  TriggerOverviewView,
  type TriggerOverviewModel,
} from "./TriggerOverviewView";

/** How many past runs the overview shows before deferring to the tab. */
const RECENT_EXECUTIONS = 5;

/**
 * Data container for the trigger overview: loads the trigger, the stream it
 * listens to, its execution metrics, the last few runs and the agent it
 * orchestrates, then hands a plain view model to
 * {@link TriggerOverviewView}.
 */

/**
 * When the trigger next fires. Only a schedule has a next run — a webhook or a
 * stream waits for something to arrive — and a switched-off one has none. The
 * API's `next_run_time` is never filled in, so it is worked out from the cron
 * expression in the trigger's timezone unless the API does send one.
 */
function nextRunTime(trigger: TriggerResponse): string | null {
  if (!trigger.is_active || !trigger.cron_expression) return null;
  if (trigger.next_run_time) return trigger.next_run_time;
  return (
    nextCronRun(
      trigger.cron_expression,
      trigger.timezone,
      new Date()
    )?.toISOString() ?? null
  );
}
export async function TriggerOverview({ triggerId }: { triggerId: string }) {
  const trigger = requireApiData<TriggerResponse>(
    await getTrigger(triggerId),
    "trigger"
  );

  const isStream = trigger.trigger_type === "stream";

  // Metrics and history are supporting detail: a trigger that has never run
  // still has an overview, so their failures degrade the page instead of
  // taking it down. No `hours` means the whole history — the page answers
  // "what has this automation done and cost", not "what did it do today".
  const [metricsResponse, executionsResponse, agentResponse, feeds, tCommon] =
    await Promise.all([
      getTriggerMetrics(triggerId),
      getTriggerExecutions(triggerId, {
        page: 1,
        page_size: RECENT_EXECUTIONS,
      }),
      getAgent(trigger.agent_id),
      isStream && trigger.stream_id
        ? triggerFeeds([trigger])
        : Promise.resolve(null),
      getTranslations("TriggersPage"),
    ]);

  const metrics = metricsResponse.data as ExecutionMetricsResponse | undefined;
  const executions =
    (executionsResponse.data as ExecutionHistoryResponse | undefined)
      ?.executions ?? [];
  const agent = agentResponse.data as AgentResponse | undefined;
  const feed = trigger.stream_id ? feeds?.get(trigger.stream_id) : undefined;
  const sources = feed
    ? describeTriggerSources({ ...trigger, sources: feed.sources })
    : "";

  const taskParameters = normalizeTaskParameters(trigger.task_parameters);
  const isCron = trigger.trigger_type === "cron";

  const model: TriggerOverviewModel = {
    triggerId,
    name: trigger.name,
    description: trigger.description,
    sourceName: getTriggerDisplayName(trigger, (type) =>
      tCommon(`type.${type}`)
    ),
    // describeTriggerSchedule has no translator to call, so it does not
    // cover stream triggers; the phrase is resolved here instead.
    scheduleText: !isStream
      ? describeTriggerSchedule(trigger)
      : feed?.platform
        ? tCommon("onAgentTasks")
        : sources
          ? tCommon("onSourceEvents", { source: sources })
          : tCommon("onStreamEvents"),
    status: getTriggerStatusPresentation(getTriggerHealth(trigger)),
    agent: agent ? { id: agent.slug || agent.id, name: agent.name } : null,
    taskText: taskParameters.text,
    skills: taskParameters.skills,
    connections: taskParameters.connections,
    files: taskParameters.files,
    cron: isCron
      ? {
          expression: trigger.cron_expression ?? null,
          timezone: trigger.timezone ?? null,
        }
      : null,
    session: isStream ? (trigger.session ?? null) : null,
    batch: isStream ? (trigger.batch ?? null) : null,
    failure: {
      consecutive: trigger.consecutive_failures,
      threshold: trigger.failure_threshold,
    },
    needsOwner: trigger.status === "needs_owner",
    isStream,
    stream: trigger.stream_id
      ? {
          id: trigger.stream_id,
          name: feed?.name ?? null,
          platform: feed?.platform ?? false,
          sources: feed?.sources ?? [],
          lastEventAt: trigger.last_event_at ?? null,
        }
      : null,
    lastExecutionAt: trigger.last_execution_at ?? null,
    nextRunTime: nextRunTime(trigger),
    metrics: metrics
      ? {
          total: metrics.total_executions,
          successful: metrics.successful_executions,
          failed: metrics.failed_executions,
          attempted:
            metrics.successful_executions +
            metrics.failed_executions +
            metrics.timeout_executions,
          /** Already a percentage, 0-100. */
          successRate: metrics.success_rate,
          avgMs: metrics.avg_execution_time_ms,
          totalCost: metrics.total_cost_usd ?? 0,
          avgCost: metrics.avg_cost_usd ?? 0,
          costedRuns: metrics.costed_executions ?? 0,
        }
      : null,
    executions,
  };

  return <TriggerOverviewView model={model} />;
}

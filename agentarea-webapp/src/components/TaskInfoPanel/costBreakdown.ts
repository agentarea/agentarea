import type {
  TaskCost,
  TaskCostModel,
  TaskCostTool,
} from "@/api/client/types.gen";
import type { Delegation } from "@/lib/events/delegation";

/** An agent's model use folded into one line: which models, how much of them. */
export interface ModelUsage {
  /** Model names without the provider prefix, each once. */
  models: string[];
  calls: number;
  tokens: number;
  amount: number;
}

export interface AgentCost {
  usage: ModelUsage;
  tools: TaskCostTool[];
  /** Its models and tools together. */
  total: number;
}

export interface SubtaskCost extends AgentCost {
  taskId: string;
  agentId: string;
  /** The agent's name; else what the parent's delegation event calls it. */
  agentName: string | null;
  status: string;
}

export interface CostBreakdown {
  /** The ledger's currency, which every amount here is in. */
  currency: string;
  total: number;
  /** Charged to the workspace balance. */
  charged: number;
  /** Billed to the workspace's own provider keys. */
  ownKeys: number;
  own: AgentCost;
  subtasks: SubtaskCost[];
}

function shortName(model: string): string {
  return model.slice(model.lastIndexOf("/") + 1);
}

function usageOf(models: TaskCostModel[]): ModelUsage {
  return {
    models: [...new Set(models.map((m) => shortName(m.name)))],
    calls: models.reduce((sum, m) => sum + m.calls, 0),
    tokens: models.reduce((sum, m) => sum + m.tokens, 0),
    amount: models.reduce((sum, m) => sum + m.amount, 0),
  };
}

function agentCost(models: TaskCostModel[], tools: TaskCostTool[]): AgentCost {
  const usage = usageOf(models);
  return {
    usage,
    tools,
    total: usage.amount + tools.reduce((sum, t) => sum + t.amount, 0),
  };
}

/** What the task cost and on what, from its ledger, subtasks named by their delegations. */
export function costBreakdown(
  cost: TaskCost,
  delegations: Delegation[]
): CostBreakdown {
  return {
    currency: cost.currency,
    total: cost.total,
    charged: cost.charged,
    ownKeys: cost.own_keys,
    own: agentCost(cost.models, cost.tools),
    subtasks: cost.subtasks.map((s) => ({
      ...agentCost(s.models, s.tools),
      total: s.total,
      taskId: s.task_id,
      agentId: s.agent_id,
      agentName:
        s.agent_name ??
        delegations.find((d) => d.childTaskId === s.task_id)?.agentName ??
        null,
      status: s.status,
    })),
  };
}

/** The tools worth showing under what a task spent: the paid ones first, then
 * the free ones of a connection; the platform's own free built-ins (completion,
 * a question to the user) are not spending and are left out. */
export function spentOnTools(tools: TaskCostTool[]): TaskCostTool[] {
  return tools
    .filter((tool) => tool.amount > 0 || tool.server || tool.connection_id)
    .sort((a, b) => b.amount - a.amount);
}

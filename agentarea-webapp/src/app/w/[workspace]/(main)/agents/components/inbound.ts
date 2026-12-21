import type { EntityIdentity } from "@/lib/entity-identity";
import type { SourceDisplay } from "@/lib/sourceDisplay";
import type { AgentToolIcon } from "@/utils/agentToolIcons";

type Lane = "channel" | "event" | "schedule";

type AgentRef = {
  id: string;
  slug?: string | null;
  name: string;
  tools?: ReadonlyArray<{ type?: string; name: string }> | null;
};

/** One way tasks arrive: a trigger, and what feeds it. */
export type InboundItem = {
  /** The trigger's name. */
  name: string;
  /** The kind of thing that feeds it, as the catalog names it: "Telegram". */
  via: string | null;
  /** Its logo chain, from the first source feeding it. */
  identity: EntityIdentity | null;
  /** A schedule's cron expression. */
  cron: string | null;
};

/** Where an agent takes tasks from besides a person starting one. */
export type AgentInbound = {
  /** Chats: Telegram, Slack and the like; a message continues the same task. */
  channel: InboundItem[];
  /** Events: each one starts its own task. */
  event: InboundItem[];
  /** Schedules. */
  schedule: InboundItem[];
  /** Agents that hand it tasks, by name. */
  delegators: string[];
};

type InboundTrigger = {
  agent_id: string;
  name: string;
  is_active?: boolean;
  lane: Lane;
  sources?: ReadonlyArray<Pick<SourceDisplay, "identity" | "typeName">>;
  cron_expression?: string | null;
};

/**
 * The ways tasks reach `agent`: its active triggers by lane, and the agents
 * that delegate to it. An agent names a delegate by its slug or its id.
 */
export function agentInbound(
  agent: AgentRef,
  triggers: ReadonlyArray<InboundTrigger>,
  agents: ReadonlyArray<AgentRef>
): AgentInbound {
  const out: AgentInbound = {
    channel: [],
    event: [],
    schedule: [],
    delegators: [],
  };
  for (const trigger of triggers) {
    if (trigger.agent_id !== agent.id || trigger.is_active === false) continue;
    const source = trigger.sources?.[0];
    out[trigger.lane].push({
      name: trigger.name,
      via: source?.typeName ?? null,
      identity: source?.identity ?? null,
      cron: trigger.cron_expression ?? null,
    });
  }
  const refs = new Set([agent.id, agent.slug].filter(Boolean));
  for (const other of agents) {
    if (other.id === agent.id) continue;
    if (
      (other.tools ?? []).some(
        (tool) => tool.type === "agent" && refs.has(tool.name)
      )
    ) {
      out.delegators.push(other.name);
    }
  }
  return out;
}

/** The kinds of channel among `items`, the first of each: one logo per kind. */
export function channelKinds(items: readonly InboundItem[]): InboundItem[] {
  const seen = new Set<string | null>();
  return items.filter((item) => {
    if (seen.has(item.via)) return false;
    seen.add(item.via);
    return true;
  });
}

/**
 * An agent's tools as the list reads them: the outside apps it is connected
 * to, and the platform's own tools. A delegation is not a tool here: it shows
 * on the agent it reaches, as where that agent's tasks come from.
 */
export function splitAgentTools(icons: readonly AgentToolIcon[]): {
  connections: AgentToolIcon[];
  builtin: AgentToolIcon[];
} {
  return {
    connections: icons.filter(
      (t) => t.kind === "mcp" || t.kind === "openapi" || t.kind === "connection"
    ),
    builtin: icons.filter((t) => t.kind === "builtin"),
  };
}

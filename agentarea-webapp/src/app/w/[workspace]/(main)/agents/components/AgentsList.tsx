import { getTranslations } from "next-intl/server";
import { AgentAvatar } from "@/components/AgentAvatar";
import { BundleBadge } from "@/components/BundleBadge";
import GridAndTableViews from "@/components/GridAndTableViews/GridAndTableViews";
import { Hint } from "@/components/ui/hint";
import { agentPath, type Agent } from "@/types";
import type { AgentToolIcon } from "@/utils/agentToolIcons";
import AgentCard from "./AgentCard";
import {
  AGENT_COLUMNS,
  agentColumnLayout,
  AGENTS_GRID_CLASS,
  AGENTS_TABLE_CLASS,
} from "./agentColumns";
import { AgentInbound } from "./AgentInbound";
import { AgentLastTask, type LastTask } from "./AgentLastTask";
import { AgentModel } from "./AgentModel";
import { AgentConnections } from "./AgentToolIcons";
import type { AgentInbound as Inbound } from "./inbound";

type AgentWithToolIcons = Agent & {
  tool_icons?: AgentToolIcon[];
  last_task?: LastTask | null;
  inbound?: Inbound;
};

interface AgentsListProps {
  initialAgents: AgentWithToolIcons[];
  viewMode?: string;
}

export default async function AgentsList({
  initialAgents,
  viewMode = "grid",
}: AgentsListProps) {
  const t = await getTranslations("AgentsPage");

  const renderers = {
    // Where the agent came from rides with its name: a bundle install says so.
    name: (value: string, item: Agent) => (
      <div className="flex min-w-0 items-center gap-2">
        <AgentAvatar agent={item} size="xs" />
        <span className="min-w-0 truncate font-medium">{value}</span>
        {item.bundle && (
          <BundleBadge
            label={item.bundle}
            title={`${t("fromBundle", { name: item.bundle })}\n${t("fromBundleHint")}`}
            className="max-w-[140px]"
            wrapperClassName="ml-auto shrink-0"
          />
        )}
      </div>
    ),
    // The cell is one cut line; the whole text is on hover.
    description: (value: string) => (
      <Hint label={value}>
        <span className="block truncate text-caption text-muted-foreground">
          {value || "-"}
        </span>
      </Hint>
    ),
    model_info: (_value: unknown, item: Agent) => <AgentModel agent={item} />,
    last_task: (value: LastTask | null) => <AgentLastTask task={value} />,
    inbound: (_value: unknown, item: AgentWithToolIcons) => (
      <AgentInbound inbound={item.inbound} />
    ),
    tools: (_value: unknown, item: AgentWithToolIcons) => (
      <AgentConnections tools={item.tool_icons ?? []} />
    ),
  };

  const agentColumns = AGENT_COLUMNS.map((column) => ({
    accessor: column.accessor,
    header: t(column.labelKey),
    ...agentColumnLayout(column),
    rowLink: column.accessor === "name",
    render: renderers[column.accessor as keyof typeof renderers],
  }));

  // Built-in catalog agents are discovered via Explore, not mixed into this list.
  return (
    <GridAndTableViews
      viewMode={viewMode}
      data={initialAgents}
      columns={agentColumns}
      rowHref={agentPath}
      tableClassName={AGENTS_TABLE_CLASS}
      wrapCardContent={false}
      gridClassName={AGENTS_GRID_CLASS}
      emptyState={null}
      cardContent={(agent) => <AgentCard agent={agent} />}
    />
  );
}

import { createElement } from "react";
import { Boxes, Plug, Sparkles } from "lucide-react";
import {
  getAgentIconComponent,
  resolveAgentIdentity,
} from "@/lib/agent-identity";
import { EntityAvatar } from "@/components/ui/entity-avatar";
import { ProviderIcon } from "@/components/ui/provider-icon";
import { agentSkillViews, type Agent } from "@/types/agent";
import { InstallAgentButton } from "./InstallAgentButton";

/**
 * Read-only preview for a built-in catalog agent that has not been forked into
 * the workspace. Catalog agents have no tasks, spend, or guardrails, so we show
 * what the template contains plus an "Add to workspace" CTA instead of the
 * operational dashboard.
 */
export function CatalogAgentPreview({
  agent,
  agentRef,
}: {
  agent: Agent;
  agentRef: string;
}) {
  const { hue, iconKey } = resolveAgentIdentity(agent);
  const HeroIcon = getAgentIconComponent(iconKey);

  const modelLabel =
    agent.model_info?.config_name ||
    agent.model_info?.model_display_name ||
    agent.model_id ||
    null;
  const providerName = agent.model_info?.provider_name || null;
  const providerIconUrl = agent.model_info?.provider_icon_url || null;

  const skills = agentSkillViews(agent.skills);
  let mcpCount = 0;
  let openapiCount = 0;
  for (const tool of agent.tools ?? []) {
    if (tool.type !== "connection") continue;
    if (tool.kind === "mcp") mcpCount += 1;
    else if (tool.kind === "openapi") openapiCount += 1;
  }
  const connectionsCount = mcpCount + openapiCount;

  return (
    <div className="mx-auto w-full max-w-[1180px]">
      {/* ===== hero ===== */}
      <header className="flex items-start gap-4 pb-5">
        <EntityAvatar
          size={50}
          rounded={14}
          hue={hue}
          icon={createElement(HeroIcon, { strokeWidth: 1.85 })}
          aria-hidden
        />

        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-page-title font-semibold tracking-tight">
              {agent.name}
            </h2>
            <span className="inline-flex items-center gap-1.5 rounded-full bg-accent-subtle px-2.5 py-0.5 text-caption font-semibold text-accent-subtle-foreground">
              <Sparkles className="h-3 w-3" />
              Catalog template
            </span>
          </div>

          {agent.description && (
            <p className="mt-1 max-w-[640px] text-compact text-muted-foreground">
              {agent.description}
            </p>
          )}

          {modelLabel && (
            <div className="mt-2.5 flex flex-wrap items-center gap-x-3 gap-y-1.5 text-caption text-muted-foreground">
              <span className="inline-flex items-center gap-1.5 [&>svg]:text-muted-foreground">
                {providerIconUrl ? (
                  <ProviderIcon
                    iconUrl={providerIconUrl}
                    name={providerName || modelLabel}
                    size="sm"
                  />
                ) : (
                  <Boxes className="h-3.5 w-3.5" />
                )}
                <span className="font-medium text-muted-foreground">
                  {modelLabel}
                </span>
              </span>
            </div>
          )}

          <div className="mt-4">
            <InstallAgentButton agentRef={agentRef} />
          </div>
        </div>
      </header>

      {/* ===== what's included ===== */}
      <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-2">
        <Card>
          <CardHead icon={<Sparkles className="h-3.5 w-3.5" />} title="Skills" />
          {skills.length === 0 ? (
            <EmptyRow text="No skills bundled." />
          ) : (
            skills.map((s) => (
              <div
                key={s.id}
                className="border-b border-border/60 px-[15px] py-3 last:border-b-0"
              >
                <div className="text-control font-medium">{s.name}</div>
                {s.description && (
                  <div className="truncate text-meta text-muted-foreground">
                    {s.description}
                  </div>
                )}
              </div>
            ))
          )}
        </Card>

        <Card>
          <CardHead icon={<Plug className="h-3.5 w-3.5" />} title="Connections" />
          {connectionsCount === 0 ? (
            <EmptyRow text="No connections required." />
          ) : (
            <div className="px-[15px] py-3 text-compact text-muted-foreground">
              {mcpCount} MCP · {openapiCount} API
            </div>
          )}
        </Card>
      </div>

      <p className="mt-4 px-1 text-meta text-muted-foreground">
        This is a read-only built-in template. Adding it to your workspace
        creates an editable copy you own — its tasks, budgets and approvals are
        then governed like any other agent.
      </p>
    </div>
  );
}

function Card({ children }: { children: React.ReactNode }) {
  return (
    <div className="overflow-hidden rounded-xl border border-border bg-card">
      {children}
    </div>
  );
}

function CardHead({
  icon,
  title,
}: {
  icon: React.ReactNode;
  title: string;
}) {
  return (
    <div className="flex items-center gap-2.5 border-b border-border/60 px-[15px] py-2.5">
      <span className="grid h-[23px] w-[23px] place-items-center rounded-md bg-muted text-muted-foreground">
        {icon}
      </span>
      <span className="flex-1 text-compact font-semibold">{title}</span>
    </div>
  );
}

function EmptyRow({ text }: { text: string }) {
  return (
    <div className="px-[15px] py-7 text-center text-caption text-muted-foreground">
      {text}
    </div>
  );
}

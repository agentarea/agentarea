import { getTranslations } from "next-intl/server";
import { getBuiltinToolLabel } from "@/app/w/[workspace]/(main)/agents/create/utils/builtinToolUtils";
import { loadWorkspaceMembers } from "@/app/w/[workspace]/(main)/members/workspaceMembers";
import EmptyState from "@/components/EmptyState";
import {
  getAgent,
  getAgentVersion,
  listAgents,
  listAgentVersions,
  listClients,
  listConnections,
  listModelInstances,
} from "@/lib/api";
import { requireApiData } from "@/lib/server-resource";
import { diffVersions, type VersionItem } from "../versionDiff";
import RestoreVersionButton from "./RestoreVersionButton";
import VersionChanges from "./VersionChanges";
import VersionCompareSwitch from "./VersionCompareSwitch";
import VersionList from "./VersionList";

type Named = { id: string; name: string };

/** A name the page reads better with; without it an item shows its short id. */
async function names(
  load: Promise<{ data?: Named[] | null; error?: unknown }>,
  what: string
): Promise<[string, string][]> {
  try {
    const { data, error } = await load;
    if (error) console.error(`Failed to load ${what} for version names`, error);
    return (data ?? []).map(({ id, name }) => [id, name]);
  } catch (error) {
    console.error(`Failed to load ${what} for version names`, error);
    return [];
  }
}

/**
 * The agent's saved versions beside what the picked one changed: from the
 * version before it, or from what the agent runs now.
 */
export default async function AgentVersionsContent({
  agentRef,
  picked,
  againstCurrent,
}: {
  agentRef: string;
  picked: number | null;
  againstCurrent: boolean;
}) {
  const [agentRes, versionsRes, t] = await Promise.all([
    getAgent(agentRef),
    listAgentVersions(agentRef),
    getTranslations("AgentsPage.versionsPage"),
  ]);
  const agent = requireApiData(agentRes, "agent");
  const versions = requireApiData(versionsRes, "agent versions");
  if (versions.length === 0) {
    return <EmptyState title={t("empty")} description={t("emptyHint")} />;
  }

  const current = versions[0];
  const number = picked ?? current.number;
  const base = againstCurrent ? current.number : number - 1;
  const [versionRes, baseRes, people, ...known] = await Promise.all([
    getAgentVersion(agent.id, number),
    base > 0 && base !== number ? getAgentVersion(agent.id, base) : null,
    loadWorkspaceMembers(),
    names(listModelInstances(), "models"),
    names(listConnections(), "connections"),
    names(listAgents(), "agents"),
    names(listClients(), "clients"),
  ]);
  const version = requireApiData(versionRes, "agent version");
  const before = baseRes ? requireApiData(baseRes, "agent version") : null;

  const nameById = new Map(known.flat());
  const label = (item: VersionItem): string => {
    if (item.kind === "behaviour") {
      return t(
        `behaviours.${item.id.replace("type:", "")}` as "behaviours.a2ui"
      );
    }
    if (item.kind === "tool") return item.name ?? getBuiltinToolLabel(item.id);
    return (
      nameById.get(item.id) ||
      item.name ||
      t("unnamed", {
        kind: t(`kinds.${item.kind}`),
        id: item.id.slice(0, 8),
      })
    );
  };
  // The picked version is always the "after": against the current one that
  // reads as what going back to it would do.
  const changes = before ? diffVersions(before, version) : null;
  const creators = Object.fromEntries(
    people.ok
      ? people.members.map((m) => [m.user_id, m.display_name || m.email || ""])
      : []
  );
  const path = `/agents/${agentRef}/versions`;

  return (
    <div className="flex flex-col gap-6 lg:flex-row lg:items-start">
      <VersionList
        versions={versions}
        selected={number}
        path={path}
        creators={creators}
        agents={Object.fromEntries(known[2])}
      />
      <section className="min-w-0 flex-1 space-y-4">
        <header className="flex min-h-8 flex-wrap items-center gap-3">
          <h2 className="text-base font-semibold">{t("title", { number })}</h2>
          {!version.current && (
            <>
              <VersionCompareSwitch
                path={path}
                number={number}
                againstCurrent={againstCurrent}
              />
              {agent.status !== "archived" && (
                <div className="ml-auto">
                  <RestoreVersionButton
                    agentId={agent.id}
                    number={number}
                    path={path}
                    missing={version.missing.map((item) => label(item))}
                  />
                </div>
              )}
            </>
          )}
        </header>
        <VersionChanges
          changes={changes}
          label={label}
          empty={againstCurrent ? t("sameAsCurrent") : t("firstVersion")}
        />
      </section>
    </div>
  );
}

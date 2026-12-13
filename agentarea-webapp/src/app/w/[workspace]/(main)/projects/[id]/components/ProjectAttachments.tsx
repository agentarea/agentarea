"use client";

import { useCallback, useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import type { AgentResponse, ProjectResponse } from "@/api/client";
import { AgentAvatar } from "@/components/AgentAvatar";
import {
  AttachmentCard,
  hydrateAttachments,
} from "@/components/AttachmentSection";
import EntityMark from "@/components/EntityMark";
import FormError from "@/components/FormError";
import SectionLoadError from "@/components/SectionLoadError";
import { Badge } from "@/components/ui/badge";
import { EntityAvatar } from "@/components/ui/entity-avatar";
import { useViewerCapabilities } from "@/components/ViewerCapabilities";
import { useAttachableResources } from "@/hooks/use-attachable-resources";
import { apiErrorMessage } from "@/lib/api-errors";
import { mcpAppEntries } from "@/lib/apps/mcp/tools";
import { deterministicHue } from "@/lib/avatar-hue";
import { ENTITY_ICONS } from "@/lib/entity-icons";
import {
  addAgentToProjectAction,
  addConnectionToProjectAction,
  addSkillToProjectAction,
  getProjectAction,
  listAgentsAction,
  removeAgentFromProjectAction,
  removeConnectionFromProjectAction,
  removeSkillFromProjectAction,
} from "@/lib/server-actions";
import { connectionIdentity } from "../../../connections/connection-item";

const AgentIcon = ENTITY_ICONS.agent;
const McpIcon = ENTITY_ICONS.mcp;
const SkillIcon = ENTITY_ICONS.skill;

/** Row tile size in the section cards — the same as `AgentAvatar` "sm". */
const TILE = 24;

/**
 * Who works in the folder and what they may use: its agents, skills and
 * connections. Picking them needs the workspace's own lists, which a guest
 * of the folder does not reach.
 */
export default function ProjectAttachments({
  project: initial,
}: {
  project: ProjectResponse;
}) {
  const t = useTranslations("ProjectOverviewPage");
  const projectId = initial.id;
  const { access } = useViewerCapabilities();
  const canAttach = access !== "selected";
  const [project, setProject] = useState(initial);
  const [allAgents, setAllAgents] = useState<AgentResponse[]>([]);
  const [agentsError, setAgentsError] = useState<string | null>(null);
  const {
    skills: allSkills,
    mcpInstances: allMcpInstances,
    mcpServers,
    connections: allConnections,
    loading: resourcesLoading,
    failed,
    refresh: refreshResources,
  } = useAttachableResources({ enabled: canAttach, withConnections: true });
  // A failed list is said as such, never shown as "no connections yet".
  const connectionsFailed = failed.includes("connections");
  const appIds = new Set(
    mcpAppEntries(allMcpInstances)
      .filter((app) => app.standalone)
      .map((app) => app.instanceId)
  );
  // A folder links connections of both kinds (ADR-0071). Its refs carry the
  // kind, so one the caller cannot list still gets its own mark.
  const linked = project.connections ?? [];
  const appAccess = new Map(
    linked.map((ref) => [ref.id, ref.access ?? "none"])
  );
  const listed = new Map(allConnections.map((item) => [item.id, item]));
  const attachedConnections = linked.map(
    (ref) => listed.get(ref.id) ?? { ...ref, description: null }
  );
  const identityOf = (item: (typeof attachedConnections)[number]) =>
    connectionIdentity(item, allMcpInstances, mcpServers);

  useEffect(() => {
    if (!canAttach) return;
    listAgentsAction().then((result) => {
      if (result.error || !result.data) {
        setAgentsError(apiErrorMessage(result, t("agentsLoadFailed")));
      } else {
        setAllAgents(result.data);
      }
    });
  }, [t, canAttach]);

  // Refetch after an attachment change: a failure throws so the card shows it.
  const onChanged = useCallback(async () => {
    const result = await getProjectAction(projectId);
    if (result.error || !result.data) {
      throw new Error(apiErrorMessage(result, t("loadFailed")));
    }
    setProject(result.data);
  }, [projectId, t]);

  if (!canAttach) return null;

  return (
    <div className="flex flex-col gap-4">
      {agentsError && <FormError>{agentsError}</FormError>}
      {connectionsFailed && (
        <SectionLoadError
          className="mb-0"
          message={t("connectionsLoadFailed")}
          onRetry={refreshResources}
        />
      )}
      <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-3">
        <AttachmentCard
          id="project-agents"
          title={t("agents")}
          icon={AgentIcon}
          addLabel={t("add")}
          sheetTitle={t("agents")}
          sheetDescription={t("agentsSheetDescription")}
          availableTitle={t("availableAgents")}
          attached={hydrateAttachments(project.agents, allAgents)}
          available={allAgents}
          emptyLabel={t("noAgents")}
          emptyAvailable={<p>{t("noAvailableAgents")}</p>}
          onAdd={(item) => addAgentToProjectAction(projectId, item.id)}
          onRemove={(item) => removeAgentFromProjectAction(projectId, item.id)}
          onChanged={onChanged}
          renderTile={(agent) => (
            <AgentAvatar agent={{ id: agent.id, name: agent.name }} size="sm" />
          )}
          itemHref={(agent) => `/agents/${agent.id}`}
        />
        <AttachmentCard
          id="project-skills"
          title={t("skills")}
          icon={SkillIcon}
          addLabel={t("add")}
          sheetTitle={t("skills")}
          sheetDescription={t("skillsSheetDescription")}
          availableTitle={t("availableSkills")}
          attached={hydrateAttachments(project.skills, allSkills)}
          available={allSkills}
          loading={resourcesLoading}
          emptyLabel={t("noSkills")}
          emptyAvailable={<p>{t("noAvailableSkills")}</p>}
          onAdd={(item) => addSkillToProjectAction(projectId, item.id)}
          onRemove={(item) => removeSkillFromProjectAction(projectId, item.id)}
          onChanged={onChanged}
          renderTile={(skill) => (
            <EntityAvatar
              size={TILE}
              rounded={7}
              hue={deterministicHue(skill.id)}
              icon={<SkillIcon strokeWidth={1.85} />}
              aria-hidden
            />
          )}
          itemHref={(skill) => `/skills/${skill.id}`}
        />

        <AttachmentCard
          id="project-mcp"
          title={t("connections")}
          icon={McpIcon}
          addLabel={t("add")}
          sheetTitle={t("connections")}
          sheetDescription={t("connectionsSheetDescription")}
          availableTitle={t("availableConnections")}
          attached={attachedConnections}
          available={allConnections}
          loading={resourcesLoading}
          emptyLabel={t("noConnections")}
          emptyAvailable={
            <p>
              {connectionsFailed
                ? t("connectionsLoadFailed")
                : t("noAvailableConnections")}
            </p>
          }
          onAdd={(item) => addConnectionToProjectAction(projectId, item.id)}
          onRemove={(item) =>
            removeConnectionFromProjectAction(projectId, item.id)
          }
          onChanged={onChanged}
          renderMark={(item) => (
            <EntityMark
              identity={identityOf(item)}
              className="h-4 w-4 rounded-sm"
            />
          )}
          renderTile={(item) => (
            <EntityMark
              identity={identityOf(item)}
              className="h-6 w-6 shrink-0 rounded-[7px]"
            />
          )}
          itemHref={(instance) => {
            return appIds.has(instance.id)
              ? `/projects/${projectId}/apps/${instance.id}`
              : `/connections/${instance.id}`;
          }}
          renderSub={(instance) =>
            appAccess.get(instance.id) === "read_only" ? (
              <Badge
                size="sm"
                variant="outline"
                className="h-5 border-transparent bg-secondary/50 px-1.5 font-normal text-muted-foreground"
              >
                {t("readOnly")}
              </Badge>
            ) : (
              instance.description
            )
          }
        />
      </div>
    </div>
  );
}

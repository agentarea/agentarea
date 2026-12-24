"use client";

import { useState, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import { ArrowUpRight } from "lucide-react";
import {
  connectionIdentity,
  readOpenApiConnection,
} from "@/app/w/[workspace]/(main)/connections/connection-item";
import { ConnectionKindBadge } from "@/components/ConnectionKindBadge";
import EntityMark from "@/components/EntityMark";
import ConnectionsScene from "@/components/illustrations/ConnectionsScene";
import SearchInput from "@/components/SearchInput/SearchInput";
import SubheaderToolbar from "@/components/SubheaderToolbar";
import { BlueprintBadge } from "@/components/ui/blueprint-badge";
import { CountSegmentedControl } from "@/components/ui/count-segmented-control";
import { MenuSectionLabel } from "@/components/ui/menu-row";
import {
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import Link from "@/components/WorkspaceLink";
import {
  useAttachableResources,
  type AttachableResources,
} from "@/hooks/use-attachable-resources";
import { useWorkspacePath } from "@/hooks/useWorkspaceNavigation";
import { resolveMcpRef } from "@/lib/mcp/resolveMcpRef";
import { ConnectionToolsPicker } from "./ConnectionToolsPicker";
import { PickerEmptyState, PickerRow, PickerRowsSkeleton } from "./PickerRow";
import { SkillPickerPanel, useSkillSearch } from "./SkillPickerPanel";
import type { TaskResourceRef } from "./TaskResourceAttach";

type Tab = "skills" | "connections";

type Row = {
  id: string;
  kind: "mcp" | "openapi";
  title: string;
  subtitle: string | null;
  mark: ReactNode;
  /** Everything a search may match, beyond what is shown. */
  searchText: string;
  selected: boolean;
  toggle: () => void;
  tools: { name: string; description?: string }[];
  allowed: string[] | null;
  narrow: (allowed: string[] | null) => void;
};

type TaskResourcePanelProps = {
  /** Connections of either kind (ADR-0071), sent as the task's `connections`. */
  connections: TaskResourceRef[];
  skills: TaskResourceRef[];
  onConnectionsChange: (next: TaskResourceRef[]) => void;
  onSkillsChange: (next: TaskResourceRef[]) => void;
};

/**
 * The inside of the "add to this task" sheet. Mounted only while the sheet is
 * open, so the lists are fetched when someone goes to pick from them rather
 * than on every composer render.
 */
export function TaskResourcePanel(props: TaskResourcePanelProps) {
  return (
    <TaskResourcePanelView
      resources={useAttachableResources({ withConnections: true })}
      {...props}
    />
  );
}

/**
 * One searchable list per kind, a checkbox per row, and nothing to confirm —
 * ticking a row attaches it. Takes its lists instead of fetching them.
 */
export function TaskResourcePanelView({
  resources,
  connections,
  skills,
  onConnectionsChange,
  onSkillsChange,
}: TaskResourcePanelProps & { resources: AttachableResources }) {
  const t = useTranslations("Pickers");
  const tCommon = useTranslations("Common");
  const inWorkspace = useWorkspacePath();
  // A new tab, inside this workspace: leaving would drop the task being
  // written.
  const openInNewTab = (path: string) =>
    window.open(inWorkspace(path), "_blank", "noopener,noreferrer");
  const [tab, setTab] = useState<Tab>("skills");
  const skillSearch = useSkillSearch();
  const query = skillSearch.query;

  const connectionRows: Row[] = resources.connections.map((item) => {
    // Same resolvers the connections list uses, so a connection carries the
    // name and logo you know it by.
    const identity = connectionIdentity(
      item,
      resources.mcpInstances,
      resources.mcpServers
    );
    const resolved =
      item.kind === "mcp"
        ? resolveMcpRef(item.id, resources.mcpInstances, resources.mcpServers)
        : null;
    const baseUrl = item.openapi?.base_url;
    const attached = connections.find((ref) => ref.id === item.id);
    const selected = Boolean(attached);
    return {
      id: item.id,
      kind: item.kind,
      title: resolved?.displayName ?? item.name,
      subtitle:
        resolved?.status === "instance"
          ? (resolved.server?.name ?? null)
          : typeof baseUrl === "string"
            ? baseUrl
            : null,
      mark: (
        <EntityMark
          identity={identity}
          className="h-8 w-8 shrink-0 rounded-[9px]"
        />
      ),
      searchText: [item.name, item.description].filter(Boolean).join(" "),
      selected,
      tools:
        resolved?.status === "instance"
          ? resolved.availableTools
          : (readOpenApiConnection(item)?.available_tools ?? []).map(
              ({ name, description }) => ({
                name,
                description: description ?? undefined,
              })
            ),
      allowed: attached?.allowedTools ?? null,
      narrow: (allowedTools) =>
        onConnectionsChange(
          connections.map((ref) =>
            ref.id === item.id ? { ...ref, allowedTools } : ref
          )
        ),
      toggle: () =>
        onConnectionsChange(
          selected
            ? connections.filter((ref) => ref.id !== item.id)
            : [
                ...connections,
                {
                  id: item.id,
                  name: item.name,
                  iconUrl: identity.sources[0] ?? null,
                },
              ]
        ),
    };
  });

  const isSkills = tab === "skills";
  const needle = query.trim().toLowerCase();
  const visible = needle
    ? connectionRows.filter((row) =>
        [row.title, row.subtitle, row.searchText].some((text) =>
          text?.toLowerCase().includes(needle)
        )
      )
    : connectionRows;

  // Only what is picked; a "0" on every untouched tab would be noise.
  const selectedCount = (count: number) => (count > 0 ? count : undefined);

  let body: ReactNode;
  if (isSkills) {
    body = (
      <SkillPickerPanel
        resources={resources}
        search={skillSearch}
        selectedIds={skills.map((item) => item.id)}
        onAdd={(skill) =>
          onSkillsChange(
            skills.some((item) => item.id === skill.id)
              ? skills
              : [...skills, { id: skill.id, name: skill.name }]
          )
        }
        onRemove={(skillId) =>
          onSkillsChange(skills.filter((item) => item.id !== skillId))
        }
      />
    );
  } else if (resources.loading) {
    body = <PickerRowsSkeleton />;
  } else if (resources.failed.includes("connections")) {
    body = (
      <PickerEmptyState
        variant="error"
        title={t("loadFailed")}
        action={{ label: t("refresh"), onClick: resources.refresh }}
      />
    );
  } else if (!connectionRows.length) {
    body = (
      <PickerEmptyState
        visual={<ConnectionsScene />}
        title={t("emptyConnectionsTitle")}
        description={t("emptyConnectionsHint")}
        action={{
          label: t("manageConnections"),
          onClick: () => openInNewTab("/connections"),
        }}
      />
    );
  } else if (!visible.length) {
    body = (
      <PickerEmptyState
        variant="noMatches"
        title={t("nothingFoundTitle")}
        description={t("nothingFound", { query })}
      />
    );
  } else {
    body = (
      <>
        <div className="px-3">
          <MenuSectionLabel>
            {t("connectionsHeading")} ({visible.length})
          </MenuSectionLabel>
        </div>
        {visible.map((row) => (
          <div key={row.id}>
            <PickerRow
              selected={row.selected}
              onToggle={row.toggle}
              avatar={row.mark}
              title={row.title}
              badge={<ConnectionKindBadge kind={row.kind} />}
              subtitle={row.subtitle}
            />
            {row.selected && row.tools.length > 0 && (
              // Under the title, past the tile (20px pad + 32px + 12px gap).
              <div className="pb-3 pl-16 pr-5">
                <ConnectionToolsPicker
                  id={`task-connection-${row.id}`}
                  tools={row.tools}
                  allowed={row.allowed}
                  onChange={row.narrow}
                  onDetach={row.toggle}
                />
              </div>
            )}
          </div>
        ))}
      </>
    );
  }

  return (
    <>
      <SheetHeader className="space-y-1 border-b px-5 pb-4 pr-12 pt-5 text-left">
        <SheetTitle className="flex items-center gap-2 text-body">
          {t("attachTitle")}
          <BlueprintBadge>{t("thisRun")}</BlueprintBadge>
        </SheetTitle>
        <SheetDescription className="text-caption">
          {t("attachDescription")}
        </SheetDescription>
      </SheetHeader>

      {/* The subheader's 42px band, laid out as on a list page. */}
      <div className="flex h-[42px] shrink-0 items-center border-b px-5">
        <SubheaderToolbar
          search={
            <SearchInput
              delay={150}
              onDebouncedChange={skillSearch.setQuery}
              placeholder={tCommon("search")}
            />
          }
          categories={
            <CountSegmentedControl
              layoutId="task-attach-tabs"
              value={tab}
              onChange={setTab}
              items={[
                {
                  value: "skills",
                  label: t("skillsHeading"),
                  count: selectedCount(skills.length),
                },
                {
                  value: "connections",
                  label: t("connectionsHeading"),
                  count: selectedCount(connections.length),
                },
              ]}
            />
          }
        />
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto py-2">{body}</div>

      <div className="flex items-center justify-between gap-3 border-t px-5 py-3">
        <Link
          href={isSkills ? "/skills" : "/connections"}
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex items-center gap-1 text-caption text-link hover:underline"
        >
          {isSkills ? t("manageSkillsLink") : t("manageMcpsLink")}
          <ArrowUpRight className="h-3 w-3" />
        </Link>
        <span className="note">{t("appliesInstantly")}</span>
      </div>
    </>
  );
}

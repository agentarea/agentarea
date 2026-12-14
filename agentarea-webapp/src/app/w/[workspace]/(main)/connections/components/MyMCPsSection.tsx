"use client";

import { useMemo, type ReactNode } from "react";
import { useFormatter, useNow, useTranslations } from "next-intl";
import Image from "next/image";
import { useSearchParams } from "next/navigation";
import { Activity, CircleAlert, CircleDashed, Server } from "lucide-react";
import CatalogSuggestions from "@/components/CatalogSuggestions";
import EmptyState from "@/components/EmptyState";
import ConnectionsScene from "@/components/illustrations/ConnectionsScene";
import Table from "@/components/Table/Table";
import { EntityAvatar } from "@/components/ui/entity-avatar";
import { CollapsibleGroup } from "@/components/ui/group-header";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { deterministicHue } from "@/lib/avatar-hue";
import { CARD_GRID_DENSE } from "@/lib/collectionGrids";
import { getMCPConnectionIconSrc } from "@/lib/entity-identity";
import { getOpenApiConnectionDisplayStatus } from "@/lib/status";
import type { ConnectionRights } from "../connection-item";
import {
  buildConnectionList,
  mcpConnectionListRow,
  openApiConnectionListRow,
  type ConnectionGroupBy,
  type ConnectionGroupKey,
  type ListFilter,
} from "../list-sections";
import {
  getMcpConnectionState,
  getOpenApiConnectionState,
  type ConnectionState,
} from "../state";
import { MCPInstance, MCPServer, OpenAPIConnection } from "../types";
import type { ConnectionUsage } from "../usage";
import { getMCPInstanceToolCount } from "../utils";
import {
  connectionBadges,
  MCPInstanceCard,
  OpenAPIConnectionCard,
  OpenAPIConnectionMark,
} from "./MCPCard";

// Strip noisy provenance tails (e.g. "… OAuth status: needs_verification.")
// from registry-sourced descriptions so the cell reads cleanly.
function cleanDescription(value?: string | null): string {
  if (!value) return "";
  return value
    .split(/\.?\s*OAuth status:/i)[0]
    .replace(/\s+/g, " ")
    .trim();
}

function hostOf(url?: string | null): string {
  if (!url) return "";
  try {
    return new URL(url).host;
  } catch {
    return url.replace(/^https?:\/\//, "").split("/")[0];
  }
}

const MCP_MARK = (
  <Image src="/mcp.svg" alt="" width={14} height={14} className="h-3.5 w-3.5" />
);

const GROUP_ICON: Record<ConnectionGroupKey, ReactNode> = {
  attention: <CircleAlert />,
  active: <Activity />,
  idle: <CircleDashed />,
  mcp: MCP_MARK,
  openapi: (
    <OpenAPIConnectionMark className="h-3.5 w-3.5 rounded-sm text-[6px]" />
  ),
  all: null,
};

interface MyMCPsSectionProps {
  mcpInstances: MCPInstance[];
  mcpServers: MCPServer[];
  openApiConnections?: OpenAPIConnection[];
  /** What the caller may do with each connection, keyed by its id. */
  rights: Record<string, ConnectionRights>;
  /** Per-connection usage, keyed by connection id, of either kind. */
  usage?: Record<string, ConnectionUsage>;
  viewMode?: string;
  /** Narrows the list; the tabs that set it live in the page subheader. */
  filter?: ListFilter;
  /** How the rows are split; the Display menu in the subheader sets it. */
  groupBy?: ConnectionGroupBy;
  searchQuery?: string;
  hasNoData?: boolean;
}

export function MyMCPsSection({
  mcpInstances,
  mcpServers,
  openApiConnections = [],
  rights,
  usage = {},
  viewMode = "grid",
  filter = "all",
  groupBy = "state",
  searchQuery = "",
  hasNoData = false,
}: MyMCPsSectionProps) {
  const t = useTranslations("MCPServersPage");
  const tCommon = useTranslations("Common");
  const format = useFormatter();
  const now = useNow({ updateInterval: 60_000 });
  const router = useWorkspaceRouter();
  const searchParams = useSearchParams();

  type TableRow = {
    id: string;
    name: string;
    description: string | null | undefined;
    endpoint_url: string | null | undefined;
    type: "MCP" | "OpenAPI";
    _type: "mcp" | "openapi";
    _instance: MCPInstance | null;
    _serverSpec: MCPServer | undefined;
    _connection: OpenAPIConnection | null;
    _state: ConnectionState;
    _usage: ConnectionUsage | undefined;
  };

  // One row per connection, shared by both views: the verdict and usage decide
  // filtering and grouping, so they are computed once rather than per cell.
  const rows = useMemo<TableRow[]>(
    () => [
      ...mcpInstances.map((inst) => ({
        ...mcpConnectionListRow(inst, usage[inst.id]),
        id: inst.id,
        description: inst.description,
        endpoint_url: inst.endpoint_url,
        type: "MCP" as const,
        _type: "mcp" as const,
        _instance: inst,
        _serverSpec: mcpServers.find(
          (server) => server.id === inst.server_spec_id
        ),
        _connection: null,
      })),
      ...openApiConnections.map((conn) => ({
        ...openApiConnectionListRow(conn, usage[conn.id]),
        id: conn.id,
        description: conn.description,
        endpoint_url: conn.base_url,
        type: "OpenAPI" as const,
        _type: "openapi" as const,
        _instance: null,
        _serverSpec: undefined,
        _connection: conn,
      })),
    ],
    [mcpInstances, mcpServers, openApiConnections, usage]
  );

  const { visibleRows, sections, showSectionHeadings } = useMemo(
    () => buildConnectionList(rows, filter, groupBy),
    [rows, filter, groupBy]
  );

  // Under the name, the account it is signed in as, else where a remote
  // connection points; a server the platform runs itself has nothing worth a line.
  const rowSubtitle = (item: TableRow): string => {
    const account = (item._instance ?? item._connection)?.account;
    if (account) {
      return t("instanceDetail.authorization.signedInAs", { account });
    }
    if (item._type === "openapi" && item._connection) {
      return hostOf(item._connection.base_url);
    }
    return item._instance?.transport === "url"
      ? hostOf(item._serverSpec?.remote_url ?? "")
      : "";
  };

  // Define table columns for instances
  const instanceColumns = [
    {
      accessor: "name",
      header: t("table.name"),
      headerClassName: "w-[260px]",
      render: (value: string, item: TableRow) => {
        const providerIcon =
          item._type === "mcp" && item._instance
            ? getMCPConnectionIconSrc(item._instance, item._serverSpec)
            : undefined;
        return (
          <div className="flex min-w-0 items-center gap-3">
            {item._type === "openapi" && item._connection ? (
              <OpenAPIConnectionMark
                connection={item._connection}
                className="h-7 w-7 shrink-0 rounded-lg text-[9px]"
              />
            ) : (
              <EntityAvatar
                size={28}
                rounded={8}
                hue={deterministicHue(item.id || value || "mcp")}
                iconScale={providerIcon ? 0.68 : 0.5}
                icon={
                  providerIcon ? (
                    <Image
                      src={providerIcon}
                      alt=""
                      aria-hidden="true"
                      width={18}
                      height={18}
                      className="h-full w-full object-contain"
                    />
                  ) : (
                    <Server strokeWidth={1.85} />
                  )
                }
                aria-hidden
              />
            )}
            <div className="min-w-0">
              <div className="flex min-w-0 items-center gap-1.5">
                <div
                  className="truncate text-[13px] font-medium text-foreground"
                  title={cleanDescription(item.description) || undefined}
                >
                  {value}
                </div>
                {connectionBadges(
                  (item._instance ?? item._connection)?.personal ?? false,
                  (item._instance ?? item._connection)?.managed_by,
                  rights[item.id]
                )}
              </div>
              {rowSubtitle(item) && (
                <div className="truncate text-[11px] text-muted-foreground">
                  {rowSubtitle(item)}
                </div>
              )}
            </div>
          </div>
        );
      },
    },
    {
      accessor: "usedBy",
      header: t("table.usedBy"),
      render: (_: unknown, item: TableRow) => {
        const connectionUsage = item._usage;
        if (!connectionUsage) {
          return <span className="text-[12px] text-muted-foreground">—</span>;
        }
        const { agents, folders } = connectionUsage;
        const parts = [
          agents > 0 ? t("table.agentCount", { count: agents }) : null,
          folders.length === 1
            ? t("table.inFolder", { name: folders[0] })
            : folders.length > 1
              ? t("table.folderCount", { count: folders.length })
              : null,
        ].filter(Boolean);
        return (
          <span
            className={
              parts.length
                ? "line-clamp-1 text-[12.5px] text-foreground/80"
                : "text-[12.5px] text-muted-foreground"
            }
            title={folders.length > 1 ? folders.join(", ") : undefined}
          >
            {parts.length ? parts.join(" · ") : t("table.unused")}
          </span>
        );
      },
    },
    {
      accessor: "state",
      header: t("table.state"),
      headerClassName: "w-[240px]",
      // One verdict from the two facts we record: the setup-time verification
      // probe and the outcome of the last real tool call. Never liveness —
      // workloads start on demand and are reaped when idle, so "connected" is
      // not a state this product has.
      render: (_: unknown, item: TableRow) => {
        const connectionState =
          item._type === "openapi" && item._connection
            ? getOpenApiConnectionState(
                getOpenApiConnectionDisplayStatus(
                  item._connection.status,
                  item._connection.available_tools.length
                ),
                item._connection.available_tools.length,
                item._connection.last_dispatch
              )
            : item._instance
              ? getMcpConnectionState({
                  verification: item._instance.verification,
                  last_dispatch: item._instance.last_dispatch,
                  toolCount: getMCPInstanceToolCount(item._instance),
                })
              : null;
        if (!connectionState) return null;

        const when = connectionState.at
          ? format.relativeTime(new Date(connectionState.at), now)
          : null;
        const secondary =
          connectionState.key === "ready"
            ? null
            : [connectionState.error, when].filter(Boolean).join(" · ");

        return (
          <div className="flex flex-col gap-0.5">
            <StatusIndicator kind={connectionState.kind}>
              {t(`state.${connectionState.key}`)}
            </StatusIndicator>
            {secondary && (
              <span
                className="line-clamp-1 pl-3.5 text-[11px] text-muted-foreground"
                title={connectionState.error ?? undefined}
              >
                {secondary}
              </span>
            )}
          </div>
        );
      },
    },
  ];

  const totalItems = mcpInstances.length + openApiConnections.length;

  // Empty state handling
  if (totalItems === 0) {
    return (
      <div className="py-1">
        <EmptyState
          title={hasNoData ? t("noServers") : t("noMatches")}
          visual={<ConnectionsScene />}
          variant={hasNoData ? undefined : "noMatches"}
          description={
            hasNoData
              ? t("emptyDescription")
              : t("noMatchesDescription", { query: searchQuery })
          }
          hints={
            hasNoData
              ? [
                  { text: t("emptyHints.mcp"), href: "/connections/add" },
                  {
                    text: t("emptyHints.openapi"),
                    href: "/connections/add-openapi",
                  },
                  {
                    text: t("emptyHints.catalog"),
                    href: "/explore?type=connections",
                  },
                ]
              : undefined
          }
          action={
            hasNoData
              ? { label: t("addServer"), href: "/connections/add" }
              : { label: tCommon("clearSearch"), href: "/connections" }
          }
        />
        {hasNoData && <CatalogSuggestions type="connections" />}
      </div>
    );
  }

  const columns = instanceColumns;

  const openRow = (row: TableRow) => {
    router.push(`/connections/${row.id}`);
  };

  if (visibleRows.length === 0) {
    const params = new URLSearchParams(searchParams.toString());
    params.delete("filter");
    const query = params.toString();
    return (
      <EmptyState
        title={t(`listFilters.empty.${filter}`)}
        description={t("listFilters.emptyDescription")}
        variant="noMatches"
        action={{
          label: t("listFilters.all"),
          href: query ? `/connections?${query}` : "/connections",
        }}
      />
    );
  }

  const renderRows = (sectionRows: TableRow[]) =>
    viewMode === "table" ? (
      // Fixed widths: each group is its own table, and content-derived widths
      // would make the columns jump from one group to the next.
      <Table
        data={sectionRows}
        columns={columns}
        onRowClick={openRow}
        className="table-fixed"
      />
    ) : (
      <div className={CARD_GRID_DENSE}>
        {sectionRows.map((row) =>
          row._type === "mcp" && row._instance ? (
            <MCPInstanceCard
              key={row.id}
              instance={row._instance}
              serverSpec={row._serverSpec}
              usage={row._usage}
              rights={rights[row.id]}
            />
          ) : row._connection ? (
            <OpenAPIConnectionCard
              key={`openapi-${row.id}`}
              connection={row._connection}
              usage={row._usage}
              rights={rights[row.id]}
            />
          ) : null
        )}
      </div>
    );

  if (!showSectionHeadings) {
    return renderRows(sections[0].rows);
  }

  // The 36px group header carries its own air above the label, so the list
  // is pulled up into the content block's top padding.
  return (
    <div className="-mt-2 flex flex-col gap-1">
      {sections.map((section) => (
        <CollapsibleGroup
          key={section.key}
          variant="plain"
          label={t(`sections.${section.key}`)}
          count={section.rows.length}
          icon={GROUP_ICON[section.key]}
        >
          {renderRows(section.rows)}
        </CollapsibleGroup>
      ))}
    </div>
  );
}

import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import ContentBlock from "@/components/ContentBlock";
import { mcpEventsServers } from "../../events/[streamId]/mcpEventsSource";
import ConnectionDetailTabs from "../components/ConnectionDetailTabs";
import { mcpInstanceOf, openApiConnectionOf } from "../connection-item";
import { getMCPInstanceToolCount } from "../utils";
import { getConnectionCached } from "./connectionData";
import ConnectionHeaderControls from "./ConnectionHeaderControls";

interface Props {
  params: Promise<{ id: string }>;
  children: React.ReactNode;
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { id } = await params;
  const connection = await getConnectionCached(id);
  return { title: connection.name };
}

/** One page per connection, whatever its kind (ADR-0071). */
export default async function ConnectionLayout({ params, children }: Props) {
  const { id } = await params;
  const t = await getTranslations("MCPServersPage");
  const connection = await getConnectionCached(id);

  // A managed connection's access is its manager's: no Access tab. An API
  // connection's changes are not audited: no Activity tab. Only a server that
  // offers events has them.
  const instance = connection.kind === "mcp" ? mcpInstanceOf(connection) : null;
  const [offered] = instance ? mcpEventsServers([instance]) : [];
  const without: ("activity" | "access" | "events")[] = [
    ...(offered ? [] : (["events"] as const)),
    ...(connection.kind === "openapi" ? (["activity"] as const) : []),
    ...(connection.managed_by ? (["access"] as const) : []),
  ];
  const toolCount = instance
    ? getMCPInstanceToolCount(instance)
    : openApiConnectionOf(connection).available_tools.length;

  return (
    <ContentBlock
      header={{
        breadcrumb: [
          { label: t("title"), href: "/connections" },
          { label: connection.name, href: `/connections/${id}` },
        ],
        // Deleting needs manage on the connection; trying it in a chat does not.
        controls: (
          <ConnectionHeaderControls
            connectionId={connection.id}
            connectionName={connection.name}
            canManage={Boolean(connection.can_manage)}
          />
        ),
      }}
      className="p-0"
      subheader={
        <ConnectionDetailTabs
          basePath={`/connections/${id}`}
          counts={{ tools: toolCount, events: offered?.events.length }}
          without={without}
        />
      }
    >
      {children}
    </ContentBlock>
  );
}

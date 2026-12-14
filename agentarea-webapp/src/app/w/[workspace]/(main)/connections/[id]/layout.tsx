import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import ContentBlock from "@/components/ContentBlock";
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
  // connection's changes are not audited: no Activity tab.
  const without: ("activity" | "access")[] = [
    ...(connection.kind === "openapi" ? (["activity"] as const) : []),
    ...(connection.managed_by ? (["access"] as const) : []),
  ];
  const toolCount =
    connection.kind === "mcp"
      ? getMCPInstanceToolCount(mcpInstanceOf(connection))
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
          toolCount={toolCount}
          without={without}
        />
      }
    >
      {children}
    </ContentBlock>
  );
}

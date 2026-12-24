import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import ContentBlock from "@/components/ContentBlock/ContentBlock";
import { getCatalogItem, getMCPServer } from "@/lib/api";
import { apiErrorDetail } from "@/lib/api-errors";
import CreateMCPInstanceClient from "./CreateMCPInstanceClient";
import { loadEgressExitChoices } from "../../egressExitsData";
import type { MCPServer } from "../../types";
import { getConnectionType } from "../../utils";
import MCPCreateHeaderControls from "./HeaderControls";

export const metadata: Metadata = {
  title: "Create MCP Instance",
};

/** The vendor's name for the server, not its registry id. */
function serverTitle(server: MCPServer): string {
  const title = server.json_spec?.title;
  return typeof title === "string" && title ? title : server.name;
}

export default async function CreateMCPInstancePage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  const t = await getTranslations("MCPServersPage");

  const { data: mcpServerData, error: serverError } = await getMCPServer(id);
  const mcpServer = mcpServerData as MCPServer | null;
  const [egressExits, catalogItem] = await Promise.all([
    mcpServer && getConnectionType(mcpServer) !== "url"
      ? loadEgressExitChoices()
      : null,
    // A spec made from a catalog item: what the workspace already made from it.
    mcpServer?.registry_item_id
      ? getCatalogItem(mcpServer.registry_item_id)
      : null,
  ]);
  const existingNames = (catalogItem?.data?.workspace_connections ?? []).map(
    (connection) => connection.name
  );

  const serverErrorText = serverError
    ? apiErrorDetail(
        { error: serverError },
        t("createInstance.errors.loadServersFailed")
      )
    : t("createInstance.errors.specNotFound");

  return (
    <ContentBlock
      header={{
        breadcrumb: [
          { label: t("title"), href: "/connections" },
          {
            label: mcpServer
              ? t("createInstance.breadcrumbWithName", { serverName: serverTitle(mcpServer) })
              : t("createInstance.breadcrumb"),
          },
        ],
        description: mcpServer?.description,
        backLink: {
          label: t("createInstance.back"),
          href: "/connections",
        },
        controls: <MCPCreateHeaderControls />,
      }}
    >
      {!mcpServer ? (
        <div className="py-6">
          <div className="rounded-lg border border-destructive/20 bg-destructive/5 p-4 text-body text-status-danger">
            {serverErrorText}{" "}
            (id: {id})
          </div>
        </div>
      ) : (
        <CreateMCPInstanceClient
          server={mcpServer}
          egressExits={egressExits}
          existingNames={existingNames}
        />
      )}
    </ContentBlock>
  );
}

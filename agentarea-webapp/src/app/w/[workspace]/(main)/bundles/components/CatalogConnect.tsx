"use client";

import { useEffect, useRef, useState, useTransition } from "react";
import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import { MessageSquare } from "lucide-react";
import { parseAsString, useQueryState } from "nuqs";
import type { CatalogConnection } from "@/api/client/types.gen";
import FormError from "@/components/FormError";
import NoticeBanner from "@/components/NoticeBanner";
import { Button } from "@/components/ui/button";
import Link from "@/components/WorkspaceLink";
import { useWorkspacePath } from "@/hooks/useWorkspaceNavigation";
import { apiErrorMessage, formatApiError } from "@/lib/api-errors";
import { nextConnectionName } from "@/lib/catalog-connections";
import { validateConnectionAction } from "@/lib/server-actions";
import { createConnectionAction } from "../../connections/actions";
import { CatalogKeyConnect } from "../../connections/components/CatalogKeyConnect";
import { ConnectKeyForm } from "../../connections/components/ConnectKeyForm";
import type { ValidationOutcome } from "../../connections/create/[id]/auth-mode";
import { OAuthConnectPanel } from "../../connections/OAuthConnectPanel";
import {
  fetchCatalogApiSetupAction,
  fetchCatalogMcpSetupAction,
  type CatalogSetup,
} from "./actions";
import type { CatalogEntry } from "./catalog-data";

type McpSetup = Extract<CatalogSetup, { kind: "mcp" }>;

/** Creates the connection of a vendor-hosted MCP server; throws with what the API said. */
async function createMcpConnection(
  setup: McpSetup,
  name: string,
  description: string,
  headers: Record<string, string>,
  failed: string
): Promise<CatalogConnection> {
  const result = await createConnectionAction({
    kind: "mcp",
    name,
    description,
    mcp: {
      server_spec_id: setup.serverId,
      json_spec: {
        type: "url",
        endpoint_url: setup.endpointUrl,
        ...(Object.keys(headers).length > 0 ? { headers } : {}),
      },
    },
  });
  if (result.error || !result.data) {
    throw new Error(apiErrorMessage(result, failed));
  }
  return { id: result.data.id, kind: "mcp", name: result.data.name };
}

/**
 * Connecting a catalog item on its own card, from start to finish: `start`
 * asks the vendor what it needs, `panel` is then the key form or the sign-in,
 * and once connected it says so and offers to try it. A sign-in comes back to
 * this card with the new connection in `?connected=`.
 */
export function useCatalogConnect(entry: CatalogEntry): {
  start: () => void;
  pending: boolean;
  /** The form is on screen, so the card needs no Connect button. */
  connecting: boolean;
  error: string | null;
  panel: ReactNode;
  /** The item's connections, the ones just made included. */
  connections: CatalogConnection[];
} {
  const t = useTranslations("MCPServersPage");
  const tConnected = useTranslations("CatalogPage.connected");
  const tCommon = useTranslations("Common");
  const inWorkspace = useWorkspacePath();
  const [pending, startTransition] = useTransition();
  const [setup, setSetup] = useState<CatalogSetup | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [returned, setReturned] = useQueryState("connected", parseAsString);
  const [connectedId, setConnectedId] = useState(returned);
  // Made on this card since it was loaded, so not among the entry's own yet.
  const [added, setAdded] = useState<CatalogConnection[]>([]);

  // Read once, then off the URL: it is about this card, not the next one.
  useEffect(() => {
    if (returned) void setReturned(null);
  }, [returned, setReturned]);

  const connections = [...entry.connections, ...added];
  // An id off the URL counts only when it is one of the item's connections.
  const made = connections.find((c) => c.id === connectedId);
  const newName = nextConnectionName(
    entry.title,
    connections.map((c) => c.name)
  );

  function finish({ id, kind, name }: CatalogConnection) {
    setAdded((all) => [...all, { id, kind, name }]);
    setConnectedId(id);
    setSetup(null);
  }

  function start() {
    setError(null);
    startTransition(async () => {
      const failed = t("catalogConnect.loadFailed");
      try {
        const result =
          entry.protocol === "api"
            ? await fetchCatalogApiSetupAction(entry.id)
            : await fetchCatalogMcpSetupAction(entry.id);
        if (!result.data) {
          setError(apiErrorMessage(result, failed));
          return;
        }
        setConnectedId(null);
        const next = result.data;
        // Open to anyone: there is nothing to ask, Connect connects.
        if (
          next.kind === "mcp" &&
          !next.preflight &&
          next.fields.length === 0
        ) {
          finish(
            await createMcpConnection(
              next,
              newName,
              entry.description,
              {},
              t("createInstance.connect.createFailed")
            )
          );
          return;
        }
        setSetup(next);
      } catch (err) {
        console.error("Failed to set up a catalog connection", err);
        setError(formatApiError(err));
      }
    });
  }

  let panel: ReactNode = null;
  if (setup) {
    const returnPath = `${inWorkspace("/explore")}?item=${encodeURIComponent(entry.id)}`;
    panel = (
      <div className="space-y-2 rounded-lg border border-border/60 p-4">
        {setup.kind === "api_key" ? (
          <CatalogKeyConnect
            itemId={entry.id}
            provider={entry.title}
            fields={setup.fields}
            next={finish}
          />
        ) : setup.kind === "api_oauth" ? (
          <OAuthConnectPanel
            target={{ kind: "catalog", itemId: entry.id }}
            isUrlType
            bare
            preflight={setup.preflight}
            returnPath={returnPath}
            title={t("connectLink.signInTitle", { provider: entry.title })}
            actionLabel={t("connectLink.signInButton", {
              provider: entry.title,
            })}
          />
        ) : (
          <McpConnect
            setup={setup}
            provider={entry.title}
            name={newName}
            description={entry.description}
            returnPath={returnPath}
            onConnected={finish}
          />
        )}
        <Button
          variant="ghost"
          size="xs"
          className="text-muted-foreground"
          onClick={() => setSetup(null)}
        >
          {tCommon("cancel")}
        </Button>
      </div>
    );
  } else if (made) {
    panel = (
      <NoticeBanner
        title={tConnected("title", { name: made.name })}
        action={
          <Button asChild size="xs">
            <Link href={`/workplace?connection=${encodeURIComponent(made.id)}`}>
              <MessageSquare />
              {t("tryInChat")}
            </Link>
          </Button>
        }
      >
        {tConnected("detail")}
      </NoticeBanner>
    );
  }

  return {
    start,
    pending,
    connecting: setup !== null,
    error,
    panel,
    connections,
  };
}

/**
 * A vendor-hosted MCP server: signing in where it offers that, else its key.
 * A key is checked against the server before the connection is made.
 */
function McpConnect({
  setup,
  provider,
  name,
  description,
  returnPath,
  onConnected,
}: {
  setup: McpSetup;
  provider: string;
  name: string;
  description: string;
  returnPath: string;
  onConnected: (connection: CatalogConnection) => void;
}) {
  const t = useTranslations("MCPServersPage");
  const [byKey, setByKey] = useState(setup.preflight === null);
  const [pending, startTransition] = useTransition();
  const [error, setError] = useState<string | null>(null);
  // The sign-in needs a connection to belong to; a retry reuses it.
  const signInConnection = useRef<string | null>(null);
  const createFailed = t("createInstance.connect.createFailed");

  if (!byKey && setup.preflight) {
    return (
      <div className="space-y-3">
        <OAuthConnectPanel
          target={{
            kind: "spec",
            serverId: setup.serverId,
            ensureInstance: async () => {
              signInConnection.current ??= (
                await createMcpConnection(
                  setup,
                  name,
                  description,
                  {},
                  createFailed
                )
              ).id;
              return signInConnection.current;
            },
          }}
          isUrlType
          bare
          preflight={setup.preflight}
          returnPath={returnPath}
          title={t("connectLink.signInTitle", { provider })}
          actionLabel={t("connectLink.signInButton", { provider })}
        />
        <Button
          variant="link"
          size="xs"
          className="h-auto px-0 text-muted-foreground"
          onClick={() => setByKey(true)}
        >
          {t("createInstance.connect.haveCredentials")}
        </Button>
      </div>
    );
  }

  function save(values: Record<string, string>) {
    setError(null);
    startTransition(async () => {
      const refused = t("createInstance.connect.connectionFailed");
      const headers = Object.fromEntries(
        Object.entries(values)
          .map(([header, value]) => [header, value.trim()])
          .filter(([, value]) => value)
      ) as Record<string, string>;
      try {
        const check = await validateConnectionAction(
          setup.endpointUrl,
          headers,
          setup.serverId
        );
        const outcome = check.data as ValidationOutcome | null;
        if (!outcome?.valid) {
          setError(outcome?.errors?.[0] ?? refused);
          return;
        }
        onConnected(
          await createMcpConnection(
            setup,
            name,
            description,
            headers,
            createFailed
          )
        );
      } catch (err) {
        console.error("Failed to connect an MCP server", err);
        setError(formatApiError(err));
      }
    });
  }

  return (
    <div className="space-y-4">
      <ConnectKeyForm
        fields={setup.fields}
        title={t("catalogConnect.keysTitle", {
          provider,
          count: setup.fields.length,
        })}
        detail={t("catalogConnect.keysDetail", {
          provider,
          count: setup.fields.length,
        })}
        pending={pending}
        onSave={save}
      />
      {error && <FormError>{error}</FormError>}
      {setup.preflight && (
        <Button
          variant="link"
          size="xs"
          className="h-auto px-0 text-muted-foreground"
          onClick={() => setByKey(false)}
        >
          {t("connectLink.signInButton", { provider })}
        </Button>
      )}
    </div>
  );
}

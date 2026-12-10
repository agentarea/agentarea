import {
  domainInitials,
  faviconSources,
  mcpIdentity,
  sourceTypeIdentity,
  type EntityIdentity,
} from "@/lib/entity-identity";

/** An MCP server a source may read, as the connections list gives it. */
export type SourceServer = {
  id: string;
  name: string;
  json_spec?: Record<string, unknown> | null;
};

type SourceLike = {
  kind: string;
  source_type: string | null;
  config?: Record<string, unknown> | null;
  webhook_url?: string | null;
};

type TypeLike = { name: string; icon_url?: string | null } | null | undefined;

/** How one source is shown: what it watches, not only what kind of thing it is. */
export interface SourceDisplay {
  name: string;
  /** Where it reads from or is posted to: a feed URL, a tool and its arguments, a webhook URL. */
  address: string | null;
  identity: EntityIdentity;
  /** The catalog entry's name, for a caption beside the source's own. */
  typeName: string;
}

/** A source as a feed names it, and the stream it feeds. */
export type FeedSource = SourceDisplay & { streamId: string };

/**
 * `name`, or `name 2`, `name 3`… when a stream already holds it: stream names
 * are one per workspace.
 */
export function freeStreamName(name: string, taken: readonly string[]): string {
  const used = new Set(taken.map((t) => t.toLowerCase()));
  if (!used.has(name.toLowerCase())) return name;
  let n = 2;
  while (used.has(`${name} ${n}`.toLowerCase())) n += 1;
  return `${name} ${n}`;
}

const isWebURL = (v: unknown): v is string =>
  typeof v === "string" && /^https?:\/\//i.test(v);

function argumentsOf(raw: unknown): [string, string][] {
  let value = raw;
  if (typeof raw === "string") {
    try {
      value = JSON.parse(raw);
    } catch {
      return [];
    }
  }
  if (!value || typeof value !== "object" || Array.isArray(value)) return [];
  return Object.entries(value).flatMap(([k, v]) =>
    typeof v === "string" || typeof v === "number" || typeof v === "boolean"
      ? [[k, String(v)] as [string, string]]
      : []
  );
}

function hostOf(url: string): string {
  try {
    return new URL(url).hostname.replace(/^www\./, "");
  } catch {
    return url;
  }
}

/**
 * A source drawn from its own settings: a feed by its site and favicon, a
 * source that reads an MCP server by that server and the arguments it asks
 * with, anything else by its catalog entry. Only the settings' shape is read,
 * a URL or a server id, so no provider is named here.
 */
export function sourceDisplay(
  source: SourceLike,
  type: TypeLike,
  servers: ReadonlyMap<string, SourceServer>
): SourceDisplay {
  const typeName = type?.name ?? source.source_type ?? source.kind;
  const config = source.config ?? {};
  const serverId =
    typeof config.mcp_instance_id === "string" ? config.mcp_instance_id : null;
  const tool = typeof config.tool === "string" ? config.tool : null;
  const args = argumentsOf(config.arguments);
  const url = Object.values(config).find(isWebURL) ?? null;

  if (serverId) {
    const server = servers.get(serverId);
    const asked = args.map(([, v]) => v);
    const what = asked.length ? asked : tool ? [tool] : [];
    const endpoint = server?.json_spec?.endpoint_url;
    return {
      name: [server?.name ?? typeName, ...what].join(" · "),
      address:
        [tool, ...args.map(([k, v]) => `${k}=${v}`)]
          .filter(Boolean)
          .join(" · ") || null,
      identity: server
        ? mcpIdentity(server, null, isWebURL(endpoint) ? endpoint : null)
        : { kind: "mcp", sources: [] },
      typeName,
    };
  }
  if (url) {
    return {
      name: hostOf(url),
      address: source.webhook_url ?? url,
      identity: {
        kind: "stream",
        sources: faviconSources(url),
        initials: domainInitials(url),
      },
      typeName,
    };
  }
  return {
    name: typeName,
    address: source.webhook_url ?? null,
    identity: sourceTypeIdentity(type),
    typeName,
  };
}

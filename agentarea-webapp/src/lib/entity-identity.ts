import type { EntityKind } from "@/lib/entity-icons";

/**
 * How one entity is depicted: its own logo when the registry gives us one, the
 * domain it points at when it does not, and the kind's glyph as the last
 * honest fallback. Pairs with `@/lib/entity-icons`, which answers the coarser
 * question of what an entity *is*.
 *
 * Resolution here is pure and server-safe. `<EntityMark>` walks `sources` at
 * render time and drops to `initials`, then the glyph, as candidates fail.
 */
export interface EntityIdentity {
  kind: EntityKind;
  /** Logo URLs, tried in order — the first that loads wins. */
  sources: string[];
  /** Two-letter domain mark, shown when no logo loads. */
  initials?: string;
  /** The logos are one-colour black artwork, turned light on a dark ground. */
  monochrome?: boolean;
}

/**
 * Last-resort logo for a kind that has a real mark of its own — better than a
 * lucide glyph, which says "some server" rather than "MCP". Appended to every
 * source chain by `<EntityMark>`, so no caller has to remember it.
 */
export const BRAND_MARKS: Partial<Record<EntityKind, string>> = {
  mcp: "/mcp.svg",
};

/**
 * Minimal shape needed to depict an MCP connection: its `json_spec`, and the
 * address a remote server runs at. Both the instance and the server types
 * satisfy it, so callers pass them directly. Kept narrow on purpose so it
 * doesn't drag in `verification`/`tools`.
 */
export type IconSpecSource = {
  json_spec?: Record<string, unknown> | null;
  remote_url?: string | null;
};

type Json = Record<string, unknown>;

function record(value: unknown): Json {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Json)
    : {};
}

/** An image address a page may load, or null for anything else. */
function imageSrc(value: unknown): string | null {
  return typeof value === "string" && /^(https?:\/\/|\/)/i.test(value)
    ? value
    : null;
}

function unique(sources: (string | null | undefined)[]): string[] {
  return [...new Set(sources.filter((src): src is string => Boolean(src)))];
}

/** The logos a raw registry ServerJSON spec declares, best first. */
export function specLogos(spec: Json | null | undefined): string[] {
  const icons = Array.isArray(spec?.icons) ? spec.icons : [];
  return unique([
    ...icons.map((icon) => imageSrc(record(icon).src)),
    imageSrc(record(spec?.metadata)["agentarea:logo_source_url"]),
  ]);
}

/** The first logo a raw registry ServerJSON spec declares. */
export function firstIconSrc(
  spec: Json | null | undefined
): string | undefined {
  return specLogos(spec)[0];
}

/** The avatar of the GitHub owner a server's code is published by. */
export function repositoryAvatar(spec: Json | null | undefined): string | null {
  const url = record(spec?.repository).url;
  const owner =
    typeof url === "string"
      ? url.match(/^(?:git\+)?https?:\/\/(?:www\.)?github\.com\/([\w-]+)/i)?.[1]
      : undefined;
  return owner ? `https://github.com/${owner}.png?size=128` : null;
}

/**
 * The hostname with a leading service label removed, when one is there. These
 * three name an endpoint rather than a brand (`api.stripe.com`,
 * `mcp.notion.com`), and the brand is where the logo lives.
 */
function siteHost(hostname: string): string {
  const stripped = hostname.replace(/^(api|www|mcp)\./, "");
  return stripped.split(".").filter(Boolean).length > 1 ? stripped : hostname;
}

/**
 * Favicon candidates for a service we only know by the URL it is reached at:
 * the host itself first, then the site behind an `api.` subdomain.
 *
 * Requested straight from the host by the browser — deliberately not through a
 * third-party icon service, which would hand every customer's API domain to an
 * outside party, and not through `next/image`, which would make *our* server
 * fetch an arbitrary URL. Always https, since an http icon on an https page is
 * blocked as mixed content anyway.
 */
export function faviconSources(url: string | null | undefined): string[] {
  if (!url) return [];

  let hostname: string;
  try {
    hostname = new URL(url).hostname;
  } catch {
    // Callers pass raw config values; a host on its own is a fair guess.
    hostname = url.trim();
  }
  // An address inside a network is nobody's site, and asking a viewer's browser
  // for it reaches whatever sits there on their side.
  if (
    !hostname.includes(".") ||
    /^[\d.]+$/.test(hostname) ||
    /\.(local|internal)$/i.test(hostname)
  ) {
    return [];
  }

  const site = siteHost(hostname);
  const hosts = site === hostname ? [hostname] : [hostname, site];
  return hosts.map((host) => `https://${host}/favicon.ico`);
}

/**
 * Identity mark for a service reached by URL: two letters from the registrable
 * domain of that URL. Shown when no logo resolves, so there is still something
 * to tell two connections apart by.
 */
export function domainInitials(
  url: string | null | undefined,
  fallback?: string | null
): string {
  const named = (fallback ?? "").slice(0, 2).toUpperCase();
  if (!url) return named || "API";

  try {
    const hostname = new URL(url).hostname
      .replace(/^api\./, "")
      .replace(/^www\./, "");
    const labels = hostname.split(".").filter(Boolean);
    const domain = labels.length > 1 ? labels[labels.length - 2] : labels[0];
    return domain ? domain.slice(0, 2).toUpperCase() : "API";
  } catch {
    return named || "API";
  }
}

/**
 * A mark for something with no logo: the initials of up to two words of its
 * name, skipping short prefixes such as "aa-" that every name in a set shares.
 */
export function nameInitials(name: string): string {
  const words = name.split(/[\s\-_.]+/).filter(Boolean);
  const meaningful = words.filter((word) => word.length > 2);
  return (meaningful.length ? meaningful : words)
    .slice(0, 2)
    .map((word) => word[0].toUpperCase())
    .join("");
}

/**
 * Identity of an MCP connection: the logos it or its spec declares, the favicon
 * of the site a remote server runs on, then whoever publishes its code.
 */
export function mcpIdentity(
  instance: IconSpecSource,
  serverSpec?: IconSpecSource | null,
  endpointUrl?: string | null
): EntityIdentity {
  const own = instance.json_spec?.endpoint_url;
  const endpoint =
    endpointUrl ||
    (typeof own === "string" && own) ||
    serverSpec?.remote_url ||
    instance.remote_url;
  return {
    kind: "mcp",
    sources: unique([
      ...specLogos(instance.json_spec),
      ...specLogos(serverSpec?.json_spec),
      ...faviconSources(endpoint),
      repositoryAvatar(instance.json_spec),
      repositoryAvatar(serverSpec?.json_spec),
    ]),
  };
}

/**
 * Identity of an OpenAPI connection: the logo of the catalog item it was made
 * from, else the favicon of the API it points at.
 */
export function openApiIdentity(connection: {
  icon_url?: string | null;
  base_url?: string | null;
  name?: string | null;
}): EntityIdentity {
  return {
    kind: "client",
    sources: unique([
      imageSrc(connection.icon_url),
      ...faviconSources(connection.base_url),
    ]),
    initials: domainInitials(connection.base_url, connection.name),
  };
}

/**
 * Identity of an event source type: the catalog's artwork, else the stream
 * glyph. The catalog resolves `icon_url`; nothing here knows a provider. Its
 * artwork is drawn in one colour, `currentColor`, which an `<img>` paints black.
 */
export function sourceTypeIdentity(
  type: { icon_url?: string | null } | null | undefined
): EntityIdentity {
  return {
    kind: "stream",
    sources: type?.icon_url ? [type.icon_url] : [],
    monochrome: true,
  };
}

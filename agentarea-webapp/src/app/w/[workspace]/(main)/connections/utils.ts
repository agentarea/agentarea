/**
 * Utility functions for MCP server categorization and styling
 */

import type { McpTransport } from "@/api/client/types.gen";

export type MCPConnectionType = Exclude<McpTransport, "bundle" | "page">;

/** How a connection is reached, as the instance's `transport` records it. */
export const TRANSPORT_LABEL: Record<McpTransport, string> = {
  url: "Remote",
  docker: "Docker",
  command: "Command",
  bundle: "Bundle",
  page: "App",
};
export type MCPVerificationStatus =
  | "succeeded"
  | "in_progress"
  | "failed"
  | "never_attempted"
  | string;

type JsonSpecLike = {
  available_tools?: unknown;
  icons?: unknown;
  title?: unknown;
};

type MCPInstanceLike = {
  name?: string;
  tools?: unknown;
  json_spec?: JsonSpecLike | null;
  verification?: {
    status?: string | null;
  } | null;
};

type MCPServerLike = {
  name?: string;
  json_spec?: JsonSpecLike | null;
};

function arrayLength(value: unknown): number {
  return Array.isArray(value) ? value.length : 0;
}

/**
 * Count discovered tools from either the normalized API field or legacy json_spec.
 */
export function getMCPInstanceToolCount(instance: MCPInstanceLike): number {
  return (
    arrayLength(instance.tools) ||
    arrayLength(instance.json_spec?.available_tools)
  );
}

/**
 * UI status should reflect actual readiness: if discovery already found tools,
 * a stale never_attempted/unknown verification state should not render as Setup.
 */
export function getEffectiveVerificationStatus(
  rawStatus: string | null | undefined,
  toolCount: number
): MCPVerificationStatus {
  const status = rawStatus ?? "never_attempted";

  if (status === "failed" || status === "in_progress") {
    return status;
  }

  if (toolCount > 0) {
    return "succeeded";
  }

  return status;
}

export function getEffectiveMCPVerificationStatus(
  instance: MCPInstanceLike
): MCPVerificationStatus {
  return getEffectiveVerificationStatus(
    instance.verification?.status,
    getMCPInstanceToolCount(instance)
  );
}

export function getMCPConnectionTitle(
  instance: MCPInstanceLike,
  serverSpec?: MCPServerLike | null
): string {
  const title = serverSpec?.json_spec?.title;
  return typeof title === "string" && title.length > 0
    ? title
    : instance.name || "MCP Server";
}

/**
 * Classify an MCP server spec by its connection type based on available fields
 */
export function getConnectionType(server: {
  docker_image_url?: string | null;
  cmd?: string[] | null;
  tags?: string[];
  remote_url?: string | null;
}): MCPConnectionType {
  if (server.remote_url) return "url";
  // Tags from registry sync are the most reliable source
  if (server.tags?.includes("url")) return "url";
  if (server.tags?.includes("docker")) return "docker";
  if (server.tags?.includes("command")) return "command";
  // Fallback to field-based detection
  if (server.docker_image_url) return "docker";
  if (server.cmd && server.cmd.length > 0) return "command";
  return "url";
}

/**
 * Get all connection types for a server (some may support multiple)
 */
export function getConnectionTypes(server: {
  docker_image_url?: string | null;
  cmd?: string[] | null;
  tags?: string[];
}): MCPConnectionType[] {
  const types: MCPConnectionType[] = [];
  if (server.tags?.includes("docker") || server.docker_image_url)
    types.push("docker");
  if (server.tags?.includes("command") || (server.cmd && server.cmd.length > 0))
    types.push("command");
  if (server.tags?.includes("url") || types.length === 0) types.push("url");
  return types;
}

/**
 * Labels and colors for connection types
 */
export const CONNECTION_TYPE_CONFIG: Record<
  MCPConnectionType,
  { label: string; color: string }
> = {
  docker: {
    label: TRANSPORT_LABEL.docker,
    color:
      "bg-accent-subtle text-accent-subtle-foreground border-link",
  },
  command: {
    label: TRANSPORT_LABEL.command,
    color:
      "bg-status-success/10 text-status-success border-status-success/40",
  },
  url: {
    label: TRANSPORT_LABEL.url,
    color:
      "bg-accent-subtle text-accent-subtle-foreground border-link",
  },
};

export type MCPServerCategory =
  | "AI"
  | "Data"
  | "Dev"
  | "Web"
  | "Files"
  | "Messaging"
  | "Tools";

/**
 * Get category for MCP server based on tags
 */
export function getMCPServerCategory(tags: string[]): MCPServerCategory {
  const lowerTags = tags.map((tag) => tag.toLowerCase());

  if (
    lowerTags.some(
      (tag) =>
        tag.includes("ai") ||
        tag.includes("llm") ||
        tag.includes("search") ||
        tag.includes("memory")
    )
  ) {
    return "AI";
  }

  if (
    lowerTags.some(
      (tag) =>
        tag.includes("database") ||
        tag.includes("data") ||
        tag.includes("analytics")
    )
  ) {
    return "Data";
  }

  if (
    lowerTags.some(
      (tag) =>
        tag.includes("git") ||
        tag.includes("repository") ||
        tag.includes("github")
    )
  ) {
    return "Dev";
  }

  if (
    lowerTags.some(
      (tag) =>
        tag.includes("web") || tag.includes("browser") || tag.includes("fetch")
    )
  ) {
    return "Web";
  }

  if (
    lowerTags.some((tag) => tag.includes("file") || tag.includes("filesystem"))
  ) {
    return "Files";
  }

  if (
    lowerTags.some(
      (tag) =>
        tag.includes("message") ||
        tag.includes("slack") ||
        tag.includes("gmail")
    )
  ) {
    return "Messaging";
  }

  return "Tools";
}

/**
 * Get CSS classes for category badge
 */
export function getCategoryColorClasses(category: MCPServerCategory): string {
  const colorMap: Record<MCPServerCategory, string> = {
    AI: "bg-accent-subtle text-accent-subtle-foreground border-link",
    Data: "bg-accent-subtle text-accent-subtle-foreground border-link",
    Dev: "bg-muted text-foreground border-border",
    Web: "bg-status-success/10 text-status-success border-status-success/40",
    Files: "bg-muted text-foreground border-border",
    Messaging:
      "bg-accent-subtle text-accent-subtle-foreground border-link",
    Tools:
      "bg-background text-foreground border-border",
  };

  return colorMap[category];
}

/**
 * Constants for MCP server configuration
 */
export const MCP_CONSTANTS = {
  DEFAULT_CONTAINER_PORT: 8000,
} as const;

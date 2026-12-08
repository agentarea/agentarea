/** What the MCP address an agent asked a token for says about the grant. */

function path(resource: string | null | undefined): string | null {
  if (!resource) return null;
  try {
    return new URL(resource).pathname.replace(/\/+$/, "");
  } catch {
    return null;
  }
}

/** The token of a folder link's address (/mcp/s/<token>), or null. */
export function folderLinkToken(
  resource: string | null | undefined
): string | null {
  const match = /^\/mcp\/s\/([A-Za-z0-9_-]{16,64})$/.exec(path(resource) ?? "");
  return match ? match[1] : null;
}

/** The workspace a pinned address (/mcp/w/<workspace>) names, or null. */
export function pinnedWorkspace(
  resource: string | null | undefined
): string | null {
  const match = /^\/mcp\/w\/([a-z0-9-]{1,120})$/.exec(path(resource) ?? "");
  return match ? match[1] : null;
}

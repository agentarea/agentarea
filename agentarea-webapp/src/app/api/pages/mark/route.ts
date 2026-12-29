import { NextResponse } from "next/server";
import { z } from "zod";
import {
  readMcpInstance,
  readOpenApiConnection,
} from "@/app/w/[workspace]/(main)/connections/connection-item";
import { getConnection, getMCPServer } from "@/lib/api";
import {
  mcpIdentity,
  nameInitials,
  openApiIdentity,
  type EntityIdentity,
} from "@/lib/entity-identity";
import { optionalApiData, requireApiData } from "@/lib/server-resource";

async function markOf(id: string): Promise<EntityIdentity> {
  const connection = requireApiData(await getConnection(id), "Connection");
  const api = readOpenApiConnection(connection);
  if (api) return openApiIdentity(api);
  const instance = readMcpInstance(connection);
  if (!instance)
    throw new Error(`Unknown kind of connection: ${connection.kind}`);
  const spec = instance.server_spec_id
    ? optionalApiData(
        await getMCPServer(instance.server_spec_id),
        `MCP server ${instance.server_spec_id}`
      )
    : null;
  return {
    ...mcpIdentity(instance, spec),
    initials: nameInitials(connection.name),
  };
}

/** The logo of a connection a live page reads, as the person looking at it sees it. */
export async function GET(request: Request) {
  const id = z.uuid().safeParse(new URL(request.url).searchParams.get("id"));
  if (!id.success) {
    return NextResponse.json({ detail: "Not a connection" }, { status: 400 });
  }
  try {
    return NextResponse.json(await markOf(id.data), {
      headers: { "Cache-Control": "private, max-age=3600" },
    });
  } catch (error) {
    console.error("The logo of a connection could not be read", error);
    return NextResponse.json({ detail: "No logo" }, { status: 502 });
  }
}

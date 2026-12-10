import { listMCPServerInstances, listStreamSources } from "@/lib/api";
import { getServerSession } from "@/lib/ory/flows";
import { requireApiData } from "@/lib/server-resource";
import type { SourceType } from "@/lib/sourceTypes";
import { deleteStreamSourceAction } from "../actions";
import StreamSourcesTableView from "./StreamSourcesTableView";

/** The stream's sources, read on the server, in their table. */
export default async function StreamSourcesTable({
  streamId,
  types,
}: {
  streamId: string;
  types: SourceType[];
}) {
  const [sourcesResult, session, serversResult] = await Promise.all([
    listStreamSources(streamId),
    getServerSession(),
    listMCPServerInstances(),
  ]);
  const sources = requireApiData(sourcesResult, "stream sources");
  // A source that reads an MCP server is named and drawn by that server.
  const servers = requireApiData(serversResult, "MCP servers").map(
    ({ id, name, json_spec }) => ({ id, name, json_spec })
  );
  return (
    <StreamSourcesTableView
      streamId={streamId}
      sources={sources}
      types={types}
      servers={servers}
      viewerId={session?.identity?.id}
      onDelete={deleteStreamSourceAction.bind(null, streamId)}
    />
  );
}

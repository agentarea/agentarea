import type {
  McpServerInstanceResponse,
  ProjectResponse,
  WorkspaceFileListResponse,
} from "@/api/client/types.gen";
import type { FolderLabels } from "@/components/files/file-tree";
import { apiErrorMessage, formatApiError, type ApiResultLike } from "@/lib/api-errors";
import FilesClient from "./FilesClient";

// Projects and MCP Apps keep their files under their id; the tree shows
// their names instead.
const folderLabelsOf = (
  projects: ProjectResponse[],
  apps: McpServerInstanceResponse[]
): FolderLabels =>
  Object.fromEntries([
    ...projects.map((p) => [`projects/${p.id}`, p.name]),
    ...apps.map((a) => [`apps/${a.id}`, a.name]),
  ]);

export default async function FilesData({
  initialResult,
  namesResult,
  loadFailedLabel,
}: {
  namesResult: Promise<
    [
      ApiResultLike<ProjectResponse[]>,
      ApiResultLike<McpServerInstanceResponse[]>,
    ]
  >;
  initialResult: Promise<
    | { apiResult: ApiResultLike<WorkspaceFileListResponse> }
    | { exception: unknown }
  >;
  loadFailedLabel: string;
}) {
  let initialData: WorkspaceFileListResponse = { files: [], directories: [] };
  let initialLoadError: string | null = null;

  const result = await initialResult;
  if ("exception" in result) {
    console.error("Failed to load workspace files", result.exception);
    initialLoadError = `${loadFailedLabel}: ${formatApiError(result.exception)}`;
  } else if (result.apiResult.error || !result.apiResult.data) {
    initialLoadError = apiErrorMessage(result.apiResult, loadFailedLabel);
  } else {
    initialData = result.apiResult.data;
  }

  // Without the names the folders keep their ids; the files still load.
  const [projects, apps] = await namesResult.catch(
    (exception: unknown): Awaited<typeof namesResult> => {
      console.error("Failed to load folder names", exception);
      return [{ error: exception }, { error: exception }];
    }
  );
  for (const failed of [projects, apps].filter((r) => r.error)) {
    console.error("Failed to load folder names", failed.error);
  }

  return (
    <FilesClient
      initialData={initialData}
      initialLoadError={initialLoadError}
      folderLabels={folderLabelsOf(projects.data ?? [], apps.data ?? [])}
    />
  );
}

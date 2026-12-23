"use client";

import { useCallback } from "react";
import { FileViewerContent } from "@/components/files/file-viewer";
import { useWorkspaceSlug } from "@/hooks/useWorkspaceNavigation";
import { taskSandboxFileUrl } from "@/lib/task-files";

/** A file of the task, in a tab beside its conversation. */
export function TaskFilePane({
  agentId,
  taskId,
  path,
}: {
  agentId: string;
  taskId: string;
  path: string;
}) {
  const workspaceSlug = useWorkspaceSlug();
  const fetchUrl = useCallback(
    async (file: string) => ({
      data: taskSandboxFileUrl(agentId, taskId, file, workspaceSlug),
    }),
    [agentId, taskId, workspaceSlug]
  );
  return <FileViewerContent key={path} file={{ path }} fetchUrl={fetchUrl} />;
}

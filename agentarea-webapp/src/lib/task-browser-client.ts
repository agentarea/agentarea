import type { BrowserAction, BrowserFrame } from "@/lib/task-browser";
import { currentWorkspaceHeaders } from "@/lib/workspace-browser";

/** Looks at a task's browser after what the person did, if anything. Throws the API's error body. */
export async function viewBrowser(
  taskId: string,
  connectionId: string,
  action?: BrowserAction,
  signal?: AbortSignal
): Promise<BrowserFrame> {
  const response = await fetch(`/api/tasks/${taskId}/browser/${connectionId}`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      ...currentWorkspaceHeaders(),
    },
    body: JSON.stringify({ action }),
    signal,
  });
  const body = await response.json();
  if (!response.ok) throw body;
  return body as BrowserFrame;
}

/** Which of a task's browsers has a page open now; the only one is not asked. */
export async function findRunningBrowser(
  taskId: string,
  connectionIds: string[]
): Promise<string | undefined> {
  if (connectionIds.length < 2) return connectionIds[0];
  const open = await Promise.all(
    connectionIds.map((id) =>
      viewBrowser(taskId, id).then(
        (frame) => frame.open,
        (err: unknown) => {
          console.error(`Task browser ${id}:`, err);
          return false;
        }
      )
    )
  );
  return connectionIds.find((_, index) => open[index]);
}

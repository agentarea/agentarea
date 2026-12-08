import type { EventState } from "@/lib/events/reducer";

/**
 * A stopped or failed task keeps its conversation: a message continues it in a
 * new run instead of starting a task without that context.
 */
export function continuesClosedConversation(
  state: Pick<EventState, "status" | "executionStatus">
): boolean {
  return (
    state.executionStatus === "finished" &&
    (state.status === "cancelled" || state.status === "failed")
  );
}

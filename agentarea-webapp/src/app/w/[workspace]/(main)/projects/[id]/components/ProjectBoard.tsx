"use client";

import { useEffect, useState } from "react";
import {
  openFolderBoardAction,
  type FolderBoard,
} from "@/app/w/[workspace]/(main)/apps/actions";
import FormError from "@/components/FormError";
import { McpAppWorkspace } from "@/components/McpAppFrame";
import { SectionCard } from "@/components/Overview/OverviewCard";
import { Skeleton } from "@/components/ui/skeleton";

/** The folder's first app, open on the overview: how the work is going. */
export default function ProjectBoard({
  projectId,
  instanceIds,
}: {
  projectId: string;
  instanceIds: string[];
}) {
  const [state, setState] = useState<
    | { status: "loading" }
    | { status: "ready"; board: FolderBoard | null }
    | { status: "failed"; error: string }
  >({ status: "loading" });
  const key = instanceIds.join(",");

  useEffect(() => {
    let live = true;
    openFolderBoardAction(projectId, key ? key.split(",") : []).then(
      (result) => {
        if (!live) return;
        setState(
          result.ok
            ? { status: "ready", board: result.board }
            : { status: "failed", error: result.error }
        );
      }
    );
    return () => {
      live = false;
    };
  }, [projectId, key]);

  if (!key || (state.status === "ready" && !state.board)) return null;

  const board = state.status === "ready" ? state.board : null;
  return (
    <SectionCard>
      {state.status === "failed" ? (
        <div className="px-[15px] py-3">
          <FormError>{state.error}</FormError>
        </div>
      ) : board ? (
        <div className="flex h-[780px] min-h-0 flex-col">
          <McpAppWorkspace
            instanceId={board.instanceId}
            projectId={projectId}
            toolName={board.toolName}
            title={board.title}
            resource={board.resource}
          />
        </div>
      ) : (
        <Skeleton className="m-[15px] h-[750px]" />
      )}
    </SectionCard>
  );
}

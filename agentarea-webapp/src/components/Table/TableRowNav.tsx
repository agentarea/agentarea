"use client";

import type React from "react";
import { useTaskPeek } from "@/components/TaskPeek/TaskPeekContext";
import { TableRow } from "@/components/ui/table";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { taskIdFromHref } from "@/lib/task-peek";

/**
 * A table row that navigates when clicked; a task's row opens it beside the
 * page, as its link does.
 *
 * The destination crosses the server/client boundary as a string, which is the
 * whole point: an `onClick` closure cannot, so rows rendered from a server
 * component used to arrive inert -- React drops the handler and the row looks
 * clickable while doing nothing. Routing here also keeps the table on the
 * client router, matching the `<Link>` the grid view uses for the same item,
 * rather than reloading the document.
 */
export function TableRowNav({
  href,
  className,
  children,
  hasNativeLink = false,
  ...props
}: {
  href: string;
  className?: string;
  children: React.ReactNode;
  /** Leave keyboard activation to an anchor rendered inside the row. */
  hasNativeLink?: boolean;
} & React.HTMLAttributes<HTMLTableRowElement>) {
  const router = useWorkspaceRouter();
  const peek = useTaskPeek();
  const go = () => {
    const taskId = taskIdFromHref(href);
    if (peek && taskId) peek.open(taskId);
    else router.push(href);
  };

  return (
    <TableRow
      role={hasNativeLink ? undefined : "link"}
      tabIndex={hasNativeLink ? undefined : 0}
      onClick={(event) => {
        if (
          hasNativeLink &&
          event.target instanceof Element &&
          event.target.closest("a")
        ) {
          return;
        }
        go();
      }}
      onKeyDown={
        hasNativeLink
          ? undefined
          : (event) => {
              if (event.key === "Enter" || event.key === " ") {
                event.preventDefault();
                go();
              }
            }
      }
      className={className}
      {...props}
    >
      {children}
    </TableRow>
  );
}

export default TableRowNav;

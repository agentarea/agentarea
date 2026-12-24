"use client";

import type { ComponentProps } from "react";
import Link from "@/components/WorkspaceLink";
import { isPlainClick, taskIdFromHref } from "@/lib/task-peek";
import { useTaskPeek } from "./TaskPeekContext";

/**
 * A row's or card's link. One that leads to a task opens it beside the page on
 * a plain click; a new-tab click, and a link to anything else, go to the page.
 */
export default function PeekLink({
  href,
  onClick,
  ...props
}: Omit<ComponentProps<typeof Link>, "href"> & { href: string }) {
  const peek = useTaskPeek();
  const taskId = taskIdFromHref(href);
  return (
    <Link
      href={href}
      onClick={(event) => {
        onClick?.(event);
        if (!peek || !taskId || event.defaultPrevented) return;
        if (!isPlainClick(event)) return;
        event.preventDefault();
        peek.open(taskId);
      }}
      {...props}
    />
  );
}

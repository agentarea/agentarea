"use client";

import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

export default function InfoPanelShell({
  children,
  className,
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <div
      className={cn(
        "h-full overflow-auto border-l border-border",
        className
      )}
    >
      <div className="min-h-full bg-card">{children}</div>
    </div>
  );
}


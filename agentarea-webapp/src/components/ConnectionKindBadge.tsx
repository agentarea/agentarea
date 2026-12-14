"use client";

import { useTranslations } from "next-intl";
import type { ConnectionResponse } from "@/api/client/types.gen";
import { Badge } from "@/components/ui/badge";
import { cn } from "@/lib/utils";

/**
 * A connection's kind beside its name, where one list holds both kinds
 * (ADR-0071): the list is of connections, the badge says which protocol.
 */
export function ConnectionKindBadge({
  kind,
  className,
}: {
  kind: ConnectionResponse["kind"];
  className?: string;
}) {
  const t = useTranslations("MCPServersPage.sections");
  return (
    <Badge
      variant="outline"
      size="sm"
      className={cn("shrink-0 font-normal text-muted-foreground", className)}
    >
      {t(kind)}
    </Badge>
  );
}

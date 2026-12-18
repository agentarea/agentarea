"use client";

import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import { ChevronRight } from "lucide-react";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";

/** What the run was configured with and its ids: there when asked for, folded otherwise. */
export default function Details({ children }: { children: ReactNode }) {
  const t = useTranslations("TaskInfoPanel");
  return (
    <Collapsible className="group/details">
      <CollapsibleTrigger className="flex w-full items-center gap-1 rounded-md px-1 py-1 text-caption uppercase tracking-wide text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring">
        <ChevronRight
          aria-hidden
          className="h-3.5 w-3.5 transition-transform group-data-[state=open]/details:rotate-90 motion-reduce:transition-none"
        />
        {t("details")}
      </CollapsibleTrigger>
      <CollapsibleContent className="space-y-1.5 pt-1">
        {children}
      </CollapsibleContent>
    </Collapsible>
  );
}

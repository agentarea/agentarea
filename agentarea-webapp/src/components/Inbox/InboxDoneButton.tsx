"use client";

import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import { Check } from "lucide-react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

/** Marks blocked tasks done: a dark pill, the inbox's one finishing action. */
export function InboxDoneButton({
  onClick,
  children,
  className,
}: {
  onClick: () => void;
  /** The label; "Done" when omitted. */
  children?: ReactNode;
  className?: string;
}) {
  const t = useTranslations("InboxPage");
  return (
    <Button
      type="button"
      size="xs"
      onClick={onClick}
      title={t("dismissHint")}
      className={cn(
        "h-6 shrink-0 gap-1 rounded-full bg-foreground px-2.5 font-medium text-background shadow-none hover:bg-foreground/85 motion-reduce:transition-none max-[767px]:h-11",
        className
      )}
    >
      <Check strokeWidth={2.5} />
      {children ?? t("dismiss")}
    </Button>
  );
}

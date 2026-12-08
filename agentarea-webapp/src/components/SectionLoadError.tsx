"use client";

import { useTranslations } from "next-intl";
import { RefreshCw } from "lucide-react";
import FormError from "@/components/FormError";
import { Button } from "@/components/ui/button";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { cn } from "@/lib/utils";

/** A part of the page failed to load: say so, with a Retry that re-runs the server render. */
export default function SectionLoadError({
  message,
  className,
}: {
  message: string;
  className?: string;
}) {
  const router = useWorkspaceRouter();
  const t = useTranslations("Common");

  return (
    <FormError
      className={cn("mb-4 items-center", className)}
      action={
        <Button size="xs" variant="outline" onClick={() => router.refresh()}>
          <RefreshCw />
          {t("retry")}
        </Button>
      }
    >
      {message}
    </FormError>
  );
}

"use client";

import { useTranslations } from "next-intl";
import { RefreshCw } from "lucide-react";
import FormError from "@/components/FormError";
import { Button } from "@/components/ui/button";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { cn } from "@/lib/utils";

/**
 * A part of the page failed to load: say so, with a Retry that re-runs the
 * server render, or `onRetry` for a part the client fetched itself.
 */
export default function SectionLoadError({
  message,
  className,
  onRetry,
}: {
  message: string;
  className?: string;
  onRetry?: () => void;
}) {
  const router = useWorkspaceRouter();
  const t = useTranslations("Common");

  return (
    <FormError
      className={cn("mb-4 items-center", className)}
      action={
        <Button
          size="xs"
          variant="outline"
          onClick={onRetry ?? (() => router.refresh())}
        >
          <RefreshCw />
          {t("retry")}
        </Button>
      }
    >
      {message}
    </FormError>
  );
}

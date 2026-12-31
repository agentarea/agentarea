"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "next/navigation";
import { ArchiveRestore, Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { restoreWorkspaceAction } from "@/lib/workspace-actions";

export function RestoreWorkspaceButton({ slug }: { slug: string }) {
  const t = useTranslations("AllWorkspacesPage");
  const router = useRouter();
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();

  const restore = () => {
    setError(null);
    startTransition(async () => {
      const result = await restoreWorkspaceAction(slug);
      if (result.error !== undefined) {
        setError(result.error);
        return;
      }
      router.refresh();
    });
  };

  return (
    <div className="flex items-center gap-3">
      {error && (
        <p role="alert" className="text-caption text-status-danger">
          {error}
        </p>
      )}
      <Button
        variant="outline"
        size="xs"
        className="gap-1"
        disabled={pending}
        onClick={restore}
      >
        {pending ? <Loader2 className="animate-spin" /> : <ArchiveRestore />}
        {t("restore")}
      </Button>
    </div>
  );
}

"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { RotateCcw } from "lucide-react";
import BaseModal from "@/components/BaseModal/BaseModal";
import { Button } from "@/components/ui/button";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { apiErrorMessage } from "@/lib/api-errors";
import { restoreAgentVersionAction } from "../actions";

/** Goes back to a version; what it used and is gone is named before anything happens. */
export default function RestoreVersionButton({
  agentId,
  number,
  path,
  missing,
}: {
  agentId: string;
  number: number;
  path: string;
  /** Names of what the version used and the workspace no longer has. */
  missing: string[];
}) {
  const t = useTranslations("AgentsPage.versionsPage");
  const router = useWorkspaceRouter();
  const [error, setError] = useState<string | null>(null);

  const restore = async () => {
    setError(null);
    const result = await restoreAgentVersionAction(
      agentId,
      number,
      missing.length > 0
    );
    if (result.error || !result.data) {
      console.error("Failed to restore an agent version", result.error);
      setError(apiErrorMessage(result, t("restoreFailed")));
      return false;
    }
    router.replace(path);
    router.refresh();
  };

  return (
    <BaseModal
      type="confirm"
      icon={RotateCcw}
      title={t("restoreTitle", { number })}
      description={t("restoreDescription")}
      body={
        missing.length > 0 ? (
          <div className="text-compact">
            <p>{t("restoreMissing")}</p>
            <ul className="mt-1 list-disc pl-5 text-muted-foreground">
              {missing.map((name, index) => (
                <li key={`${name}-${index}`}>{name}</li>
              ))}
            </ul>
          </div>
        ) : undefined
      }
      confirmLabel={t("restore")}
      error={error}
      onConfirm={restore}
      onOpenChange={(open) => {
        if (open) setError(null);
      }}
    >
      <Button size="xs" variant="outline">
        <RotateCcw />
        {t("restore")}
      </Button>
    </BaseModal>
  );
}

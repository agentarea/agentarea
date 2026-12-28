"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "next/navigation";
import { Archive } from "lucide-react";
import BaseModal from "@/components/BaseModal/BaseModal";
import { Button } from "@/components/ui/button";
import { resetCurrencyCache } from "@/hooks/useCurrency";
import { archiveWorkspaceAction } from "../actions";

export default function ArchiveWorkspaceButton({ name }: { name: string }) {
  const t = useTranslations("SettingsPage.workspace");
  const router = useRouter();
  const [error, setError] = useState<string | null>(null);

  const archive = async () => {
    setError(null);
    const result = await archiveWorkspaceAction();
    if (result.error !== undefined) {
      setError(result.error);
      return false;
    }
    // Nobody can stay in it: on to the next workspace, as switching to it does.
    resetCurrencyCache();
    router.replace(result.path);
    router.refresh();
  };

  return (
    <BaseModal
      type="delete"
      icon={Archive}
      title={t("archiveConfirmTitle", { name })}
      description={t("archiveConfirmDescription")}
      confirmLabel={t("archive")}
      error={error}
      onConfirm={archive}
      onOpenChange={(next) => {
        if (next) setError(null);
      }}
    >
      <Button variant="destructiveOutline" size="sm" className="gap-1">
        <Archive />
        {t("archive")}
      </Button>
    </BaseModal>
  );
}

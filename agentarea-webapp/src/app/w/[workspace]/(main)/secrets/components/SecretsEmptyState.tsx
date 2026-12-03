"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import EmptyState from "@/components/EmptyState";
import SecretsScene from "@/components/illustrations/SecretsScene";
import { useViewerCapabilities } from "@/components/ViewerCapabilities";
import { CreateSecretDialog } from "./CreateSecretDialog";

/**
 * Empty state whose action opens the create dialog. The list itself is a
 * server component, so the dialog's open state has to live here.
 */
export function SecretsEmptyState() {
  const [open, setOpen] = useState(false);
  const { canAdminister } = useViewerCapabilities();
  const t = useTranslations("SecretsPage.empty");
  const tAdmin = useTranslations("AdminOnly");

  return (
    <>
      <EmptyState
        title={t("title")}
        description={t("description")}
        visual={<SecretsScene />}
        action={
          canAdminister
            ? { label: t("action"), onClick: () => setOpen(true) }
            : undefined
        }
        hints={
          canAdminister
            ? [
                { text: t("hints.provider"), href: "/models" },
                { text: t("hints.connection"), href: "/connections" },
                { text: t("hints.readOnce") },
              ]
            : [
                { text: tAdmin("hints.createSecret") },
                { text: tAdmin("membersLink"), href: "/members" },
              ]
        }
      />
      <CreateSecretDialog
        open={open}
        onOpenChange={setOpen}
        showTrigger={false}
      />
    </>
  );
}

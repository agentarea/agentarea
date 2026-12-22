"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { Copy } from "lucide-react";
import FormError from "@/components/FormError";
import {
  SectionCard,
  SectionCardHead,
} from "@/components/Overview/OverviewCard";
import { Switch } from "@/components/ui/switch";
import { setPerTaskAction } from "../[id]/actions";

/** Whether each task runs a copy of this server for itself. */
export function ServerCopiesSection({
  connectionId,
  perTask,
  keepsFiles,
}: {
  connectionId: string;
  perTask: boolean;
  keepsFiles: boolean;
}) {
  const t = useTranslations("ServerCopies");
  const [error, setError] = useState<string | null>(null);
  const [pending, startSaving] = useTransition();

  const save = (on: boolean) =>
    startSaving(async () => {
      const result = await setPerTaskAction(connectionId, on);
      setError(result.error ?? null);
    });

  return (
    <SectionCard>
      <SectionCardHead
        icon={<Copy />}
        title={t("title")}
        action={
          <Switch
            checked={perTask}
            onCheckedChange={save}
            disabled={pending}
            aria-label={t("title")}
          />
        }
      />
      <div className="space-y-2 px-[15px] py-3">
        <p className="text-[12.5px]">{t("description")}</p>
        {keepsFiles && <p className="note">{t("filesHint")}</p>}
        {error && <FormError>{error}</FormError>}
      </div>
    </SectionCard>
  );
}

"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { Tag } from "lucide-react";
import FormError from "@/components/FormError";
import {
  SectionCard,
  SectionCardHead,
} from "@/components/Overview/OverviewCard";
import { Input } from "@/components/ui/input";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { apiErrorDetail, formatApiError } from "@/lib/api-errors";
import { updateConnectionAction } from "../[id]/actions";
import { SectionEditAction } from "./SectionEditAction";

/**
 * A connection's name, renamed in place. Two accounts of one catalog item
 * start as "<item>" and "<item> 2"; this is where they get names that say
 * which account each one is.
 */
export function ConnectionNameSection({
  connectionId,
  name,
}: {
  connectionId: string;
  name: string;
}) {
  const t = useTranslations("MCPServersPage.nameSection");
  const router = useWorkspaceRouter();
  const [draft, setDraft] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const close = () => {
    setDraft(null);
    setError(null);
  };

  const save = async () => {
    const next = (draft ?? "").trim();
    if (!next) {
      setError(t("required"));
      return;
    }
    if (next === name) {
      close();
      return;
    }
    setSaving(true);
    setError(null);
    try {
      const result = await updateConnectionAction(connectionId, { name: next });
      if (result.error) {
        // A refusal says why in the API's words: a 409 names the policies
        // that still refer to the current name.
        setError(apiErrorDetail(result, t("saveFailed")));
        return;
      }
      close();
      router.refresh();
    } catch (err) {
      console.error("Failed to rename connection", err);
      setError(`${t("saveFailed")}: ${formatApiError(err)}`);
    } finally {
      setSaving(false);
    }
  };

  return (
    <SectionCard>
      <SectionCardHead
        icon={<Tag />}
        title={t("title")}
        action={
          <SectionEditAction
            open={draft !== null}
            hasRows
            busy={saving}
            onOpen={() => {
              setError(null);
              setDraft(name);
            }}
            onCancel={close}
            onSave={save}
            saveLabel={t("save")}
          />
        }
      />
      <div className="space-y-2 px-[15px] py-3">
        {error && <FormError>{error}</FormError>}
        {draft !== null ? (
          <Input
            value={draft}
            onChange={(event) => setDraft(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter") {
                event.preventDefault();
                void save();
              }
              if (event.key === "Escape") close();
            }}
            maxLength={255}
            aria-label={t("title")}
            disabled={saving}
            autoFocus
          />
        ) : (
          <p className="text-body">{name}</p>
        )}
      </div>
    </SectionCard>
  );
}

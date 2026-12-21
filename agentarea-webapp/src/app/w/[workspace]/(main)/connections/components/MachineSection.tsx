"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { Server } from "lucide-react";
import FormError from "@/components/FormError";
import {
  SectionCard,
  SectionCardHead,
} from "@/components/Overview/OverviewCard";
import SectionLoadError from "@/components/SectionLoadError";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { apiErrorMessage } from "@/lib/api-errors";
import { updateConnectionAction } from "../[id]/actions";
import type { MachineChoices } from "../machine";
import { SectionEditAction } from "./SectionEditAction";

// A select item cannot carry "", so AgentArea has a value of its own.
const PLATFORM = "platform";

/**
 * Where a container connection runs: on AgentArea, or on one of the
 * workspace's own machines. A section card of the connection page, edited in
 * place like its egress exit.
 */
export function MachineSection({
  instanceId,
  machineId,
  choices,
  readOnly = false,
}: {
  instanceId: string;
  machineId: string | null;
  choices: MachineChoices;
  /** The caller may not change the connection: the machine is only shown. */
  readOnly?: boolean;
}) {
  const t = useTranslations("Machines.section");
  const tPicker = useTranslations("Machines.picker");
  const [draft, setDraft] = useState<{ machineId: string | null } | null>(
    null
  );
  const [error, setError] = useState<string | null>(null);
  const [saving, startSaving] = useTransition();

  const machines = choices.status === "ready" ? choices.machines : [];
  const current = machines.find((machine) => machine.id === machineId);

  const save = () =>
    startSaving(async () => {
      if (!draft) return;
      const result = await updateConnectionAction(instanceId, {
        mcp: { dataplane_id: draft.machineId },
      });
      if (result.error) {
        setError(apiErrorMessage(result, t("saveFailed")));
        return;
      }
      setError(null);
      setDraft(null);
    });

  return (
    <SectionCard>
      <SectionCardHead
        icon={<Server />}
        title={t("title")}
        action={
          choices.status === "ready" && !readOnly ? (
            <SectionEditAction
              open={draft !== null}
              hasRows
              busy={saving}
              onOpen={() => {
                setError(null);
                setDraft({ machineId: current?.id ?? null });
              }}
              onCancel={() => setDraft(null)}
              onSave={save}
              saveLabel={t("save")}
            />
          ) : undefined
        }
      />
      <div className="space-y-3 px-[15px] py-3">
        {choices.status === "error" ? (
          <div className="[&>div]:mb-0">
            <SectionLoadError message={choices.message} />
          </div>
        ) : draft !== null ? (
          <>
            <Select
              value={draft.machineId ?? PLATFORM}
              onValueChange={(next) =>
                setDraft({ machineId: next === PLATFORM ? null : next })
              }
              disabled={saving}
            >
              <SelectTrigger className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={PLATFORM}>{tPicker("platform")}</SelectItem>
                {machines.map((machine) => (
                  <SelectItem key={machine.id} value={machine.id}>
                    {machine.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <p className="note">{t("restartHint")}</p>
            {error && <FormError>{error}</FormError>}
          </>
        ) : (
          <p className="text-[12.5px]">
            {!machineId
              ? t("platform")
              : (current?.name ?? t("unknown", { id: machineId }))}
          </p>
        )}
      </div>
    </SectionCard>
  );
}

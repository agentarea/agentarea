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
import Link from "@/components/WorkspaceLink";
import { apiErrorMessage } from "@/lib/api-errors";
import { updateConnectionAction } from "../[id]/actions";
import {
  ANY_MACHINE,
  placementPatch,
  placementValue,
  PLATFORM,
  type MachineChoices,
  type RunOn,
} from "../machine";
import { SectionEditAction } from "./SectionEditAction";

/**
 * Where a container connection runs: on AgentArea, on one of the
 * workspace's own machines, or on any of them. A section card of the
 * connection page, edited in place like its egress exit.
 */
export function MachineSection({
  instanceId,
  runOn,
  machineId,
  choices,
  readOnly = false,
}: {
  instanceId: string;
  runOn: RunOn | undefined;
  machineId: string | null;
  choices: MachineChoices;
  /** The caller may not change the connection: the machine is only shown. */
  readOnly?: boolean;
}) {
  const t = useTranslations("Machines.section");
  const tPicker = useTranslations("Machines.picker");
  const [draft, setDraft] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [saving, startSaving] = useTransition();

  const machines = choices.status === "ready" ? choices.machines : [];
  const current = machines.find((machine) => machine.id === machineId);

  const save = () =>
    startSaving(async () => {
      if (!draft) return;
      const result = await updateConnectionAction(instanceId, {
        mcp: placementPatch(draft),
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
                setDraft(
                  runOn === "machines" || current
                    ? placementValue(runOn, machineId)
                    : PLATFORM
                );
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
            <Select value={draft} onValueChange={setDraft} disabled={saving}>
              <SelectTrigger className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={PLATFORM}>{tPicker("platform")}</SelectItem>
                <SelectItem value={ANY_MACHINE}>{tPicker("any")}</SelectItem>
                {machines.map((machine) => (
                  <SelectItem key={machine.id} value={machine.id}>
                    {machine.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            {draft === ANY_MACHINE && <p className="note">{t("anyHint")}</p>}
            <p className="note">{t("restartHint")}</p>
            <Link
              href="/infrastructure"
              className="inline-block text-caption text-link hover:underline"
            >
              {t("addMachine")}
            </Link>
            {error && <FormError>{error}</FormError>}
          </>
        ) : (
          <p className="text-caption">
            {runOn === "machines"
              ? t("any")
              : !machineId
                ? t("platform")
                : (current?.name ?? t("unknown", { id: machineId }))}
          </p>
        )}
      </div>
    </SectionCard>
  );
}

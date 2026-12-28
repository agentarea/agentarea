"use client";

import { useRef, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { Play, Settings2 } from "lucide-react";
import type { ImportPreview } from "@/api/client/types.gen";
import {
  BlueprintDialogContent,
  BlueprintFields,
} from "@/components/ui/blueprint-sheet";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { useViewerCapabilities } from "@/components/ViewerCapabilities";
import Link from "@/components/WorkspaceLink";
import { useBalance } from "@/hooks/useBalance";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { apiErrorMessage, formatApiError } from "@/lib/api-errors";
import { formatMoney } from "@/lib/money";
import { useWorkspaceBillingUrl } from "@/lib/use-billing-url";
import {
  analyzeBundleAction,
  analyzeCatalogBundleAction,
  findSavedTaskAction,
  installBundleAction,
  listActiveModelInstancesAction,
  runCatalogTaskAction,
} from "./actions";
import {
  analyzeRequestFor,
  buildInstallRequest,
  initialEdit,
  installRequestFor,
  type InstallDraft,
} from "./bundle-plan";
import {
  installedTaskId,
  taskReadiness,
  type CatalogTask,
  type TaskGap,
} from "./catalog-tasks";

type Step =
  | { kind: "closed" }
  | { kind: "checking" }
  | { kind: "error"; message: string }
  | { kind: "setup"; missing: TaskGap[] }
  | { kind: "installed"; definitionId: string }
  | { kind: "ready"; draft: InstallDraft; agents: number }
  | { kind: "starting" };

/** Where a person finishes setting up the task's bundle; it runs the task once installed. */
export function taskSetupHref(task: CatalogTask): string {
  return `/explore?${new URLSearchParams({
    type: "bundles",
    item: task.bundleItemId,
    run: task.key,
  })}`;
}

/**
 * Starts one catalog task. A click checks this workspace: when nothing has to
 * be asked, it starts on one more click (installing the bundle underneath if
 * it is not here yet); when something is missing, it sends the person to set
 * the bundle up, and the task runs once that install is done. The run is paid
 * from the balance as it goes, up to the task's run budget.
 */
export function CatalogTaskRun({ task }: { task: CatalogTask }) {
  const t = useTranslations("CatalogPage.tasks");
  const tBundle = useTranslations("BundleInstall");
  const tBalance = useTranslations("Balance");
  const locale = useLocale();
  const router = useWorkspaceRouter();
  const { canAdminister } = useViewerCapabilities();
  const balance = useBalance();
  const billingUrl = useWorkspaceBillingUrl();
  const [step, setStep] = useState<Step>({ kind: "closed" });
  // Each opening of the dialog; a check answers only the opening it was made for.
  const opening = useRef(0);

  const free = balance.status === "ready" && balance.balance.locked;
  const exhausted =
    free || (balance.status === "ready" && balance.balance.exhausted);
  const canTopUp =
    balance.status === "ready" &&
    Boolean(billingUrl && balance.balance.viewer_is_payer);
  const cap = task.runCap
    ? formatMoney(task.runCap.amount, task.runCap.currency, locale)
    : null;

  async function check() {
    const mine = ++opening.current;
    // A dialog closed, or opened again, since this check began ignores it.
    const answer = (next: Step) => {
      if (opening.current === mine) setStep(next);
    };
    setStep({ kind: "checking" });
    try {
      const [analyzed, models] = await Promise.all([
        analyzeCatalogBundleAction(task.bundleItemId),
        listActiveModelInstancesAction(),
      ]);
      if (analyzed.error || !analyzed.data) {
        answer({
          kind: "error",
          message: apiErrorMessage(analyzed, tBundle("analyzeFailed")),
        });
        return;
      }
      const preview: ImportPreview = analyzed.data;
      const edit = initialEdit(preview, models.data ?? []);
      const readiness = taskReadiness(preview, edit);
      if (readiness.kind === "setup") {
        answer({ kind: "setup", missing: readiness.missing });
        return;
      }
      if (readiness.kind === "installed") {
        const found = await findSavedTaskAction(task.name, task.prompt);
        if (found.error) {
          answer({
            kind: "error",
            message: apiErrorMessage(found, t("checkFailed")),
          });
          return;
        }
        answer(
          found.data
            ? { kind: "installed", definitionId: found.data }
            : {
                kind: "setup",
                missing: [{ kind: "issue", message: t("savedTaskMissing") }],
              }
        );
        return;
      }
      answer({
        kind: "ready",
        draft: buildInstallRequest(preview, edit, canAdminister),
        agents: preview.bundle.agents?.length ?? 0,
      });
    } catch (e) {
      console.error("Failed to check the catalog task", e);
      answer({
        kind: "error",
        message: `${t("checkFailed")}: ${formatApiError(e)}`,
      });
    }
  }

  async function run(definitionId: string) {
    const started = await runCatalogTaskAction(definitionId);
    if (started.error || !started.data) {
      setStep({
        kind: "error",
        message: apiErrorMessage(started, t("runFailed")),
      });
      return;
    }
    router.push(`/tasks/${started.data}`);
  }

  async function start() {
    const current = step;
    setStep({ kind: "starting" });
    try {
      if (current.kind === "installed") {
        await run(current.definitionId);
        return;
      }
      if (current.kind !== "ready") return;
      const planned = await analyzeBundleAction(
        analyzeRequestFor(current.draft)
      );
      if (planned.error || !planned.data) {
        setStep({
          kind: "error",
          message: apiErrorMessage(planned, tBundle("analyzeFailed")),
        });
        return;
      }
      const blocking = (planned.data.issues ?? []).filter(
        (i) => i.severity === "block"
      );
      const body = installRequestFor(current.draft, planned.data);
      if (blocking.length || !body) {
        setStep({
          kind: "setup",
          missing: blocking.map((i) => ({
            kind: "issue" as const,
            message: i.message,
          })),
        });
        return;
      }
      const installed = await installBundleAction(body);
      if (installed.error || !installed.data) {
        setStep({
          kind: "error",
          message: apiErrorMessage(installed, tBundle("installFailed")),
        });
        return;
      }
      const definitionId = installedTaskId(installed.data, task.key);
      if (!definitionId) {
        setStep({
          kind: "setup",
          missing: [{ kind: "issue", message: t("savedTaskMissing") }],
        });
        return;
      }
      await run(definitionId);
    } catch (e) {
      console.error("Failed to start the catalog task", e);
      setStep({
        kind: "error",
        message: `${t("runFailed")}: ${formatApiError(e)}`,
      });
    }
  }

  const open = step.kind !== "closed";
  const busy = step.kind === "checking" || step.kind === "starting";
  const canStart =
    (step.kind === "ready" || step.kind === "installed") && !exhausted;

  let actions: React.ReactNode = null;
  if (step.kind === "setup") {
    actions = (
      <Button asChild size="sm">
        <Link href={taskSetupHref(task)}>
          <Settings2 />
          {t("setUp")}
        </Link>
      </Button>
    );
  } else if (
    exhausted &&
    canTopUp &&
    (step.kind === "ready" || step.kind === "installed")
  ) {
    actions = (
      <Button asChild size="sm">
        <Link href={billingUrl}>
          {free ? tBalance("subscribe") : t("topUp")}
        </Link>
      </Button>
    );
  } else if (step.kind !== "error") {
    actions = (
      <Button
        size="sm"
        onClick={() => void start()}
        disabled={!canStart || busy}
        isLoading={step.kind === "starting"}
      >
        <Play />
        {t("start")}
      </Button>
    );
  }

  return (
    <>
      <Button
        size="sm"
        variant="outline"
        type="button"
        onClick={(e) => {
          e.preventDefault();
          e.stopPropagation();
          void check();
        }}
      >
        <Play />
        {t("run")}
      </Button>
      <Dialog
        open={open}
        onOpenChange={(next) => {
          if (!next && step.kind !== "starting") {
            opening.current += 1;
            setStep({ kind: "closed" });
          }
        }}
      >
        {open && (
          <BlueprintDialogContent
            title={task.name}
            description={t("from", { bundle: task.bundleTitle })}
            // The cap is the bundle's policy; an install by someone who may not
            // set policies leaves it out, so only an installed bundle may claim it.
            note={
              cap && (canAdminister || step.kind === "installed")
                ? t("cap", { cap })
                : t("paidAsItRuns")
            }
            actions={actions}
          >
            <BlueprintFields>
              {step.kind === "checking" && (
                <StatusIndicator kind="running" size="sm" className="text-body">
                  {t("checking")}
                </StatusIndicator>
              )}
              {step.kind === "starting" && (
                <StatusIndicator kind="running" size="sm" className="text-body">
                  {t("starting")}
                </StatusIndicator>
              )}
              {step.kind === "error" && (
                <StatusIndicator kind="failed" size="sm" className="text-body">
                  {step.message}
                </StatusIndicator>
              )}
              {step.kind === "ready" && (
                <p className="text-body">
                  {t("willInstall", { agents: step.agents })}
                </p>
              )}
              {step.kind === "installed" && (
                <p className="text-body">{t("alreadyInstalled")}</p>
              )}
              {step.kind === "setup" && (
                <div className="space-y-2 text-body">
                  <p>{t("needsSetup")}</p>
                  <ul className="list-disc space-y-1 pl-5 text-muted-foreground">
                    {step.missing.map((m, i) => (
                      <li key={i}>
                        {m.kind === "setup"
                          ? m.label
                          : m.kind === "model"
                            ? t("modelFor", { agent: m.agent })
                            : m.message}
                      </li>
                    ))}
                  </ul>
                </div>
              )}
              {exhausted &&
                (step.kind === "ready" || step.kind === "installed") && (
                  <p className="text-body text-muted-foreground">
                    {free
                      ? tBalance(canTopUp ? "freePayer" : "freeMember")
                      : canTopUp
                        ? t("balanceOut")
                        : t("balanceOutMember")}
                  </p>
                )}
              {task.prompt && step.kind !== "error" && (
                <p className="line-clamp-4 whitespace-pre-line text-caption text-muted-foreground">
                  {task.prompt}
                </p>
              )}
            </BlueprintFields>
          </BlueprintDialogContent>
        )}
      </Dialog>
    </>
  );
}

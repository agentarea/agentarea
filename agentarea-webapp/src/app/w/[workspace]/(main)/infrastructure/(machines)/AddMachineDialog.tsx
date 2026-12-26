"use client";

import { useEffect, useState } from "react";
import { useFormatter, useTranslations } from "next-intl";
import { Loader2, Server, SquareTerminal, Tag } from "lucide-react";
import { Controller, useForm } from "react-hook-form";
import CopyContentsButton from "@/components/CopyContentsButton";
import FieldError from "@/components/FieldError";
import FormLabel from "@/components/FormLabel/FormLabel";
import { HARNESS_OPTIONS, harnessOf } from "@/components/harnesses";
import { SuccessModalContent } from "@/components/SuccessModal";
import {
  BlueprintDialogContent,
  BlueprintFields,
} from "@/components/ui/blueprint-sheet";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { PLATFORM_IMAGE_TAG } from "@/lib/app-version";
import { formatDate } from "@/lib/dates";
import { DOCS_URL } from "@/lib/docs-url";
import { useClientApiUrl } from "@/lib/use-client-api-url";
import { createMachineTokenAction, type MachineToken } from "./actions";
import type { Machine } from "./machine";
import {
  apiReach,
  hasCommandSandbox,
  machineCommand,
  MCP_PURPOSE,
} from "./machine-command";

// A generic client runs nothing, and a custom ACP command has to be typed.
const HARNESS_PURPOSES = HARNESS_OPTIONS.filter(
  ({ value }) => value !== "harness" && value !== "acp"
);

const POLL_MS = 3000;

interface MachineFormValues {
  name: string;
  purpose: string;
}

/** The command that joins the machine, and whether it has connected yet. */
function MachineCommandStep({
  values: { name, purpose },
  joinToken,
  machines,
  onClose,
}: {
  values: MachineFormValues;
  joinToken: MachineToken;
  machines: Machine[];
  onClose: () => void;
}) {
  const t = useTranslations("Infrastructure.machines.command");
  const format = useFormatter();
  const router = useWorkspaceRouter();
  const apiUrl = useClientApiUrl();
  const connected = machines.some(
    (machine) => machine.joinTokenId === joinToken.id && machine.connected
  );

  useEffect(() => {
    if (connected) return;
    const interval = setInterval(() => router.refresh(), POLL_MS);
    return () => clearInterval(interval);
  }, [connected, router]);

  const mcp = purpose === MCP_PURPOSE;
  const cli = harnessOf(purpose).label;
  const command = machineCommand({
    purpose,
    name,
    apiUrl,
    imageTag: PLATFORM_IMAGE_TAG || "VERSION",
    joinToken,
    userId: joinToken.userId,
  });
  const reach = apiReach(apiUrl);
  const guide = mcp
    ? "/guides/mcp/run-servers-on-your-machines"
    : "/guides/agents/run-a-harness-on-your-machine";

  return (
    <SuccessModalContent
      title={t("title")}
      description={
        mcp
          ? t("needsMcp")
          : purpose === "claude"
            ? t("needsClaude")
            : t("needsHarness", { cli })
      }
      doneLabel={t("done")}
      onDone={onClose}
    >
      <div className="min-w-0 space-y-2">
        <div className="flex items-center justify-between gap-2">
          <FormLabel icon={SquareTerminal}>{t("label")}</FormLabel>
          <CopyContentsButton text={command} />
        </div>
        <pre className="max-h-56 overflow-auto whitespace-pre-wrap break-all rounded-md border border-border/50 bg-muted/30 px-3 py-2 font-mono text-caption">
          {command}
        </pre>
        <p className="text-caption text-foreground">
          {t("copy", {
            until: formatDate(format, joinToken.expiresAt, "dateTime"),
          })}
        </p>
      </div>
      {!PLATFORM_IMAGE_TAG && (
        <p className="text-caption text-foreground">{t("version")}</p>
      )}
      {reach !== "https" && (
        <p className="text-caption text-foreground">{t(reach)}</p>
      )}
      {!mcp && !hasCommandSandbox(purpose) && (
        <p className="text-caption text-foreground">
          {t("unsandboxed", { cli })}
        </p>
      )}
      <div className="flex items-center justify-between gap-3">
        <span aria-live="polite">
          <StatusIndicator kind={connected ? "active" : "running"}>
            {connected ? t("connected", { name }) : t("waiting")}
          </StatusIndicator>
        </span>
        <a
          href={`${DOCS_URL}${guide}`}
          target="_blank"
          rel="noopener noreferrer"
          className="text-caption text-link hover:underline"
        >
          {t("guide")}
        </a>
      </div>
    </SuccessModalContent>
  );
}

/**
 * Names a machine and what it runs, then shows the command that joins it.
 * Mount per opening: the command holds a token that is shown once.
 */
export default function AddMachineDialog({
  machines,
  onClose,
}: {
  machines: Machine[];
  onClose: () => void;
}) {
  const t = useTranslations("Infrastructure.machines");
  const [issued, setIssued] = useState<{
    values: MachineFormValues;
    joinToken: MachineToken;
  } | null>(null);
  const [submitError, setSubmitError] = useState<string | null>(null);

  const {
    control,
    register,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm<MachineFormValues>({
    defaultValues: { name: "", purpose: "claude" },
  });

  const onSubmit = async (values: MachineFormValues) => {
    setSubmitError(null);
    const name = values.name.trim();
    try {
      const result = await createMachineTokenAction(name);
      if (!result.ok) {
        setSubmitError(result.message);
        return;
      }
      setIssued({ values: { ...values, name }, joinToken: result.token });
    } catch (error) {
      console.error("Failed to create a machine's join token", error);
      setSubmitError(t("form.failed"));
    }
  };

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next && !isSubmitting) onClose();
      }}
    >
      {issued ? (
        <MachineCommandStep {...issued} machines={machines} onClose={onClose} />
      ) : (
        <BlueprintDialogContent
          title={t("form.title")}
          description={t("form.description")}
          actions={
            <Button
              size="sm"
              type="submit"
              form="machine-form"
              disabled={isSubmitting}
            >
              {isSubmitting && <Loader2 className="animate-spin" />}
              {t("form.submit")}
            </Button>
          }
        >
          <form id="machine-form" onSubmit={handleSubmit(onSubmit)}>
            <BlueprintFields>
              <div className="space-y-2">
                <FormLabel htmlFor="machine-name" icon={Tag} required>
                  {t("form.name")}
                </FormLabel>
                <Input
                  id="machine-name"
                  autoComplete="off"
                  maxLength={255}
                  placeholder={t("form.namePlaceholder")}
                  disabled={isSubmitting}
                  {...register("name", {
                    validate: (v) =>
                      v.trim().length > 0 || t("form.nameRequired"),
                  })}
                />
                <FieldError message={errors.name?.message} />
              </div>
              <div className="space-y-2">
                <FormLabel htmlFor="machine-purpose" icon={Server}>
                  {t("form.purpose")}
                </FormLabel>
                <Controller
                  control={control}
                  name="purpose"
                  render={({ field }) => (
                    <Select
                      value={field.value}
                      onValueChange={field.onChange}
                      disabled={isSubmitting}
                    >
                      <SelectTrigger id="machine-purpose">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {HARNESS_PURPOSES.map(({ value, label }) => (
                          <SelectItem key={value} value={value}>
                            {label}
                          </SelectItem>
                        ))}
                        <SelectItem value={MCP_PURPOSE}>
                          {t("mcpServers")}
                        </SelectItem>
                      </SelectContent>
                    </Select>
                  )}
                />
              </div>
              {submitError && (
                <p className="form-error" role="alert">
                  {submitError}
                </p>
              )}
            </BlueprintFields>
          </form>
        </BlueprintDialogContent>
      )}
    </Dialog>
  );
}

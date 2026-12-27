"use client";

import {
  useEffect,
  useRef,
  useState,
  useTransition,
  type ReactNode,
} from "react";
import { useTranslations } from "next-intl";
import { ExternalLink, LogIn } from "lucide-react";
import type { ChatGptDeviceCodeResponse } from "@/api/client/types.gen";
import FormLabel from "@/components/FormLabel/FormLabel";
import { PlanWindows, PlanWindowsSkeleton } from "@/components/PlanWindows";
import { Button } from "@/components/ui/button";
import { CopyableText } from "@/components/ui/copyable-text";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { apiErrorMessage } from "@/lib/api-errors";
import {
  completeChatGptSignInAction,
  getPlanUsageAction,
  startChatGptSignInAction,
} from "@/lib/server-actions";

type Step =
  | { kind: "idle" }
  | { kind: "code"; code: ChatGptDeviceCodeResponse }
  | { kind: "failed"; message: string };

type Outcome = "signedIn" | "expired" | "cancelled" | { error?: unknown };

// Asks whether the code was entered, at the interval ChatGPT names, until it
// was, the code expires, or the person cancels.
async function untilEntered(
  configId: string,
  code: ChatGptDeviceCodeResponse,
  signal: AbortSignal
): Promise<Outcome> {
  const expiresAt = Date.now() + code.expires_in * 1000;
  while (Date.now() < expiresAt) {
    await new Promise((resolve) => setTimeout(resolve, code.interval * 1000));
    if (signal.aborted) return "cancelled";
    try {
      const result = await completeChatGptSignInAction(configId);
      if (signal.aborted) return "cancelled";
      if (!result.data) return result;
      if (result.data.signed_in) return "signedIn";
    } catch (err) {
      // The page lost its server for a moment; the code is still good.
      console.error("Failed to check the ChatGPT sign-in", err);
    }
  }
  return "expired";
}

// A configuration of a ChatGPT subscription provider holds a ChatGPT sign-in
// instead of an API key: the device-code login of the Codex CLI. On a new
// configuration, signing in saves it first.
export default function ChatGptSignIn({
  resolveConfigId,
  signedIn,
  onSignedIn,
  planUsage,
}: {
  resolveConfigId: () => Promise<string | undefined>;
  signedIn: boolean;
  onSignedIn: () => void;
  /** The plan's usage as the page loaded; a sign-in made here reads its own. */
  planUsage?: ReactNode;
}) {
  const t = useTranslations("ProviderConfigForm.chatgpt");
  const tUsage = useTranslations("PlanUsage");
  const [step, setStep] = useState<Step>({ kind: "idle" });
  const [freshUsage, setFreshUsage] = useState<ReactNode>(null);
  const [isPending, startTransition] = useTransition();

  const waiting = useRef<AbortController | null>(null);
  useEffect(() => () => waiting.current?.abort(), []);

  const fail = (message: string) => setStep({ kind: "failed", message });

  const start = () =>
    startTransition(async () => {
      const configId = await resolveConfigId();
      if (!configId) return;
      const result = await startChatGptSignInAction(configId);
      if (!result.data) return fail(apiErrorMessage(result, t("failed")));
      setStep({ kind: "code", code: result.data });
      void waitForCode(configId, result.data);
    });

  const waitForCode = async (
    configId: string,
    code: ChatGptDeviceCodeResponse
  ) => {
    waiting.current = new AbortController();
    const outcome = await untilEntered(configId, code, waiting.current.signal);
    if (outcome === "cancelled") return;
    if (outcome === "expired") return fail(t("expired"));
    if (outcome !== "signedIn") {
      return fail(apiErrorMessage(outcome, t("failed")));
    }
    setStep({ kind: "idle" });
    setFreshUsage(<PlanWindowsSkeleton />);
    onSignedIn();
    await showUsage(configId);
  };

  const showUsage = async (configId: string) => {
    const usage = await getPlanUsageAction(configId);
    if (!usage.data) {
      console.error(
        "Failed to load plan usage:",
        apiErrorMessage(usage, configId)
      );
    }
    setFreshUsage(
      usage.data ? (
        <PlanWindows windows={usage.data.windows} now={new Date()} />
      ) : (
        <p className="note">{tUsage("unavailable")}</p>
      )
    );
  };

  const cancel = () => {
    waiting.current?.abort();
    setStep({ kind: "idle" });
  };

  return (
    <div className="space-y-2">
      <FormLabel icon={LogIn}>{t("title")}</FormLabel>
      <div className="space-y-4 rounded-md border border-border p-4">
        {step.kind === "code" ? (
          <CodeStep code={step.code} onCancel={cancel} />
        ) : (
          <>
            {step.kind === "failed" && (
              <StatusIndicator kind="failed" role="alert">
                {step.message}
              </StatusIndicator>
            )}
            <div className="flex flex-wrap items-center justify-between gap-3">
              {signedIn ? (
                <StatusIndicator kind="active">{t("signedIn")}</StatusIndicator>
              ) : (
                <p className="note min-w-0 flex-1 basis-64">
                  {t("description")}
                </p>
              )}
              <Button
                type="button"
                size="xs"
                variant={signedIn ? "outline" : "default"}
                isLoading={isPending}
                onClick={start}
              >
                {signedIn ? t("switchAccount") : t("signIn")}
              </Button>
            </div>
            {signedIn && (
              <div className="max-w-sm">{freshUsage ?? planUsage}</div>
            )}
          </>
        )}
      </div>
    </div>
  );
}

function CodeStep({
  code,
  onCancel,
}: {
  code: ChatGptDeviceCodeResponse;
  onCancel: () => void;
}) {
  const t = useTranslations("ProviderConfigForm.chatgpt");
  const tCommon = useTranslations("Common");
  return (
    <>
      <p className="text-body">{t("enterCode")}</p>
      <div className="flex flex-wrap items-center gap-3">
        <CopyableText
          text={code.user_code}
          className="w-auto gap-4 px-4 py-2"
          labelClassName="font-sans text-page-title font-semibold tracking-widest"
        />
        <Button asChild size="sm">
          <a href={code.verification_uri} target="_blank" rel="noreferrer">
            <ExternalLink />
            {t("openChatGpt")}
          </a>
        </Button>
      </div>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <StatusIndicator kind="running" role="status">
          {t("waiting")}
        </StatusIndicator>
        <Button type="button" size="xs" variant="ghost" onClick={onCancel}>
          {tCommon("cancel")}
        </Button>
      </div>
    </>
  );
}

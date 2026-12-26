"use client";

import { useActionState, useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import {
  Cpu,
  Globe,
  Loader2,
  Server,
  ShieldCheck,
  SquareTerminal,
} from "lucide-react";
import type { ClientResponse, DataplaneResponse } from "@/api/client/types.gen";
import FormError from "@/components/FormError";
import {
  SectionCard,
  SectionCardHead,
} from "@/components/Overview/OverviewCard";
import { Button } from "@/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import Link from "@/components/WorkspaceLink";
import { getRunnerStatusPresentation } from "@/lib/status";
import {
  saveAllowDomainsAction,
  setClientMachineAction,
  setRunnerModelAction,
  setRunnerSandboxAction,
} from "../actions";

/**
 * A Codex or Claude Code client's runner: whether it is connected, the machine
 * its turns run on, the hosts and the model they use. `machines` is null for
 * someone who may not see the workspace's machines.
 */
export function ClientRunner({
  client,
  machines,
}: {
  client: ClientResponse;
  machines: DataplaneResponse[] | null;
}) {
  const t = useTranslations("ClientsPage.runner");
  const status = getRunnerStatusPresentation(client.online ?? false);

  return (
    <div className="font-sans h-full w-full overflow-y-auto overscroll-contain bg-background px-4 pb-11 pt-[18px]">
      <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)]">
        <div className="flex min-w-0 flex-col gap-4">
          <SectionCard>
            <SectionCardHead
              icon={<SquareTerminal />}
              title={t("title")}
              action={
                <StatusIndicator kind={status.kind} size="sm">
                  {t(status.labelKey as "online" | "offline")}
                </StatusIndicator>
              }
            />
            <p className="note px-[15px] py-3">{t("description")}</p>
          </SectionCard>
          <RunnerMachine client={client} machines={machines} />
          <RunnerSandbox client={client} />
          <AllowDomains client={client} />
        </div>

        <div className="flex min-w-0 flex-col gap-4">
          <RunnerModel client={client} />
        </div>
      </div>
    </div>
  );
}

function RunnerModel({ client }: { client: ClientResponse }) {
  const t = useTranslations("ClientsPage.runner");
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();
  const models = client.models ?? [];

  const save = (model: string) => {
    setError(null);
    startTransition(async () => {
      const result = await setRunnerModelAction(client.id, model);
      setError(result.error);
    });
  };

  return (
    <SectionCard>
      <SectionCardHead icon={<Cpu />} title={t("model")} />
      <div className="space-y-2 px-[15px] py-3">
        {models.length === 0 ? (
          <p className="note">{t("modelsPending")}</p>
        ) : (
          <Select
            value={client.default_model ?? undefined}
            onValueChange={save}
            disabled={pending}
          >
            <SelectTrigger aria-label={t("model")}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {models.map((model) => (
                <SelectItem key={String(model.name)} value={String(model.name)}>
                  {String(model.name)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
        <p className="note">{t("modelHint")}</p>
        {error && <FormError>{error}</FormError>}
      </div>
    </SectionCard>
  );
}

function RunnerSandbox({ client }: { client: ClientResponse }) {
  const t = useTranslations("ClientsPage.runner");
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();
  const sandbox = client.sandbox ?? true;

  const save = (next: boolean) => {
    setError(null);
    startTransition(async () => {
      const result = await setRunnerSandboxAction(client.id, next);
      setError(result.error);
    });
  };

  return (
    <SectionCard>
      <SectionCardHead
        icon={<ShieldCheck />}
        title={t("sandbox")}
        action={
          <Switch
            checked={sandbox}
            onCheckedChange={save}
            disabled={pending}
            aria-label={t("sandbox")}
          />
        }
      />
      <div className="space-y-2 px-[15px] py-3">
        <p className="note">
          {!sandbox
            ? t("sandboxOff")
            : client.kind === "codex"
              ? t("sandboxOn")
              : t("sandboxAsks")}
        </p>
        {error && <FormError>{error}</FormError>}
      </div>
    </SectionCard>
  );
}

function AllowDomains({ client }: { client: ClientResponse }) {
  const t = useTranslations("ClientsPage.runner");
  const [state, formAction, pending] = useActionState(
    saveAllowDomainsAction.bind(null, client.id),
    { error: null }
  );

  return (
    <SectionCard>
      <SectionCardHead
        icon={<Globe />}
        title={t("domains")}
        count={(client.allow_domains ?? []).length}
      />
      <form action={formAction} className="space-y-2 px-[15px] py-3">
        <Textarea
          name="allow_domains"
          aria-label={t("domains")}
          rows={3}
          className="font-mono text-caption"
          placeholder="api.example.com"
          defaultValue={(client.allow_domains ?? []).join("\n")}
        />
        <p className="note">{t("domainsHint")}</p>
        {state.error && <FormError>{state.error}</FormError>}
        <Button type="submit" size="sm" variant="outline" disabled={pending}>
          {pending && <Loader2 className="animate-spin" />}
          {t("save")}
        </Button>
      </form>
    </SectionCard>
  );
}

const NO_MACHINE = "none";

/**
 * The workspace machine the client's turns run on, picked among the machines
 * that run its CLI. Someone who may not list machines sees only whether it is
 * bound.
 */
function RunnerMachine({
  client,
  machines,
}: {
  client: ClientResponse;
  machines: DataplaneResponse[] | null;
}) {
  const t = useTranslations("ClientsPage.runner.machine");
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();
  const bound = client.dataplane_id ?? null;
  const offered = (machines ?? []).filter(
    (machine) =>
      machine.id === bound ||
      ((machine.roles ?? []).includes("harness") &&
        (machine.harnesses ?? []).includes(client.kind))
  );

  const save = (value: string) => {
    setError(null);
    startTransition(async () => {
      const result = await setClientMachineAction(
        client.id,
        value === NO_MACHINE ? null : value
      );
      setError(result.error);
    });
  };

  return (
    <SectionCard>
      <SectionCardHead
        icon={<Server />}
        title={t("title")}
        action={pending ? <Loader2 className="size-4 animate-spin" /> : null}
      />
      <div className="space-y-2 px-[15px] py-3">
        {machines === null ? (
          <p className="note">{bound ? t("bound") : t("unbound")}</p>
        ) : (
          <Select
            value={bound ?? NO_MACHINE}
            onValueChange={save}
            disabled={pending}
          >
            <SelectTrigger aria-label={t("title")}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={NO_MACHINE}>{t("none")}</SelectItem>
              {offered.map((machine) => (
                <SelectItem key={machine.id} value={machine.id}>
                  {machine.connected
                    ? machine.name
                    : `${machine.name} · ${t("offline")}`}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
        <p className="note">
          {machines !== null && offered.length === 0
            ? t("noneOffered")
            : machines === null
              ? t("hidden")
              : t("description", {
                  flags:
                    client.kind === "codex"
                      ? "codex"
                      : `${client.kind} --allow-unsandboxed`,
                })}
        </p>
        {machines !== null && (
          <Link
            href="/infrastructure"
            className="inline-block text-caption text-link hover:underline"
          >
            {t("add")}
          </Link>
        )}
        {error && <FormError>{error}</FormError>}
      </div>
    </SectionCard>
  );
}

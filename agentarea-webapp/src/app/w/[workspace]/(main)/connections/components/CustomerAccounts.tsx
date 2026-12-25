"use client";

import { useOptimistic, useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { UserRoundCheck } from "lucide-react";
import type {
  ConnectionAccountListResponse,
  ConnectionAccountResponse,
} from "@/api/client/types.gen";
import FormError from "@/components/FormError";
import {
  SectionCard,
  SectionCardHead,
} from "@/components/Overview/OverviewCard";
import { Button } from "@/components/ui/button";
import { CopyableText } from "@/components/ui/copyable-text";
import { Input } from "@/components/ui/input";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { Switch } from "@/components/ui/switch";
import { apiErrorMessage, type ApiResultLike } from "@/lib/api-errors";
import {
  confirmConnectionAccountAction,
  createConnectLinkAction,
  deleteConnectionAccountAction,
  setConnectionAccountsAction,
} from "@/lib/server-actions";
import type { StatusKind } from "@/lib/status";

const ACCOUNT_STATUS: Record<ConnectionAccountResponse["status"], StatusKind> =
  {
    pending: "attention",
    active: "active",
    reauth_required: "failed",
  };

/**
 * Whose account an API connection works through: the workspace's own, or each
 * customer's of the app built on it. A customer connects theirs by a link, and
 * agents use it once someone here, or the app, confirms it.
 */
export function CustomerAccounts({
  connectionId,
  connected,
}: {
  connectionId: string;
  /** The customers' accounts; null while the connection uses its own. */
  connected: ConnectionAccountListResponse | null;
}) {
  const perCustomer = connected !== null;
  const accounts = connected?.items ?? [];
  const t = useTranslations("MCPServersPage.customers");
  const [error, setError] = useState<string | null>(null);
  const [saving, startSaving] = useTransition();
  const [on, setOn] = useOptimistic(perCustomer);

  const run = (call: () => Promise<ApiResultLike>) =>
    startSaving(async () => {
      const result = await call();
      setError(result?.error ? apiErrorMessage(result, t("saveFailed")) : null);
    });
  const change = (next: boolean) =>
    run(() => {
      setOn(next);
      return setConnectionAccountsAction(
        connectionId,
        next ? "end_user" : "workspace"
      );
    });

  return (
    <SectionCard>
      <SectionCardHead
        icon={<UserRoundCheck />}
        title={t("title")}
        count={perCustomer ? accounts.length : undefined}
        action={
          <label className="flex items-center gap-2 text-caption text-muted-foreground">
            {t("toggle")}
            <Switch
              size="xs"
              checked={on}
              onCheckedChange={change}
              disabled={saving}
            />
          </label>
        }
      />
      <div className="space-y-3 px-[15px] py-3">
        <p className="text-compact">{t(on ? "on" : "off")}</p>
        {error && <FormError>{error}</FormError>}
        {perCustomer && (
          <>
            {connected.connect_host && (
              <div className="space-y-2">
                <p className="text-compact">
                  {t("ownHost", { host: connected.connect_host })}
                </p>
                <CopyableText text={connected.redirect_uri} />
              </div>
            )}
            <ConnectLinkForm connectionId={connectionId} />
            {accounts.length > 0 && (
              <ul className="divide-y divide-border/60">
                {accounts.map((account) => (
                  <li
                    key={account.id}
                    className="flex flex-wrap items-center gap-3 py-2"
                  >
                    <StatusIndicator kind={ACCOUNT_STATUS[account.status]}>
                      {t(`status.${account.status}`)}
                    </StatusIndicator>
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-compact font-medium">
                        {account.label ?? t("unnamed")}
                      </p>
                      <p className="truncate text-caption text-muted-foreground">
                        {account.end_user_id}
                      </p>
                    </div>
                    {account.status === "pending" && (
                      <Button
                        size="xs"
                        disabled={saving}
                        onClick={() =>
                          run(() =>
                            confirmConnectionAccountAction(
                              connectionId,
                              account.id,
                              account.end_user_id
                            )
                          )
                        }
                      >
                        {t("confirm")}
                      </Button>
                    )}
                    <Button
                      size="xs"
                      variant="ghost"
                      className="text-muted-foreground"
                      disabled={saving}
                      onClick={() =>
                        run(() =>
                          deleteConnectionAccountAction(
                            connectionId,
                            account.id
                          )
                        )
                      }
                    >
                      {t("disconnect")}
                    </Button>
                  </li>
                ))}
              </ul>
            )}
          </>
        )}
      </div>
    </SectionCard>
  );
}

/** Makes a link for one customer, named as the app names them in its tasks. */
function ConnectLinkForm({ connectionId }: { connectionId: string }) {
  const t = useTranslations("MCPServersPage.customers");
  const [link, setLink] = useState<{ url?: string; error?: string }>({});
  const [creating, startCreating] = useTransition();
  const create = (form: FormData) => {
    const customer = String(form.get("customer") ?? "").trim();
    if (!customer) return;
    startCreating(async () => {
      const result = await createConnectLinkAction(connectionId, customer);
      setLink(
        result.data
          ? { url: result.data.url }
          : { error: apiErrorMessage(result, t("linkFailed")) }
      );
    });
  };
  return (
    <form action={create} className="space-y-2">
      <div className="flex gap-2">
        <Input
          name="customer"
          required
          maxLength={256}
          aria-label={t("customerId")}
          placeholder={t("customerId")}
        />
        <Button type="submit" variant="outline" isLoading={creating}>
          {t("createLink")}
        </Button>
      </div>
      {link.error && <FormError>{link.error}</FormError>}
      {link.url && <CopyableText text={link.url} />}
    </form>
  );
}

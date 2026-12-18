"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { RotateCcw } from "lucide-react";
import type { FolderLinkSet } from "@/api/client";
import FormError from "@/components/FormError";
import Panel from "@/components/Panel";
import { Button } from "@/components/ui/button";
import { CopyableText } from "@/components/ui/copyable-text";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import type { FolderLink } from "@/lib/api";
import { formatApiError } from "@/lib/api-errors";
import { revokeFolderLinkAction, setFolderLinkAction } from "../actions";

const ROLES = ["viewer", "editor"] as const;
const APP_CHOICES = ["none", "apps.viewer", "apps.operator"] as const;
type AppChoice = (typeof APP_CHOICES)[number];

const DEFAULTS: FolderLinkSet = { role: "viewer", app_role: "apps.viewer" };

function settingsOf(link: FolderLink): FolderLinkSet {
  return {
    role: link.role,
    app_role: (link.app_role ?? null) as FolderLinkSet["app_role"],
    email_domain: link.email_domain ?? null,
  };
}

/** The folder's link: one address to hand out, which joins whoever signs in through it. */
export default function FolderLinkPanel({
  projectId,
  link,
}: {
  projectId: string;
  link: FolderLink | null;
}) {
  const t = useTranslations("FolderLink");
  const [pending, startTransition] = useTransition();
  const [error, setError] = useState<string | null>(null);
  const [domain, setDomain] = useState(link?.email_domain ?? "");

  const run = (action: () => Promise<{ error?: string }>) => {
    setError(null);
    startTransition(async () => {
      try {
        const res = await action();
        if (res.error) setError(res.error);
      } catch (err) {
        console.error("Failed to change the folder link", err);
        setError(`${t("saveFailed")}: ${formatApiError(err)}`);
      }
    });
  };

  const save = (change: Partial<FolderLinkSet>) => {
    const base = link ? settingsOf(link) : DEFAULTS;
    run(() => setFolderLinkAction(projectId, { ...base, ...change }));
  };

  const toggle = (on: boolean) =>
    on ? save({}) : run(() => revokeFolderLinkAction(projectId));

  return (
    <Panel title={t("title")}>
      <div className="space-y-3 px-4 py-3">
        <div className="flex items-start justify-between gap-3">
          <p className="note">{link ? t("onHint") : t("offHint")}</p>
          <Switch
            checked={link !== null}
            onCheckedChange={toggle}
            disabled={pending}
            aria-label={t("toggle")}
          />
        </div>
        {link && (
          <>
            <CopyableText text={link.mcp_url} />
            <div className="flex flex-wrap items-end gap-3">
              <label className="flex flex-col gap-1">
                <span className="text-caption text-muted-foreground">
                  {t("files")}
                </span>
                <Select
                  value={link.role}
                  onValueChange={(role) =>
                    save({ role: role as FolderLinkSet["role"] })
                  }
                  disabled={pending}
                >
                  <SelectTrigger className="h-8 w-[160px] text-control">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {ROLES.map((role) => (
                      <SelectItem
                        key={role}
                        value={role}
                        className="text-compact"
                      >
                        {t(`role.${role}`)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </label>
              <label className="flex flex-col gap-1">
                <span className="text-caption text-muted-foreground">
                  {t("apps")}
                </span>
                <Select
                  value={link.app_role ?? "none"}
                  onValueChange={(choice) =>
                    save({
                      app_role:
                        (choice as AppChoice) === "none"
                          ? null
                          : (choice as FolderLinkSet["app_role"]),
                    })
                  }
                  disabled={pending}
                >
                  <SelectTrigger className="h-8 w-[160px] text-control">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {APP_CHOICES.map((choice) => (
                      <SelectItem
                        key={choice}
                        value={choice}
                        className="text-compact"
                      >
                        {t(`appRole.${choice}`)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </label>
              <label className="flex flex-col gap-1">
                <span className="text-caption text-muted-foreground">
                  {t("domain")}
                </span>
                <Input
                  value={domain}
                  onChange={(event) => setDomain(event.target.value)}
                  onBlur={() => {
                    if (domain.trim() !== (link.email_domain ?? "")) {
                      save({ email_domain: domain.trim() || null });
                    }
                  }}
                  placeholder={t("domainPlaceholder")}
                  disabled={pending}
                  className="h-8 w-[200px] text-compact"
                />
              </label>
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={pending}
                onClick={() => save({ reset: true })}
              >
                <RotateCcw className="h-3.5 w-3.5" />
                {t("reset")}
              </Button>
            </div>
          </>
        )}
        {error && <FormError>{error}</FormError>}
      </div>
    </Panel>
  );
}

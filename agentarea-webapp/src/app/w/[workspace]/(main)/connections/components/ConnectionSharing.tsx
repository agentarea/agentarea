"use client";

import { useOptimistic, useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { Eye, Lock, Users } from "lucide-react";
import FormError from "@/components/FormError";
import { PersonAvatar } from "@/components/PersonAvatar";
import {
  SectionCard,
  SectionCardHead,
} from "@/components/Overview/OverviewCard";
import { Badge } from "@/components/ui/badge";
import { Switch } from "@/components/ui/switch";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { apiErrorMessage, type ApiResultLike } from "@/lib/api-errors";

/** Marks a connection only its creator, and agents it was lent to, may use. */
export function PersonalBadge({ iconOnly = false }: { iconOnly?: boolean }) {
  const t = useTranslations("MCPServersPage.sharing");
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        {iconOnly ? (
          <span
            aria-label={t("personal")}
            className="inline-flex shrink-0 text-muted-foreground"
          >
            <Lock className="h-3 w-3" aria-hidden />
          </span>
        ) : (
          <Badge
            size="sm"
            variant="secondary"
            className="h-5 shrink-0 gap-1 px-1.5 font-normal"
          >
            <Lock className="h-3 w-3" aria-hidden />
            {t("personal")}
          </Badge>
        )}
      </TooltipTrigger>
      <TooltipContent side="top">{t("personalHint")}</TooltipContent>
    </Tooltip>
  );
}

/**
 * Marks a connection the caller may read but not change: one the platform
 * provides, or one nobody granted them edit on.
 */
export function ReadOnlyBadge({ platform }: { platform: boolean }) {
  const t = useTranslations("MCPServersPage.readOnly");
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Badge
          size="sm"
          variant="secondary"
          className="h-5 shrink-0 gap-1 px-1.5 font-normal"
        >
          <Eye className="h-3 w-3" aria-hidden />
          {platform ? t("platformBadge") : t("title")}
        </Badge>
      </TooltipTrigger>
      <TooltipContent side="top">
        {platform ? t("platformDescription") : t("description")}
      </TooltipContent>
    </Tooltip>
  );
}

/** A member of the workspace, and whether they may use the connection. */
export interface ConnectionPerson {
  id: string;
  name: string;
  email: string | null;
  lent: boolean;
}

function PersonRow({
  person,
  onLend,
}: {
  person: ConnectionPerson;
  onLend: (userId: string, lent: boolean) => Promise<ApiResultLike>;
}) {
  const t = useTranslations("MCPServersPage.sharing");
  const [error, setError] = useState<string | null>(null);
  const [saving, startSaving] = useTransition();
  const [lent, setLent] = useOptimistic(person.lent);

  const change = (next: boolean) =>
    startSaving(async () => {
      setLent(next);
      const result = await onLend(person.id, next);
      setError(result?.error ? apiErrorMessage(result, t("saveFailed")) : null);
    });

  return (
    <li className="space-y-2 px-[15px] py-2.5">
      <div className="flex items-center justify-between gap-3">
        <span className="flex min-w-0 items-center gap-2.5">
          <PersonAvatar id={person.id} name={person.name} size={28} />
          <span className="flex min-w-0 flex-col">
            <span className="truncate text-compact">{person.name}</span>
            {person.email && person.email !== person.name && (
              <span className="truncate text-caption text-muted-foreground">
                {person.email}
              </span>
            )}
          </span>
        </span>
        <Switch
          size="xs"
          checked={lent}
          onCheckedChange={change}
          disabled={saving}
          aria-label={t("giveTo", { name: person.name })}
        />
      </div>
      {error && <FormError>{error}</FormError>}
    </li>
  );
}

/**
 * Who may call through a connection. Its creator shares it with the workspace
 * or takes it back with the switch in the card head, and gives a personal one
 * to members one by one; anyone else only reads it.
 */
export function ConnectionSharingSection({
  personal,
  isOwner,
  people,
  onShare,
  onLend,
}: {
  personal: boolean;
  isOwner: boolean;
  /** The other members; empty when the viewer may not choose among them. */
  people: ConnectionPerson[];
  onLend: (userId: string, lent: boolean) => Promise<ApiResultLike>;
  onShare: (shared: boolean) => Promise<ApiResultLike>;
}) {
  const t = useTranslations("MCPServersPage.sharing");
  const [error, setError] = useState<string | null>(null);
  const [saving, startSaving] = useTransition();
  const [shared, setShared] = useOptimistic(!personal);

  const change = (next: boolean) =>
    startSaving(async () => {
      setShared(next);
      const result = await onShare(next);
      setError(result?.error ? apiErrorMessage(result, t("saveFailed")) : null);
    });

  const choosing = !shared && isOwner && people.length > 0;

  return (
    <SectionCard>
      <SectionCardHead
        icon={shared ? <Users /> : <Lock />}
        title={t("title")}
        action={
          isOwner ? (
            <label className="flex items-center gap-2 text-caption text-muted-foreground">
              {t("share")}
              <Switch
                size="xs"
                checked={shared}
                onCheckedChange={change}
                disabled={saving}
              />
            </label>
          ) : undefined
        }
      />
      <div className="space-y-2 px-[15px] py-3">
        <p className="text-compact">
          {shared
            ? t("shared")
            : isOwner
              ? t(choosing ? "personalPeople" : "personalOwn")
              : t("personalOther")}
        </p>
        {!shared && !isOwner && <p className="note">{t("ownerOnly")}</p>}
        {error && <FormError>{error}</FormError>}
      </div>
      {choosing && (
        <ul className="max-h-[420px] divide-y divide-border overflow-y-auto border-t border-border">
          {people.map((person) => (
            <PersonRow key={person.id} person={person} onLend={onLend} />
          ))}
        </ul>
      )}
    </SectionCard>
  );
}

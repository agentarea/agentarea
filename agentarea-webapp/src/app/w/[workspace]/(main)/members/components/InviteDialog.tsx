"use client";

import { useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import {
  Clock,
  Link2,
  Loader2,
  Mail,
  Plus,
  ShieldCheck,
  UserPlus,
  X,
} from "lucide-react";
import { ChoiceTile } from "@/components/ChoiceTile";
import FormLabel from "@/components/FormLabel/FormLabel";
import {
  OneTimeSecretField,
  SuccessModalContent,
  SuccessModalDetail,
} from "@/components/SuccessModal";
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
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import type { WorkspaceInvitationCreated } from "@/lib/api";
import { formatDate } from "@/utils/dateUtils";
import { createInvitationAction } from "../actions";

export type FolderOption = { id: string; name: string };

type GrantRole = "viewer" | "editor";
type GrantRow = { key: number; projectId: string; role: GrantRole };
type Scope = { whole: boolean; grants: GrantRow[]; nextKey: number };

const GRANT_ROLES: GrantRole[] = ["viewer", "editor"];

interface InviteDialogProps {
  /** The folders a person with selected access can be given. */
  folders: FolderOption[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Called once an invitation has been created (e.g. to switch to the list). */
  onCreated?: () => void;
}

const EXPIRY_OPTIONS = ["7", "14", "30"] as const;
const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

/** Header "Invite people" button — opens {@link InviteDialog}. */
export function InviteButton({
  onClick,
  disabled,
}: {
  onClick: () => void;
  disabled?: boolean;
}) {
  const t = useTranslations("MembersPage");
  return (
    <Button
      size="xs"
      className="shrink-0"
      onClick={onClick}
      disabled={disabled}
    >
      <UserPlus />
      {t("invitePeople")}
    </Button>
  );
}

export function InviteDialog({
  folders,
  open,
  onOpenChange,
  onCreated,
}: InviteDialogProps) {
  const t = useTranslations("MembersPage");
  const locale = useLocale();
  const router = useWorkspaceRouter();
  const [isPending, startTransition] = useTransition();

  const [email, setEmail] = useState("");
  const [expiresInDays, setExpiresInDays] = useState<string>("7");
  const [scope, setScope] = useState<Scope>({
    whole: true,
    grants: [],
    nextKey: 1,
  });
  const [error, setError] = useState<string | null>(null);
  const [created, setCreated] = useState<{
    link: string;
    invitation: WorkspaceInvitationCreated;
  } | null>(null);
  const [hasCopied, setHasCopied] = useState(false);
  const [closeWarning, setCloseWarning] = useState(false);

  const handleOpenChange = (next: boolean) => {
    if (!next && created && !hasCopied) {
      setCloseWarning(true);
      return;
    }
    onOpenChange(next);
  };

  const chooseWhole = (whole: boolean) =>
    setScope((prev) => ({
      ...prev,
      whole,
      grants:
        !whole && prev.grants.length === 0
          ? [{ key: prev.nextKey, projectId: "", role: "viewer" }]
          : prev.grants,
      nextKey:
        !whole && prev.grants.length === 0 ? prev.nextKey + 1 : prev.nextKey,
    }));
  const addGrant = () =>
    setScope((prev) => ({
      ...prev,
      grants: [
        ...prev.grants,
        { key: prev.nextKey, projectId: "", role: "viewer" },
      ],
      nextKey: prev.nextKey + 1,
    }));
  const changeGrant = (key: number, change: Partial<GrantRow>) =>
    setScope((prev) => ({
      ...prev,
      grants: prev.grants.map((row) =>
        row.key === key ? { ...row, ...change } : row
      ),
    }));
  const removeGrant = (key: number) =>
    setScope((prev) => ({
      ...prev,
      grants: prev.grants.filter((row) => row.key !== key),
    }));

  const handleCreate = () => {
    const recipient = email.trim();
    if (recipient && !EMAIL_PATTERN.test(recipient)) {
      setError(t("emailInvalid"));
      return;
    }
    const chosen = scope.grants.filter((row) => row.projectId);
    if (!scope.whole && chosen.length === 0) {
      setError(t("foldersRequired"));
      return;
    }
    setError(null);
    startTransition(async () => {
      const res = await createInvitationAction({
        email: recipient || undefined,
        expiresInDays: Number(expiresInDays),
        wholeWorkspace: scope.whole,
        grants: chosen.map(({ projectId, role }) => ({ projectId, role })),
      });
      if (res.error || !res.data) {
        setError(res.error || t("createFailed"));
        return;
      }
      const token = res.data.token;
      const link = token
        ? `${window.location.origin}/invite?token=${encodeURIComponent(token)}`
        : "";
      setCreated({ link, invitation: res.data });
      router.refresh();
      onCreated?.();
    });
  };

  if (created) {
    const { invitation } = created;
    return (
      <Dialog open={open} onOpenChange={handleOpenChange}>
        <SuccessModalContent
          title={t("inviteLinkCreatedTitle")}
          description={
            invitation.email
              ? t("inviteLinkOnlyEmail", { email: invitation.email })
              : t("inviteLinkAnyone")
          }
          doneLabel={t("done")}
          onDone={() => onOpenChange(false)}
        >
          {invitation.email_delivery === "sent" && invitation.email && (
            <p className="text-caption text-muted-foreground">
              {t("emailSent", { email: invitation.email })}
            </p>
          )}
          {(invitation.email_delivery === "not_configured" ||
            invitation.email_delivery === "failed") && (
            <p className="text-caption text-status-danger" role="alert">
              {invitation.email_delivery === "not_configured"
                ? t("emailNotConfigured")
                : t("emailFailed")}
            </p>
          )}
          <OneTimeSecretField
            label={t("invitationLinkLabel")}
            icon={Link2}
            value={created.link}
            warning={t("shownOnce")}
            onCopied={() => {
              setHasCopied(true);
              setCloseWarning(false);
            }}
          />
          {closeWarning && (
            <p className="text-caption text-status-danger" role="alert">
              {t("closeWarning")}
            </p>
          )}
          <SuccessModalDetail label={t("expiresLabel")} icon={Clock}>
            {formatDate(invitation.expires_at, locale)}
          </SuccessModalDetail>
        </SuccessModalContent>
      </Dialog>
    );
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <BlueprintDialogContent
        title={t("inviteDialogTitle")}
        description={t("inviteDialogDescription")}
        note={t("joinsAsMember")}
        actions={
          <Button size="sm" onClick={handleCreate} disabled={isPending}>
            {isPending && <Loader2 className="animate-spin" />}
            {t("createInvite")}
          </Button>
        }
      >
        <BlueprintFields>
          <div className="space-y-2">
            <FormLabel htmlFor="invite-email" icon={Mail} optional>
              {t("emailLabel")}
            </FormLabel>
            <Input
              id="invite-email"
              type="email"
              autoComplete="off"
              placeholder={t("emailPlaceholder")}
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
            <p className="note">{t("emailHint")}</p>
          </div>
          <div className="space-y-2">
            <FormLabel icon={ShieldCheck}>{t("inviteAccessLabel")}</FormLabel>
            <div className="grid gap-2 sm:grid-cols-2">
              <ChoiceTile
                title={t("scopeWhole")}
                description={t("inviteAccessWholeHint")}
                selected={scope.whole}
                onClick={() => chooseWhole(true)}
              />
              <ChoiceTile
                title={t("scopeSelected")}
                description={t("inviteAccessSelectedHint")}
                selected={!scope.whole}
                onClick={() => chooseWhole(false)}
              />
            </div>
          </div>
          {!scope.whole && (
            <div className="space-y-2">
              <FormLabel>{t("inviteFoldersLabel")}</FormLabel>
              {folders.length === 0 ? (
                <p className="note">{t("inviteNoFolders")}</p>
              ) : (
                <div className="space-y-2">
                  {scope.grants.map((row) => (
                    <div key={row.key} className="flex items-center gap-2">
                      <Select
                        value={row.projectId}
                        onValueChange={(projectId) =>
                          changeGrant(row.key, { projectId })
                        }
                      >
                        <SelectTrigger
                          className="min-w-0 flex-1 text-compact"
                          aria-label={t("inviteFoldersLabel")}
                        >
                          <SelectValue
                            placeholder={t("inviteFolderPlaceholder")}
                          />
                        </SelectTrigger>
                        <SelectContent>
                          {folders.map((folder) => (
                            <SelectItem
                              key={folder.id}
                              value={folder.id}
                              disabled={scope.grants.some(
                                (other) =>
                                  other.key !== row.key &&
                                  other.projectId === folder.id
                              )}
                              className="text-compact"
                            >
                              {folder.name}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                      <Select
                        value={row.role}
                        onValueChange={(role) =>
                          changeGrant(row.key, { role: role as GrantRole })
                        }
                      >
                        <SelectTrigger
                          className="w-[130px] shrink-0 text-compact"
                          aria-label={t("inviteRoleLabel")}
                        >
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          {GRANT_ROLES.map((role) => (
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
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        className="h-8 w-8 shrink-0 text-muted-foreground"
                        aria-label={t("inviteRemoveFolder")}
                        onClick={() => removeGrant(row.key)}
                        disabled={scope.grants.length === 1}
                      >
                        <X />
                      </Button>
                    </div>
                  ))}
                  <Button
                    type="button"
                    variant="ghost"
                    size="xs"
                    className="text-muted-foreground"
                    onClick={addGrant}
                    disabled={scope.grants.length >= folders.length}
                  >
                    <Plus />
                    {t("inviteAddFolder")}
                  </Button>
                </div>
              )}
            </div>
          )}
          <div className="space-y-2">
            <FormLabel htmlFor="invite-expiry" icon={Clock}>
              {t("expiryLabel")}
            </FormLabel>
            <Select value={expiresInDays} onValueChange={setExpiresInDays}>
              <SelectTrigger id="invite-expiry" className="text-control">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {EXPIRY_OPTIONS.map((days) => (
                  <SelectItem key={days} value={days} className="text-compact">
                    {t(`expiry${days}`)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          {error && (
            <p className="form-error" role="alert">
              {error}
            </p>
          )}
        </BlueprintFields>
      </BlueprintDialogContent>
    </Dialog>
  );
}

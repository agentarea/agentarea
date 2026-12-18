"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { LogOut, Trash2 } from "lucide-react";
import BaseModal from "@/components/BaseModal";
import { TableRowAction } from "@/components/Table/TableRowAction";
import { Button } from "@/components/ui/button";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import type { MemberRemovalWork, MemberWork } from "@/lib/api";
import { formatApiError } from "@/lib/api-errors";
import { removeMemberAction } from "../actions";
import {
  getMemberAccess,
  getMemberLabel,
  isAnonymousMember,
  shortId,
  type CurrentUser,
  type DisplayMember,
} from "./membersShared";

const WORK_CHOICES: MemberRemovalWork[] = ["keep", "stop"];

/**
 * Leave (yourself) or Remove (someone else, by the owner) behind a confirm
 * dialog. The dialog lists what the member set up here and asks whether it
 * keeps running or stops; nothing is picked for them. Renders nothing when the
 * viewer may do neither.
 *
 * `placement="row"` is the hover-revealed table action and refreshes the list;
 * `placement="header"` sits on the member's own page and goes back to the list.
 */
export function MemberRemoveButton({
  member,
  currentUser,
  ownerUserId,
  workspaceName,
  placement,
  work,
  onRemovalPending,
}: {
  member: DisplayMember;
  currentUser: CurrentUser;
  ownerUserId: string | null;
  workspaceName: string;
  placement: "row" | "header";
  /** What the member owns here; null when it could not be loaded. */
  work: MemberWork | null;
  onRemovalPending?: (pending: { userId: string; label: string }) => void;
}) {
  const t = useTranslations("MembersPage");
  const router = useWorkspaceRouter();
  const [, startTransition] = useTransition();
  const [error, setError] = useState<string | null>(null);
  const [choice, setChoice] = useState<MemberRemovalWork | null>(null);

  const access = getMemberAccess(member, ownerUserId);
  const isSelf = member.user_id === currentUser.id;
  const label = isAnonymousMember(member, currentUser)
    ? shortId(member.user_id)
    : getMemberLabel(member, currentUser);
  const canLeave = isSelf && access !== "owner";
  const canRemove =
    !isSelf &&
    ownerUserId !== null &&
    ownerUserId === currentUser.id &&
    access !== "owner";
  if (!canLeave && !canRemove) return null;

  const remove = async () => {
    if (!choice) return false;
    setError(null);
    let res: Awaited<ReturnType<typeof removeMemberAction>>;
    try {
      res = await removeMemberAction(member.user_id, choice);
    } catch (err) {
      console.error("Failed to remove member", err);
      setError(
        `${isSelf ? t("leaveFailed") : t("removeFailed")}: ${formatApiError(err)}`
      );
      return;
    }
    if (res.error) {
      setError(res.error);
      return;
    }
    if (isSelf) {
      router.push("/");
      return;
    }
    // The row disappears on refresh; the table keeps the notice.
    if (res.pending) onRemovalPending?.({ userId: member.user_id, label });
    if (placement === "header") {
      router.push("/members");
    } else {
      startTransition(() => router.refresh());
    }
  };

  const text = isSelf ? t("leave") : t("remove");
  const icon = isSelf ? <LogOut /> : <Trash2 />;
  const description = isSelf
    ? t("leaveText", { workspace: workspaceName })
    : t("removeMemberText", { member: label, workspace: workspaceName });

  return (
    // A table row navigates on click, and the dialog's events bubble through
    // its portal to the row; neither should open the member's page.
    <span
      className="inline-flex items-center gap-2"
      onClick={(event) => event.stopPropagation()}
    >
      {error && (
        <span className="form-error max-w-xs text-left" role="alert">
          {error}
        </span>
      )}
      <BaseModal
        type="delete"
        title={isSelf ? t("leaveWorkspace") : t("removeMemberTitle")}
        description={description}
        body={
          <MemberWorkChoice
            work={work}
            isSelf={isSelf}
            choice={choice}
            onChoice={setChoice}
          />
        }
        confirmLabel={text}
        confirmDisabled={choice === null}
        onConfirm={remove}
        onOpenChange={(open) => {
          if (!open) setChoice(null);
        }}
      >
        {placement === "row" ? (
          <TableRowAction variant="destructiveOutline" icon={icon}>
            {text}
          </TableRowAction>
        ) : (
          <Button variant="destructiveOutline" size="xs" className="gap-2">
            {icon}
            {text}
          </Button>
        )}
      </BaseModal>
    </span>
  );
}

function MemberWorkChoice({
  work,
  isSelf,
  choice,
  onChoice,
}: {
  work: MemberWork | null;
  isSelf: boolean;
  choice: MemberRemovalWork | null;
  onChoice: (choice: MemberRemovalWork) => void;
}) {
  const t = useTranslations("MembersPage");
  const owned = work
    ? (
        [
          ["workTriggers", work.triggers],
          ["workSources", work.stream_sources],
          ["workConnections", work.lent_connections],
          ["workRuns", work.runs],
        ] as const
      )
        .filter(([, count]) => count > 0)
        .map(([key, count]) => t(key, { count }))
    : [];

  return (
    <div className="flex flex-col gap-3 text-body">
      {work === null ? (
        <p className="text-muted-foreground">{t("workUnavailable")}</p>
      ) : owned.length === 0 ? (
        <p className="text-muted-foreground">
          {isSelf ? t("workNothingSelf") : t("workNothing")}
        </p>
      ) : (
        <div className="flex flex-col gap-1">
          <p className="font-medium text-foreground">
            {isSelf ? t("workTitleSelf") : t("workTitle")}
          </p>
          <ul className="list-disc pl-5 text-muted-foreground">
            {owned.map((line) => (
              <li key={line}>{line}</li>
            ))}
          </ul>
        </div>
      )}
      <fieldset className="flex flex-col gap-2">
        <legend className="sr-only">{t("workChoice")}</legend>
        {WORK_CHOICES.map((value) => (
          <label
            key={value}
            className="flex cursor-pointer items-start gap-2 rounded-md border border-border p-3 has-[:checked]:border-foreground"
          >
            <input
              type="radio"
              name="member-work"
              className="mt-0.5"
              checked={choice === value}
              onChange={() => onChoice(value)}
            />
            <span className="flex flex-col gap-0.5">
              <span className="font-medium text-foreground">
                {value === "keep" ? t("workKeep") : t("workStop")}
              </span>
              <span className="text-caption text-muted-foreground">
                {value === "keep" ? t("workKeepHint") : t("workStopHint")}
              </span>
            </span>
          </label>
        ))}
      </fieldset>
    </div>
  );
}

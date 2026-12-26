"use client";

import { useTranslations } from "next-intl";
import EmptyState from "@/components/EmptyState";
import AdminOnlyScene from "@/components/illustrations/AdminOnlyScene";

export type AdminOnlyArea =
  | "policies"
  | "policyEditor"
  | "auditLog"
  | "networkPeopleAccess"
  | "machines"
  | "providerConfigs"
  | "wallet";

/** Replaces a page or section the viewer may not open without a workspace admin. */
export default function AdminOnlyState({ what }: { what: AdminOnlyArea }) {
  const t = useTranslations("AdminOnly");

  return (
    <EmptyState
      title={t(`areas.${what}.title`)}
      description={t(`areas.${what}.description`)}
      // Also stands in for sections and tabs, so a picture that fits either.
      visual={<AdminOnlyScene />}
      visualSize="md"
      hints={[{ text: t("membersLink"), href: "/members" }]}
    />
  );
}

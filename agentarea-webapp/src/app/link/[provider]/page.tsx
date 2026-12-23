import type { ReactNode } from "react";
import { getTranslations } from "next-intl/server";
import { notFound, redirect } from "next/navigation";
import { AuthLayout } from "@/components/auth/auth-layout";
import {
  FocusCard,
  FocusDetail,
  FocusHeader,
  FocusStep,
} from "@/components/FocusCard";
import { MessengerTile } from "@/components/MessengerTile";
import { previewLinkOffer } from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import { displayName, type NameTraits } from "@/lib/display-name";
import { getServerSession } from "@/lib/ory";
import {
  isMessenger,
  MESSENGERS,
  messengerAccountLabel,
  type Messenger,
} from "@/lib/messenger-account";
import { getPersonalWorkspacePath } from "@/lib/workspace-context";
import LinkConfirm from "./LinkConfirm";

/**
 * Where a bot sends someone it does not recognise. Its link carries a code
 * that names their messenger account, so the signed-in person confirms once
 * here and the account is theirs. A Telegram link without a code (an older bot
 * reply) lands in the personal workspace's settings, which link through the bot.
 */
export default async function LinkPage({
  params,
  searchParams,
}: {
  params: Promise<{ provider: string }>;
  searchParams: Promise<{ bot?: string; code?: string }>;
}) {
  const { provider } = await params;
  if (!isMessenger(provider)) notFound();
  const messenger = MESSENGERS[provider];
  const { bot, code } = await searchParams;
  if (!code) {
    const query =
      provider === "telegram" && bot
        ? `?link_telegram=${encodeURIComponent(bot)}`
        : "";
    redirect(await getPersonalWorkspacePath(`/settings${query}#messengers`));
  }

  const t = await getTranslations("LinkMessenger");
  const [offer, session, settingsHref] = await Promise.all([
    previewLinkOffer(provider, code),
    getServerSession(),
    getPersonalWorkspacePath("/settings#messengers"),
  ]);
  const botLabel = offer.data?.bot ? `@${offer.data.bot}` : t("theBot");

  if (!offer.data) {
    return (
      <LinkCard
        provider={provider}
        title={t("titleUnknown", { messenger })}
        subtitle={t("subtitleUnknown")}
      >
        {offer.status === 404 ? (
          <FocusStep
            kind="off"
            title={t("goneTitle")}
            detail={t("goneDetail", { bot: botLabel, messenger })}
          />
        ) : offer.status === 403 ? (
          <FocusStep
            kind="attention"
            title={t("foreignTitle")}
            detail={t("foreignDetail", { messenger })}
          />
        ) : (
          <FocusStep
            kind="failed"
            title={t("failed")}
            detail={apiErrorMessage(offer, t("failed"))}
          />
        )}
      </LinkCard>
    );
  }

  const account = messengerAccountLabel(offer.data);
  const traits = session?.identity?.traits as NameTraits | undefined;
  const you = traits?.email || displayName(traits);

  return (
    <LinkCard
      provider={provider}
      title={t("title", { account, messenger })}
      subtitle={you ? t("subtitle", { you }) : t("subtitleUnknown")}
    >
      {offer.data.linked_to === "you" ? (
        <FocusStep
          kind="done"
          title={t("alreadyYoursTitle")}
          detail={t("linkedDetail", { bot: botLabel, messenger })}
        />
      ) : offer.data.linked_to === "another_account" ? (
        <FocusStep
          kind="attention"
          title={t("takenTitle")}
          detail={t("takenDetail", { messenger })}
        />
      ) : (
        <>
          <dl className="space-y-3 text-body">
            <FocusDetail label={t("bot")}>{botLabel}</FocusDetail>
            <FocusDetail label={t("workspace")}>
              {offer.data.workspace_name}
            </FocusDetail>
          </dl>
          <FocusStep
            kind="attention"
            title={t("warningTitle", { messenger })}
            detail={t("warningDetail", { account, messenger })}
          />
          <LinkConfirm
            provider={provider}
            messenger={messenger}
            code={code}
            bot={offer.data.bot ? botLabel : ""}
            settingsHref={settingsHref}
          />
        </>
      )}
    </LinkCard>
  );
}

function LinkCard({
  provider,
  title,
  subtitle,
  children,
}: {
  provider: Messenger;
  title: string;
  subtitle: string;
  children: ReactNode;
}) {
  return (
    <AuthLayout>
      <FocusCard>
        <FocusHeader
          mark={<MessengerTile provider={provider} size={48} />}
          title={title}
          subtitle={subtitle}
        />
        {children}
      </FocusCard>
    </AuthLayout>
  );
}

"use client";

import { useActionState } from "react";
import { useTranslations } from "next-intl";
import { FocusStep } from "@/components/FocusCard";
import FormError from "@/components/FormError";
import { Button } from "@/components/ui/button";
import { acceptLinkAction, type LinkState } from "./actions";

/** The one confirmation that links the offered messenger account, and what came of it. */
export default function LinkConfirm({
  provider,
  messenger,
  code,
  bot,
  settingsHref,
}: {
  provider: string;
  /** The messenger's name, as the copy says it. */
  messenger: string;
  code: string;
  /** The bot's @handle, to name where to write next; "" when unknown. */
  bot: string;
  settingsHref: string;
}) {
  const t = useTranslations("LinkMessenger");
  const [state, formAction, pending] = useActionState<LinkState, FormData>(
    acceptLinkAction,
    { status: "idle" }
  );
  const botName = bot || t("theBot");

  switch (state.status) {
    case "linked":
      return (
        <FocusStep
          kind="done"
          title={t("linkedTitle")}
          detail={t("linkedDetail", { bot: botName, messenger })}
        >
          <Button asChild variant="outline">
            <a href={settingsHref}>{t("openSettings")}</a>
          </Button>
        </FocusStep>
      );
    case "gone":
      return (
        <FocusStep
          kind="off"
          title={t("goneTitle")}
          detail={t("goneDetail", { bot: botName, messenger })}
        />
      );
    case "taken":
      return (
        <FocusStep
          kind="attention"
          title={t("takenTitle")}
          detail={t("takenDetail", { messenger })}
        />
      );
    case "foreign":
      return (
        <FocusStep
          kind="attention"
          title={t("foreignTitle")}
          detail={t("foreignDetail", { messenger })}
        />
      );
  }

  return (
    <form action={formAction} className="flex flex-col gap-3">
      <input type="hidden" name="provider" value={provider} />
      <input type="hidden" name="code" value={code} />
      {state.status === "failed" && <FormError>{state.message}</FormError>}
      <Button type="submit" isLoading={pending} className="w-full">
        {t("confirm", { messenger })}
      </Button>
    </form>
  );
}

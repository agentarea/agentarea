"use client";

import { useActionState } from "react";
import { useTranslations } from "next-intl";
import FormError from "@/components/FormError";
import { Button } from "@/components/ui/button";
import { startConnectAction, type StartState } from "../actions";

/** The page's one button: off to the service to sign in. */
export default function StartConnect({
  token,
  service,
}: {
  token: string;
  service: string;
}) {
  const t = useTranslations("CustomerConnect");
  const [state, formAction, pending] = useActionState<StartState, FormData>(
    startConnectAction,
    { status: "idle" }
  );
  return (
    <form action={formAction} className="flex flex-col gap-3">
      <input type="hidden" name="token" value={token} />
      {state.status !== "idle" && (
        <FormError>
          {t(state.status === "gone" ? "goneDetail" : "failedDetail")}
        </FormError>
      )}
      <Button type="submit" isLoading={pending} className="w-full">
        {t("connect", { service })}
      </Button>
    </form>
  );
}

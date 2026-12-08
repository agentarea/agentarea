"use server";

import { getTranslations } from "next-intl/server";
import { zLinkOfferRequest } from "@/api/client/zod.gen";
import { acceptLinkOffer } from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";

export type LinkState =
  | { status: "idle" }
  | { status: "linked" }
  | { status: "gone" }
  | { status: "taken" }
  | { status: "foreign" }
  | { status: "failed"; message: string };

/** Link the messenger account the bot offered the code to, the person having confirmed it. */
export async function acceptLinkAction(
  _previous: LinkState,
  form: FormData
): Promise<LinkState> {
  const parsed = zLinkOfferRequest.safeParse({
    code: form.get("code"),
  });
  const provider = form.get("provider");
  if (!parsed.success || typeof provider !== "string") {
    return { status: "gone" };
  }
  const result = await acceptLinkOffer(provider, parsed.data.code);
  if (!result.error) return { status: "linked" };
  if (result.status === 404) return { status: "gone" };
  if (result.status === 409) return { status: "taken" };
  if (result.status === 403) return { status: "foreign" };
  console.error(`[link/${provider}] accept refused:`, result.error);
  const t = await getTranslations("LinkMessenger");
  return { status: "failed", message: apiErrorMessage(result, t("failed")) };
}

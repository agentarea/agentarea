import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { FocusStep } from "@/components/FocusCard";
import { finishConnect } from "@/lib/api";
import { ConnectCard, connectMetadata } from "../ConnectCard";
import { CONNECT_COOKIE } from "../cookie";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations("CustomerConnect");
  return connectMetadata(t("titleUnknown"));
}

/**
 * Where the service sends the customer back. The sign-in is finished here, in
 * the browser that started it, and goes on to the app when it named an address.
 */
export default async function ConnectFinishPage({
  searchParams,
}: {
  searchParams: Promise<{ token?: string; link?: string; error?: string }>;
}) {
  const { token, link, error } = await searchParams;
  if (error && link) {
    redirect(`/connect/${encodeURIComponent(link)}?again=1`);
  }
  const t = await getTranslations("CustomerConnect");
  const browser = (await cookies()).get(CONNECT_COOKIE)?.value;
  const result = token && browser ? await finishConnect(token, browser) : null;
  if (!result?.data) {
    if (result && result.status !== 404) {
      console.error("[connect] finish refused:", result.error);
    }
    return (
      <ConnectCard title={t("titleUnknown")}>
        <FocusStep
          kind="attention"
          title={t("notConnectedTitle")}
          detail={t("notFinishedDetail")}
        />
      </ConnectCard>
    );
  }
  const page = result.data;
  if (page.location) redirect(page.location);
  const names = { app: page.app_name, service: page.connection_name };
  return (
    <ConnectCard page={page} title={t("doneTitle", names)}>
      <FocusStep
        kind="done"
        title={t("connectedTitle")}
        detail={t("connectedDetail", names)}
      />
    </ConnectCard>
  );
}

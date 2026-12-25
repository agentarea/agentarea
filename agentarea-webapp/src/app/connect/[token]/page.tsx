import { cache } from "react";
import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import { FocusStep } from "@/components/FocusCard";
import { getConnectPage } from "@/lib/api";
import { ConnectCard, connectMetadata } from "../ConnectCard";
import { openedOn } from "../host";
import StartConnect from "./StartConnect";

const connectPage = cache(async (token: string) =>
  getConnectPage(token, await openedOn())
);

export async function generateMetadata({
  params,
}: {
  params: Promise<{ token: string }>;
}): Promise<Metadata> {
  const [{ token }, t] = await Promise.all([
    params,
    getTranslations("CustomerConnect"),
  ]);
  const { data } = await connectPage(token);
  return connectMetadata(
    data
      ? t("title", { app: data.app_name, service: data.connection_name })
      : t("titleUnknown")
  );
}

/**
 * Where an app sends its customer to connect their own account. They have no
 * account here: the link is all they bring, and opening it spends nothing.
 */
export default async function ConnectPage({
  params,
  searchParams,
}: {
  params: Promise<{ token: string }>;
  searchParams: Promise<{ again?: string }>;
}) {
  const [{ token }, { again }, t] = await Promise.all([
    params,
    searchParams,
    getTranslations("CustomerConnect"),
  ]);
  const result = await connectPage(token);
  if (!result.data) {
    const gone = result.status === 404;
    if (!gone) console.error("[connect] page refused:", result.error);
    return (
      <ConnectCard title={t("titleUnknown")}>
        <FocusStep
          kind={gone ? "off" : "failed"}
          title={t(gone ? "goneTitle" : "failedTitle")}
          detail={t(gone ? "goneDetail" : "failedDetail")}
        />
      </ConnectCard>
    );
  }
  const page = result.data;
  const names = { app: page.app_name, service: page.connection_name };
  return (
    <ConnectCard page={page} title={t("title", names)}>
      {again && (
        <FocusStep
          kind="attention"
          title={t("notConnectedTitle")}
          detail={t("notConnectedDetail")}
        />
      )}
      <StartConnect token={token} service={page.connection_name} />
      <p className="note text-center">{t("privacy", names)}</p>
    </ConnectCard>
  );
}

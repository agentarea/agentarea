import { getTranslations } from "next-intl/server";
import { FocusStep } from "@/components/FocusCard";
import { getConnectPage } from "@/lib/api";
import { ConnectCard } from "../ConnectCard";
import StartConnect from "./StartConnect";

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
  const result = await getConnectPage(token);
  if (!result.data) {
    const gone = result.status === 404;
    if (!gone) console.error("[connect] page refused:", result.error);
    return (
      <ConnectCard title={t("titleUnknown")} subtitle={t("subtitleUnknown")}>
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
    <ConnectCard
      page={page}
      title={t("title", names)}
      subtitle={t("subtitle", names)}
    >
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

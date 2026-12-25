import type { ReactNode } from "react";
import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import type { ConnectPageResponse } from "@/api/client/types.gen";
import { AuthLayout } from "@/components/auth/auth-layout";
import { FocusCard, FocusHeader } from "@/components/FocusCard";
import { openApiIdentity } from "@/lib/entity-identity";

/**
 * The card an app's customer sees: which app asks, for which service. On the
 * app's own address it does not name AgentArea, nor when the link is unknown:
 * whose address it was opened on is unknown with it.
 */
export async function ConnectCard({
  page,
  title,
  children,
}: {
  page?: ConnectPageResponse;
  title: string;
  children?: ReactNode;
}) {
  const t = await getTranslations("CustomerConnect");
  const branded = page !== undefined && !page.own_address;
  return (
    <AuthLayout>
      <FocusCard unbranded={!branded}>
        <FocusHeader
          identity={openApiIdentity({
            icon_url: page?.icon_url ?? null,
            base_url: null,
            name: page?.connection_name ?? "",
          })}
          title={title}
          subtitle={branded ? t("subtitle", { app: page.app_name }) : undefined}
        />
        {children}
      </FocusCard>
    </AuthLayout>
  );
}

/** The tab and link preview say what the page does, not what AgentArea is. */
export function connectMetadata(title: string): Metadata {
  return {
    title: { absolute: title },
    description: null,
    robots: { index: false },
    openGraph: { title, type: "website" },
    twitter: { card: "summary", title },
    // `other` merges with the root layout's: only an empty value drops a tag.
    other: { "vk:image": "", "og:image": "", "og:image:alt": "" },
  };
}

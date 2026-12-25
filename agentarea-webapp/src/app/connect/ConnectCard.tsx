import type { ReactNode } from "react";
import type { ConnectPageResponse } from "@/api/client/types.gen";
import { AuthLayout } from "@/components/auth/auth-layout";
import { FocusCard, FocusHeader } from "@/components/FocusCard";
import { openApiIdentity } from "@/lib/entity-identity";

/** The card an app's customer sees: which app asks, for which service. */
export function ConnectCard({
  page,
  title,
  subtitle,
  children,
}: {
  page?: ConnectPageResponse;
  title: string;
  subtitle: string;
  children?: ReactNode;
}) {
  return (
    <AuthLayout>
      <FocusCard>
        <FocusHeader
          identity={openApiIdentity({
            icon_url: page?.icon_url ?? null,
            base_url: null,
            name: page?.connection_name ?? "",
          })}
          title={title}
          subtitle={subtitle}
        />
        {children}
      </FocusCard>
    </AuthLayout>
  );
}

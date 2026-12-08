// Copyright © 2024 Ory Corp

import type { Metadata } from "next";
import { Registration } from "@ory/elements-react/theme";
import { AuthLayout } from "@/components/auth/auth-layout";
import { rewriteFlowForBrowser } from "@/lib/auth/browser-config";
import { getAuthPageConfig } from "@/lib/auth/page-config";
import { getRegistrationFlow, OryPageParams } from "@/lib/ory";
import config from "@/ory.config";

export const metadata: Metadata = {
  title: "Registration",
};

/**
 * Picture and name come from the sign-in provider or are set later in the
 * profile; the signup form asks only for what an account needs.
 */
const PROVIDER_TRAITS = [
  "traits.picture",
  "traits.name.first",
  "traits.name.last",
];

export default async function RegistrationPage(props: OryPageParams) {
  const flow = await getRegistrationFlow(config, props.searchParams);

  if (!flow) {
    return null;
  }

  const registrationConfig = await getAuthPageConfig();

  return (
    <AuthLayout>
      <Registration
        flow={rewriteFlowForBrowser(flow)}
        config={registrationConfig}
        hiddenNodes={PROVIDER_TRAITS}
      />
    </AuthLayout>
  );
}

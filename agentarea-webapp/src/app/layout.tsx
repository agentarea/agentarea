import type { Metadata } from "next";
import "./globals.css";
import { NextIntlClientProvider } from "next-intl";
import { getLocale } from "next-intl/server";
import { Inter } from "next/font/google";
import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";
import type { Session } from "@ory/client-fetch";
import { SessionProvider } from "@ory/elements-react/client";
import { NuqsAdapter } from "nuqs/adapters/next/app";
import ConditionalLayout from "@/components/ConditionalLayout";
import { ThemeProvider } from "@/components/providers/theme-provider";
import TimeZoneSync from "@/components/TimeZoneSync";
import WorkspaceLockedState from "@/components/WorkspaceLockedState";
import { BalanceProvider } from "@/hooks/useBalance";
import { EgressExitsOfferedProvider } from "@/hooks/useEgressExitsOffered";
import { recordPageView } from "@/lib/analytics/page-views";
import { getBalance } from "@/lib/api-dashboard";
import type { BalanceState } from "@/lib/balance";
import { getEgressExits, type EgressExitsState } from "@/lib/egress-exits";
// @ory/nextjs is vendored under src/lib/ory rather than installed, so the
// session helper comes from there. main still imported the package path; the
// billing-URL fix below is main's and is kept.
import { getServerSession } from "@/lib/ory";
import { payerLabel } from "@/lib/payer";
import { readUiPrefs } from "@/lib/ui-prefs-server";
import { getWorkspaceContext } from "@/lib/workspace-context";

const sharedMetadata: Omit<Metadata, "metadataBase"> = {
  title: {
    default: "AgentArea",
    template: "%s | AgentArea",
  },
  description:
    "Connect intelligent agents securely with privacy at the core. Our platform ensures data protection while enabling seamless agent collaboration.",
  openGraph: {
    title: "AgentArea - Privacy-First Agent Platform",
    description:
      "Connect intelligent agents securely with privacy at the core. Our platform ensures data protection while enabling seamless agent collaboration.",
    locale: "en_US",
    type: "website",
    siteName: "AgentArea",
    images: [
      {
        url: "/cover.png",
        width: 1308,
        height: 650,
        alt: "AgentArea - Privacy-First Agent Platform",
      },
    ],
  },
  twitter: {
    card: "summary_large_image",
    title: "AgentArea - Privacy-First Agent Platform",
    description:
      "Connect intelligent agents securely with privacy at the core. Our platform ensures data protection while enabling seamless agent collaboration.",
    images: ["/cover.png"],
  },
  other: {
    "vk:image": "/cover.png",
    "og:image": "/cover.png",
    "og:image:alt": "AgentArea - Privacy-First Agent Platform",
  },
};

function getMetadataFallbackBase() {
  return (
    process.env.NEXT_PUBLIC_APP_URL ||
    process.env.AGENTAREA_APP_URL ||
    "https://app.agentarea.ai/"
  );
}

async function getMetadataBase() {
  const requestHeaders = await headers();
  const host =
    requestHeaders.get("x-forwarded-host") || requestHeaders.get("host");

  if (!host) {
    return new URL(getMetadataFallbackBase());
  }

  const protocol = requestHeaders.get("x-forwarded-proto") || "https";
  return new URL(`${protocol}://${host}`);
}

// The root layout's one function that runs for every page someone opens:
// Next resolves the whole tree's metadata on a load and on each client
// navigation, while layouts render only below the segment that changed. The
// router's prefetches stop at the route tree and never resolve metadata.
export async function generateMetadata(): Promise<Metadata> {
  recordPageView(await headers());
  return {
    metadataBase: await getMetadataBase(),
    ...sharedMetadata,
  };
}

const inter = Inter({
  subsets: ["latin", "cyrillic"],
  weight: ["400", "500", "600", "700"],
  display: "swap",
  variable: "--font-inter",
  preload: true,
});

// Runtime config to inject into window.__ENV__ for client-side access
// Uses ORY_BROWSER_URL (not NEXT_PUBLIC_*) to avoid Next.js build-time inlining
function getRuntimeConfig() {
  return {
    CLIENT_ORY_SDK_URL:
      process.env.ORY_BROWSER_URL || process.env.ORY_SDK_URL || "",
    CLIENT_API_URL:
      process.env.NEXT_PUBLIC_API_URL ||
      process.env.AGENTAREA_API_URL ||
      "http://localhost:8000",
    // Where this deployment's billing PAGE lives, if it has one. Empty on the open
    // build, which has nothing to bill for and therefore no page and no link.
    //
    // Not BILLING_URL: that name is already the address of the billing SERVICE the
    // backend calls. Both were set on this deployment and the service address won, so
    // the link in the sidebar would have pointed at an internal cluster URL that no
    // browser can reach.
    CLIENT_BILLING_URL: process.env.AGENTAREA_BILLING_PAGE_URL || "",
    // Where users ask for help; empty hides the sidebar's support link.
    CLIENT_SUPPORT_URL: process.env.AGENTAREA_SUPPORT_URL || "",
    AGENTAREA_MCP_APPS_ORIGIN: process.env.AGENTAREA_MCP_APPS_ORIGIN || "",
    SENTRY_DSN: process.env.SENTRY_DSN || "",
    SENTRY_ENVIRONMENT: process.env.SENTRY_ENVIRONMENT || "",
  };
}

// A visitor without a session cookie: given a session, even this one, the
// provider does not ask Kratos from their browser. A product's customer on the
// product's own address must not be sent to ours.
const SIGNED_OUT: Session = { id: "", active: false };

export default async function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  const locale = await getLocale();
  const uiPrefs = await readUiPrefs();
  const session = await getServerSession();
  const mayBeSignedIn = (await cookies()).has("ory_kratos_session");
  const runtimeConfig = getRuntimeConfig();
  // Anonymous visitors (landing, auth) have no workspaces to switch between,
  // and listing them would provision a personal workspace for nobody.
  const { workspaces, active } = session
    ? await getWorkspaceContext()
    : { workspaces: [], active: null };
  // A person with selected-folder access is refused both calls.
  const [balance, egressExits]: [BalanceState, EgressExitsState] =
    active && active.access !== "selected"
      ? await Promise.all([getBalance(), getEgressExits()])
      : [{ status: "none" }, { status: "none" }];
  // Billing refuses every run here: the payer settles it on the billing page
  // before using the workspace, anyone else is told who can.
  const locked = balance.status === "ready" && balance.balance.locked;
  const viewerIsPayer =
    balance.status === "ready" && balance.balance.viewer_is_payer;
  if (locked && active && viewerIsPayer) {
    const billingPage = runtimeConfig.CLIENT_BILLING_URL.replace(/\/+$/, "");
    if (billingPage) {
      redirect(`${billingPage}/${encodeURIComponent(active.slug)}`);
    }
  }

  const payer =
    session && active && balance.status === "ready"
      ? await payerLabel(active.owner_user_id, session)
      : null;

  return (
    <html lang={locale} suppressHydrationWarning className={inter.variable}>
      <head>
        <script
          dangerouslySetInnerHTML={{
            __html: `window.__ENV__ = ${JSON.stringify(runtimeConfig)};`,
          }}
        />
      </head>
      <body className={inter.className}>
        <SessionProvider
          session={session ?? (mayBeSignedIn ? null : SIGNED_OUT)}
        >
          <ThemeProvider attribute="class" defaultTheme="system" enableSystem>
            <NextIntlClientProvider>
              <TimeZoneSync />
              <NuqsAdapter>
                <BalanceProvider balance={balance} payer={payer}>
                  {/* A failed list still shows the entry: the page reports it. */}
                  <EgressExitsOfferedProvider
                    offered={egressExits.status !== "none"}
                  >
                    <ConditionalLayout
                      sidebarDefaultOpen={uiPrefs.sidebarOpen ?? true}
                      sidebarDefaultWidth={uiPrefs.sidebarWidth}
                      workspaces={workspaces}
                    >
                      {locked ? (
                        <WorkspaceLockedState viewerIsPayer={viewerIsPayer} />
                      ) : (
                        children
                      )}
                    </ConditionalLayout>
                  </EgressExitsOfferedProvider>
                </BalanceProvider>
              </NuqsAdapter>
            </NextIntlClientProvider>
          </ThemeProvider>
        </SessionProvider>
      </body>
    </html>
  );
}

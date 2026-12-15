import { Suspense } from "react";
import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import { UserRound } from "lucide-react";
import ContentBlock from "@/components/ContentBlock/ContentBlock";
import { Button } from "@/components/ui/button";
import Link from "@/components/WorkspaceLink";
import { AgentChatList } from "./components/AgentChatList";
import { TeamChatData } from "./components/TeamChatData";

export const metadata: Metadata = {
  title: "Team",
};

export default async function TeamPage({
  searchParams,
}: {
  searchParams: Promise<{ [key: string]: string | string[] | undefined }>;
}) {
  const t = await getTranslations("TeamPage");
  const params = await searchParams;
  const agentId = typeof params.agent === "string" ? params.agent : undefined;
  return (
    <ContentBlock
      header={{
        breadcrumb: [{ label: t("title") }],
        controls: agentId ? (
          <Button asChild size="xs" variant="outline" className="shrink-0">
            <Link href={`/agents/${agentId}`}>
              <UserRound />
              {t("agentProfile")}
            </Link>
          </Button>
        ) : undefined,
      }}
      className="p-0"
    >
      <div className="flex h-full min-h-0">
        <aside className="hidden w-72 shrink-0 overflow-y-auto border-r md:block">
          <Suspense fallback={null}>
            <AgentChatList selectedId={agentId} />
          </Suspense>
        </aside>
        <div className="min-w-0 flex-1">
          <Suspense key={agentId ?? ""} fallback={null}>
            <TeamChatData agentId={agentId} />
          </Suspense>
        </div>
      </div>
    </ContentBlock>
  );
}

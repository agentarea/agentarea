import { getTranslations } from "next-intl/server";
import ContentBlock from "@/components/ContentBlock/ContentBlock";
import { getAgent } from "@/lib/api";
import { requireApiData } from "@/lib/server-resource";
import { ChatProvider } from "../shared/ChatContext";
import AgentHeaderControls from "./components/AgentHeaderControls";
import AgentSidebarSection from "./components/AgentSidebarSection";
import ArchivedAgentBanner from "./components/ArchivedAgentBanner";

interface Props {
  params: Promise<{ id: string }>;
  children: React.ReactNode;
}

export default async function AgentLayout({ params, children }: Props) {
  const { id } = await params;
  const agentResponse = await getAgent(id);
  const t = await getTranslations("AgentsPage");
  const agent = requireApiData(agentResponse, "agent");
  // Keep all in-page navigation on the slug when available, so opening by slug
  // doesn't bounce back to the id once a tab/breadcrumb is clicked.
  const agentRef = agent.slug || agent.id;
  // Catalog (built-in, not-yet-forked) agents have no tasks/settings/payments to
  // operate on — only the read-only preview, so the sidebar shows only that.
  const isCatalog = Boolean((agent as { is_catalog?: boolean }).is_catalog);
  const isArchived = agent.status === "archived";

  return (
    <ChatProvider>
      <ContentBlock
        header={{
          breadcrumb: [
            { label: t("browseAgents"), href: "/agents" },
            { label: agent.name, href: `/agents/${agentRef}` },
          ],
          controls: (
            <AgentHeaderControls
              agentRef={agentRef}
              isCatalog={isCatalog}
              isArchived={isArchived}
            />
          ),
        }}
        className="p-0 h-full"
      >
        <AgentSidebarSection
          agentId={agent.id}
          agentRef={agentRef}
          agentName={agent.name}
          isCatalog={isCatalog}
        />
        {isArchived && <ArchivedAgentBanner agentId={agent.id} />}
        {children}
      </ContentBlock>
    </ChatProvider>
  );
}

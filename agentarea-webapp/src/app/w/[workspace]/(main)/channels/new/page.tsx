import { getTranslations } from "next-intl/server";
import ContentBlock from "@/components/ContentBlock";
import { listAgents, listStreamSourceTypes } from "@/lib/api";
import { requireApiData } from "@/lib/server-resource";
import { isChannelType } from "./channelRequest";
import { CreateChannelForm } from "./CreateChannelForm";
import CreateChannelHeaderControls from "./CreateChannelHeaderControls";

export const metadata = { title: "New channel" };

export default async function CreateChannelPage({
  searchParams,
}: {
  searchParams: Promise<{ [key: string]: string | string[] | undefined }>;
}) {
  const t = await getTranslations("ChannelsPage");
  const [types, agents, query] = await Promise.all([
    listStreamSourceTypes(),
    listAgents(),
    searchParams,
  ]);
  const channelTypes = requireApiData(types, t("create.typesFailed")).filter(
    isChannelType
  );
  const selectable = requireApiData(agents, t("create.agentsFailed")).map(
    (agent) => ({
      id: agent.id,
      name: agent.name,
      description: agent.description,
    })
  );

  return (
    <ContentBlock
      header={{
        breadcrumb: [
          { label: t("title"), href: "/channels" },
          { label: t("create.title") },
        ],
        controls: <CreateChannelHeaderControls />,
      }}
    >
      <CreateChannelForm
        types={channelTypes}
        agents={selectable}
        agentId={selectable.find((agent) => agent.id === query.agent)?.id}
      />
    </ContentBlock>
  );
}

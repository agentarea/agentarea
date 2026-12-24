import type { Metadata } from "next";
import { cache } from "react";
import { getTranslations } from "next-intl/server";
import ContentBlock from "@/components/ContentBlock";
import { getSkill, getSkillContent, listAgents } from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import { requireApiData } from "@/lib/server-resource";
import { agentPath, agentSkillViews } from "@/types/agent";
import SkillOverviewView from "./components/SkillOverviewView";
import SkillTabs from "./components/SkillTabs";
import { parseFrontmatter } from "./frontmatter";

interface Props {
  params: Promise<{ id: string }>;
}

const getSkillCached = cache(async (id: string) =>
  requireApiData(await getSkill(id), "skill")
);

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { id } = await params;
  return { title: (await getSkillCached(id)).name };
}

/** One skill: what it teaches and which agents have it. */
export default async function SkillPage({ params }: Props) {
  const { id } = await params;
  const [t, skill, content, agentsResult] = await Promise.all([
    getTranslations("SkillsPage"),
    getSkillCached(id),
    getSkillContent(id),
    listAgents(),
  ]);
  const source = requireApiData(content, "skill content").content ?? "";

  const agents = (agentsResult.data ?? [])
    .filter((agent) => !agent.is_catalog)
    .map((agent) => ({
      id: agent.id,
      name: agent.name,
      description: agent.description ?? null,
      href: agentPath(agent),
      has: agentSkillViews(agent.skills).some((s) => s.id === skill.id),
    }));
  const view = ({ has: _has, ...agent }: (typeof agents)[number]) => agent;

  return (
    <ContentBlock
      header={{
        breadcrumb: [
          { label: t("title"), href: "/skills" },
          { label: skill.name },
        ],
      }}
      subheader={<SkillTabs skillId={id} />}
      className="p-0"
    >
      <SkillOverviewView
        skill={skill}
        instructions={parseFrontmatter(source).body}
        agents={agents.filter((agent) => agent.has).map(view)}
        otherAgents={agents.filter((agent) => !agent.has).map(view)}
        agentsError={
          agentsResult.data
            ? null
            : apiErrorMessage(agentsResult, t("overview.agentsFailed"))
        }
      />
    </ContentBlock>
  );
}

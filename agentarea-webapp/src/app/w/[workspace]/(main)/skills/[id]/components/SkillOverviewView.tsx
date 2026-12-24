"use client";

import { useState } from "react";
import { useFormatter, useTranslations } from "next-intl";
import { BookOpen, Clock, ExternalLink, Users } from "lucide-react";
import { AgentAvatar } from "@/components/AgentAvatar";
import FormError from "@/components/FormError";
import { DetailsCard } from "@/components/Overview/DetailsCard";
import {
  EmptyRow,
  GlanceRow,
  HeroMeta,
  SectionCard,
  SectionCardHead,
} from "@/components/Overview/OverviewCard";
import { OverviewHero } from "@/components/Overview/OverviewHero";
import { SkillTile } from "@/components/SkillTile";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import type { Skill } from "@/lib/api";
import { relativeTime } from "@/lib/dates";
import SkillProvenance from "../../components/SkillProvenance";
import SkillVersion from "../../components/SkillVersion";
import GiveSkillButton from "./GiveSkillButton";
import { SkillMarkdown } from "./SkillMarkdown";

type SkillAgent = {
  id: string;
  name: string;
  description: string | null;
  href: string;
};

/** What a skill is for and who has it; its files and editor are the next tab. */
export default function SkillOverviewView({
  skill,
  instructions,
  agents,
  otherAgents,
  agentsError,
}: {
  skill: Skill;
  /** SKILL.md without its header. */
  instructions: string;
  /** The agents that have it. */
  agents: SkillAgent[];
  otherAgents: SkillAgent[];
  agentsError: string | null;
}) {
  const t = useTranslations("SkillsPage.overview");
  const format = useFormatter();
  const router = useWorkspaceRouter();
  const [giveError, setGiveError] = useState<string | null>(null);
  const updated = relativeTime(format, skill.updated_at, new Date());

  return (
    <div className="font-sans md:flex md:h-full md:min-h-0 md:flex-col md:overflow-hidden">
      <OverviewHero
        mark={<SkillTile skillId={skill.id} variant="card" />}
        title={skill.name}
        status={<SkillProvenance skill={skill} />}
        description={skill.description}
        showMoreLabel={t("showMore")}
        showLessLabel={t("showLess")}
        meta={
          <>
            <HeroMeta icon={<BookOpen />}>
              <SkillVersion skill={skill} onUpdated={() => router.refresh()} />
            </HeroMeta>
            {updated && (
              <HeroMeta icon={<Clock />}>
                <span suppressHydrationWarning>
                  {t("updated", { when: updated })}
                </span>
              </HeroMeta>
            )}
            {skill.source_url && (
              <HeroMeta icon={<ExternalLink />}>
                <a
                  href={skill.source_url}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="font-medium underline-offset-2 hover:underline"
                >
                  {t("source")}
                </a>
              </HeroMeta>
            )}
          </>
        }
      />

      <div className="w-full bg-background px-4 pb-11 pt-[18px] md:min-h-0 md:flex-1 md:overflow-y-auto md:overscroll-contain">
        <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)]">
          {/* On a phone who has it comes before the long text. */}
          <SectionCard className="max-lg:order-2">
            <SectionCardHead icon={<BookOpen />} title={t("instructions")} />
            {instructions.trim() ? (
              <div className="py-4 pl-8 pr-[15px]">
                <SkillMarkdown>{instructions}</SkillMarkdown>
              </div>
            ) : (
              <EmptyRow text={t("noInstructions")} />
            )}
          </SectionCard>

          <div className="flex min-w-0 flex-col gap-4">
            <SectionCard className="[&>a:last-child>div]:border-b-0">
              <SectionCardHead
                icon={<Users />}
                title={t("agents")}
                count={agentsError ? undefined : agents.length}
                action={
                  !agentsError && (
                    <GiveSkillButton
                      skillId={skill.id}
                      isCatalog={Boolean(skill.is_catalog)}
                      agents={otherAgents}
                      onError={setGiveError}
                    />
                  )
                }
              />
              {(giveError ?? agentsError) && (
                <div className="px-[15px] py-3">
                  <FormError>{giveError ?? agentsError}</FormError>
                </div>
              )}
              {!agentsError && agents.length === 0 && (
                <EmptyRow text={t("noAgents")} />
              )}
              {agents.map((agent) => (
                <GlanceRow
                  key={agent.id}
                  href={agent.href}
                  tile={<AgentAvatar agent={agent} size="xs" />}
                  title={agent.name}
                  sub={agent.description}
                />
              ))}
            </SectionCard>

            <DetailsCard
              idLabel={t("id")}
              id={skill.id}
              createdAt={skill.created_at}
              updatedAt={skill.updated_at}
            />
          </div>
        </div>
      </div>
    </div>
  );
}

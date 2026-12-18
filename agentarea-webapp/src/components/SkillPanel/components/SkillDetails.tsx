"use client";

import { useTranslations } from "next-intl";
import { Clock, ExternalLink, Hash } from "lucide-react";
import {
  InfoPanelExpandableText,
  InfoPanelField,
  InfoPanelSection,
  InfoPanelValueBox,
} from "@/components/InfoPanel";
import { Skill } from "@/lib/api";
import { formatRelativeTime } from "@/utils/dateUtils";

interface SkillDetailsProps {
  skill: Skill;
}

export default function SkillDetails({ skill }: SkillDetailsProps) {
  const tDetail = useTranslations("SkillsPage.detail");
  const t = useTranslations("SkillsPage");

  return (
    <InfoPanelSection
      title={tDetail("details")}
      contentClassName="space-y-3 text-caption"
    >
      <div className="space-y-1">
        <div className="text-meta font-medium uppercase tracking-wide text-muted-foreground">
          {tDetail("name")}
        </div>
        <div className="text-body font-semibold text-foreground">
          {skill.name}
        </div>
      </div>

      <div className="space-y-1">
        <div className="text-meta font-medium uppercase tracking-wide text-muted-foreground">
          {tDetail("description")}
        </div>
        {skill.description ? (
          <InfoPanelExpandableText
            content={skill.description}
            maxLines={3}
            textClassName="text-body text-foreground"
          />
        ) : (
          <div className="text-body text-foreground">-</div>
        )}
      </div>

      <InfoPanelField label={t("skillId")} icon={Hash}>
        <InfoPanelValueBox mono>{skill.id}</InfoPanelValueBox>
      </InfoPanelField>

      <div className="space-y-1">
        <div className="flex items-center gap-1.5 text-meta font-medium uppercase tracking-wide text-muted-foreground">
          <Clock className="h-3 w-3 text-link" />
          {tDetail("updated")}
        </div>
        <div className="text-control font-medium text-foreground">
          {formatRelativeTime(skill.updated_at)}
        </div>
      </div>

      {skill.source_url && (
        <div className="space-y-1">
          <div className="text-meta font-medium uppercase tracking-wide text-muted-foreground">
            {t("sourceUrl")}
          </div>
          <a
            href={skill.source_url}
            target="_blank"
            rel="noopener noreferrer"
            className="flex items-center gap-1 text-caption text-link hover:underline"
          >
            {skill.source_url} <ExternalLink className="h-3 w-3" />
          </a>
        </div>
      )}
    </InfoPanelSection>
  );
}

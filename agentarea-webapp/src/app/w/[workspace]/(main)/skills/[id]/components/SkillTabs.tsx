"use client";

import { useTranslations } from "next-intl";
import { FolderOpen, Gauge } from "lucide-react";
import SubheaderToolbar from "@/components/SubheaderToolbar";
import { CountSegmentedControl } from "@/components/ui/count-segmented-control";
import {
  useWorkspacePathname,
  useWorkspaceRouter,
} from "@/hooks/useWorkspaceNavigation";

const TABS = [
  { key: "", icon: Gauge, labelKey: "overview" },
  { key: "files", icon: FolderOpen, labelKey: "files" },
] as const;

/** Skill detail navigation: what the skill is, then its files and editor. */
export default function SkillTabs({ skillId }: { skillId: string }) {
  const t = useTranslations("SkillsPage.tabs");
  const pathname = useWorkspacePathname();
  const router = useWorkspaceRouter();
  const base = `/skills/${skillId}`;

  return (
    <SubheaderToolbar
      categories={
        <nav aria-label={t("label")} className="min-w-0">
          <CountSegmentedControl
            items={TABS.map(({ key, icon: Icon, labelKey }) => ({
              value: key as string,
              label: (
                <span className="flex items-center gap-1.5 whitespace-nowrap">
                  <Icon className="h-4 w-4" strokeWidth={1.8} />
                  {t(labelKey)}
                </span>
              ),
            }))}
            value={pathname === `${base}/files` ? "files" : ""}
            onChange={(next) => router.push(next ? `${base}/${next}` : base)}
            variant="solid"
            className="max-w-full"
            layoutId="skill-section-control"
          />
        </nav>
      }
    />
  );
}

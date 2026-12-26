"use client";

import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import { Server, Waypoints } from "lucide-react";
import ContentBlock from "@/components/ContentBlock";
import SubheaderToolbar from "@/components/SubheaderToolbar";
import { CountSegmentedControl } from "@/components/ui/count-segmented-control";
import { useEgressExitsOffered } from "@/hooks/useEgressExitsOffered";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";

const SECTIONS = [
  { key: "machines", href: "/infrastructure", icon: Server },
  { key: "egressExits", href: "/infrastructure/egress-exits", icon: Waypoints },
] as const;

export type InfrastructureSection = (typeof SECTIONS)[number]["key"];

/**
 * The frame of both Infrastructure sections. A deployment without egress exits
 * has only the machines, so there is nothing to switch between.
 */
export default function InfrastructureBlock({
  section,
  controls,
  children,
}: {
  section: InfrastructureSection;
  controls?: ReactNode;
  children: ReactNode;
}) {
  const t = useTranslations("Infrastructure");
  const router = useWorkspaceRouter();
  const egressExitsOffered = useEgressExitsOffered();

  return (
    <ContentBlock
      header={{
        breadcrumb: [{ label: t("title"), href: "/infrastructure" }],
        description: t(`sections.${section}.description`),
        controls,
      }}
      subheader={
        egressExitsOffered ? (
          <SubheaderToolbar
            categories={
              <nav aria-label={t("sections.label")} className="min-w-0">
                <CountSegmentedControl
                  items={SECTIONS.map(({ key, icon: Icon }) => ({
                    value: key,
                    label: (
                      <span className="flex items-center gap-1.5 whitespace-nowrap">
                        <Icon className="h-4 w-4" />
                        {t(`sections.${key}.title`)}
                      </span>
                    ),
                  }))}
                  value={section}
                  onChange={(next) => {
                    const target = SECTIONS.find(({ key }) => key === next);
                    if (target) router.push(target.href);
                  }}
                  variant="solid"
                  className="max-w-full"
                  layoutId="infrastructure-section-control"
                />
              </nav>
            }
          />
        ) : undefined
      }
    >
      {children}
    </ContentBlock>
  );
}

"use client";

import { useTranslations } from "next-intl";
import { Gauge, ScrollText, Settings, Users, Wrench } from "lucide-react";
import { CountSegmentedControl } from "@/components/ui/count-segmented-control";
import {
  useWorkspacePathname,
  useWorkspaceRouter,
} from "@/hooks/useWorkspaceNavigation";
import { ENTITY_ICONS } from "@/lib/entity-icons";

const TABS = [
  { key: "", icon: Gauge, labelKey: "overview" },
  { key: "tools", icon: Wrench, labelKey: "tools" },
  { key: "events", icon: ENTITY_ICONS.stream, labelKey: "events" },
  { key: "activity", icon: ScrollText, labelKey: "activity" },
  { key: "access", icon: Users, labelKey: "access" },
  { key: "settings", icon: Settings, labelKey: "settings" },
] as const;

type TabKey = (typeof TABS)[number]["key"];

/**
 * Connection detail navigation: the same solid segmented control as the agent
 * and automation detail pages.
 */
export default function ConnectionDetailTabs({
  basePath,
  counts = {},
  without = [],
}: {
  /** The overview's path, e.g. `/connections/<id>`; the tabs hang off it. */
  basePath: string;
  /** How many a tab lists, shown next to it. */
  counts?: Partial<Record<TabKey, number>>;
  /** Tabs this kind of connection has nothing for. */
  without?: TabKey[];
}) {
  const t = useTranslations("MCPServersPage.instanceDetail.tabs");
  const pathname = useWorkspacePathname();
  const router = useWorkspaceRouter();

  const hrefFor = (key: string) => (key ? `${basePath}/${key}` : basePath);
  const tabs = TABS.filter((tab) => !without.includes(tab.key));

  const activeTab =
    tabs.find((tab) => {
      const href = hrefFor(tab.key);
      return tab.key
        ? pathname === href || pathname.startsWith(`${href}/`)
        : pathname === href;
    })?.key ?? "";

  return (
    <nav aria-label={t("label")} className="min-w-0 flex-1">
      <CountSegmentedControl
        items={tabs.map((tab) => {
          const Icon = tab.icon;
          return {
            value: tab.key,
            label: (
              <span className="flex items-center gap-1.5 whitespace-nowrap">
                <Icon className="h-4 w-4" strokeWidth={1.8} />
                {t(tab.labelKey)}
              </span>
            ),
            count: counts[tab.key] || undefined,
          };
        })}
        value={activeTab}
        onChange={(next) => router.push(hrefFor(next))}
        variant="solid"
        itemClassName="max-md:min-h-11"
        className="max-w-full"
        layoutId="connection-section-control"
      />
    </nav>
  );
}

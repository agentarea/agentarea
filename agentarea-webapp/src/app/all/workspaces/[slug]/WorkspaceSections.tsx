"use client";

import { useTranslations } from "next-intl";
import { usePathname, useRouter } from "next/navigation";
import { Gauge, Inbox } from "lucide-react";
import { CountSegmentedControl } from "@/components/ui/count-segmented-control";

const SECTIONS = [
  { key: "", icon: Gauge, labelKey: "overview" },
  { key: "inbox", icon: Inbox, labelKey: "inbox" },
] as const;

/** Switches a workspace's page under All between its dashboard and its inbox. */
export function WorkspaceSections({ slug }: { slug: string }) {
  const t = useTranslations("AllWorkspacesPage");
  const pathname = usePathname();
  const router = useRouter();
  const base = `/all/workspaces/${slug}`;
  const active = pathname.startsWith(`${base}/inbox`) ? "inbox" : "";

  return (
    <nav aria-label={t("sections")}>
      <CountSegmentedControl
        items={SECTIONS.map((section) => {
          const Icon = section.icon;
          return {
            value: section.key,
            label: (
              <span className="flex items-center gap-1.5 whitespace-nowrap">
                <Icon className="h-4 w-4" strokeWidth={1.8} />
                {t(section.labelKey)}
              </span>
            ),
          };
        })}
        value={active}
        onChange={(next) => router.push(next ? `${base}/${next}` : base)}
        layoutId="all-workspace-sections"
      />
    </nav>
  );
}

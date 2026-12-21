"use client";

import { useTranslations } from "next-intl";
import { useSearchParams } from "next/navigation";
import { Bookmark, History } from "lucide-react";
import { CountSegmentedControl } from "@/components/ui/count-segmented-control";
import {
  useWorkspacePathname,
  useWorkspaceRouter,
} from "@/hooks/useWorkspaceNavigation";

export const SAVED_SECTION = "saved";

/** An agent's tasks page sections: what it ran, and the saved tasks it starts from. Drives `?section=`. */
export default function AgentTasksSections() {
  const t = useTranslations("TasksPage");
  const pathname = useWorkspacePathname();
  const router = useWorkspaceRouter();
  const searchParams = useSearchParams();
  const active =
    searchParams.get("section") === SAVED_SECTION ? SAVED_SECTION : "runs";

  const items = [
    { value: "runs", icon: History, label: t("sectionRuns") },
    { value: SAVED_SECTION, icon: Bookmark, label: t("sectionTemplates") },
  ].map(({ value, icon: Icon, label }) => ({
    value,
    label: (
      <span className="flex items-center gap-1.5 whitespace-nowrap">
        <Icon className="h-4 w-4" strokeWidth={1.8} />
        {label}
      </span>
    ),
  }));

  return (
    <nav aria-label="Agent tasks sections" className="min-w-0">
      <CountSegmentedControl
        items={items}
        value={active}
        onChange={(next) =>
          router.push(
            next === SAVED_SECTION
              ? `${pathname}?section=${SAVED_SECTION}`
              : pathname
          )
        }
        variant="solid"
        className="max-w-full"
        layoutId="agent-tasks-section-control"
      />
    </nav>
  );
}

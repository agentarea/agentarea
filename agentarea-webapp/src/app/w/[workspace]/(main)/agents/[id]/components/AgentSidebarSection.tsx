"use client";

import { useMemo } from "react";
import { useTranslations } from "next-intl";
import {
  CreditCard,
  Gauge,
  List,
  Play,
  Shield,
  SlidersHorizontal,
} from "lucide-react";
import { PageNavSectionSlot } from "@/components/MainLayout/PageNavSection";

const SECTIONS = [
  { key: "", icon: Gauge, labelKey: "overview" },
  { key: "new-task", icon: Play, labelKey: "createTask" },
  { key: "tasks", icon: List, labelKey: "currentTasks" },
  { key: "policies", icon: Shield, labelKey: "policies" },
  { key: "payments", icon: CreditCard, labelKey: "payments" },
  { key: "settings", icon: SlidersHorizontal, labelKey: "settings" },
] as const;

/** The agent's pages, shown in the sidebar under its main rows. */
export default function AgentSidebarSection({
  agentRef,
  agentName,
}: {
  agentRef: string;
  agentName: string;
}) {
  const t = useTranslations("AgentsPage");
  const section = useMemo(
    () => ({
      label: agentName,
      items: SECTIONS.map((item) => ({
        title: t(item.labelKey),
        url: item.key
          ? `/agents/${agentRef}/${item.key}`
          : `/agents/${agentRef}`,
        icon: item.icon,
      })),
    }),
    [agentName, agentRef, t]
  );
  return <PageNavSectionSlot section={section} />;
}

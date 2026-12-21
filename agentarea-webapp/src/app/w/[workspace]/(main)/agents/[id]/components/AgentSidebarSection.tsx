"use client";

import { useMemo } from "react";
import { useTranslations } from "next-intl";
import {
  BookOpen,
  FlaskConical,
  Gauge,
  History,
  KeyRound,
  List,
  MessagesSquare,
  ScrollText,
  Shield,
  UserCog,
  Users,
  Wallet,
  type LucideIcon,
} from "lucide-react";
import { AgentAvatar } from "@/components/AgentAvatar";
import {
  PageNavSectionSlot,
  type PageNavSection,
} from "@/components/MainLayout/PageNavSection";
import { ENTITY_ICONS } from "@/lib/entity-icons";

type Entry = {
  key:
    | "overview"
    | "tasks"
    | "schedule"
    | "channels"
    | "role"
    | "skills"
    | "tools"
    | "team"
    | "knowledge"
    | "policies"
    | "finance"
    | "access"
    | "journal"
    | "evals"
    | "versions";
  /** The page under /agents/{ref}; "" is the overview. */
  path: string;
  icon: LucideIcon;
  /** Not built yet: listed so the shape of the whole is visible. */
  soon?: true;
};

type Group = {
  labelKey?: "work" | "profile" | "control" | "quality";
  entries: Entry[];
};

const GROUPS: Group[] = [
  {
    entries: [
      { key: "overview", path: "", icon: Gauge },
      { key: "tasks", path: "tasks", icon: List },
    ],
  },
  {
    labelKey: "work",
    entries: [
      { key: "schedule", path: "schedule", icon: ENTITY_ICONS.trigger },
      { key: "channels", path: "channels", icon: MessagesSquare },
    ],
  },
  {
    labelKey: "profile",
    entries: [
      { key: "role", path: "settings", icon: UserCog },
      { key: "skills", path: "skills", icon: ENTITY_ICONS.skill },
      { key: "tools", path: "tools", icon: ENTITY_ICONS.tool },
      { key: "team", path: "team", icon: Users },
      { key: "knowledge", path: "knowledge", icon: BookOpen, soon: true },
    ],
  },
  {
    labelKey: "control",
    entries: [
      { key: "policies", path: "policies", icon: Shield },
      { key: "finance", path: "payments", icon: Wallet },
      { key: "access", path: "access", icon: KeyRound, soon: true },
      { key: "journal", path: "journal", icon: ScrollText, soon: true },
    ],
  },
  {
    labelKey: "quality",
    entries: [
      { key: "evals", path: "evals", icon: FlaskConical, soon: true },
      { key: "versions", path: "versions", icon: History, soon: true },
    ],
  },
];

/** A catalog agent is only a preview: its overview and nothing to run. */
const CATALOG_GROUPS: Group[] = [{ entries: GROUPS[0].entries.slice(0, 1) }];

/** The agent's pages, which take the sidebar while one of them is open. */
export default function AgentSidebarSection({
  agentId,
  agentRef,
  agentName,
  isCatalog,
}: {
  agentId: string;
  agentRef: string;
  agentName: string;
  isCatalog: boolean;
}) {
  const t = useTranslations("AgentsPage.nav");
  const section = useMemo<PageNavSection>(
    () => ({
      label: agentName,
      mark: <AgentAvatar agent={{ id: agentId, name: agentName }} size={32} />,
      groups: (isCatalog ? CATALOG_GROUPS : GROUPS).map((group) => ({
        label: group.labelKey ? t(group.labelKey) : undefined,
        items: group.entries.map((entry) => ({
          title: t(entry.key),
          url: entry.path
            ? `/agents/${agentRef}/${entry.path}`
            : `/agents/${agentRef}`,
          icon: entry.icon,
          soon: entry.soon ? t("soon") : undefined,
        })),
      })),
    }),
    [agentId, agentName, agentRef, isCatalog, t]
  );
  return <PageNavSectionSlot section={section} />;
}

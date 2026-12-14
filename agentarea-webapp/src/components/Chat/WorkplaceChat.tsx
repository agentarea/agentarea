"use client";

import React, { useState } from "react";
import { useTranslations } from "next-intl";
import { Sparkles } from "lucide-react";
import { useWorkspacePath } from "@/hooks/useWorkspaceNavigation";
import type { RunOptions } from "@/lib/run-targets";
import type { TaskResourceRef } from "../ResourcePicker/TaskResourceAttach";
import type { BadgeSuggestion } from "./componets/BadgeSuggestions";
import { ChatWelcome } from "./componets/ChatWelcome";
import FullChat, {
  type Agent,
  type ProjectOption,
  type TaskPolicyOption,
} from "./FullChat";

interface WorkplaceChatProps {
  initialAgent: Agent;
  /** Text the composer opens with. */
  initialInput?: string;
  /** Connections attached when the chat opens. */
  initialConnections?: TaskResourceRef[];
  availableAgents: Agent[];
  availableProjects?: ProjectOption[];
  availableTaskPolicies?: TaskPolicyOption[];
  runOptions?: RunOptions | null;
  badgeSuggestions?: BadgeSuggestion[] | Promise<BadgeSuggestion[]>;
}

/**
 * Client wrapper for FullChat that handles agent switching
 * Receives initial agent and available agents from server
 */
export function WorkplaceChat({
  initialAgent,
  initialInput,
  initialConnections,
  availableAgents,
  availableProjects,
  availableTaskPolicies,
  runOptions,
  badgeSuggestions,
}: WorkplaceChatProps) {
  const t = useTranslations("Workplace.hero");
  const workspaceHref = useWorkspacePath();
  const [selectedAgent, setSelectedAgent] = useState<Agent>(initialAgent);

  // The workspace chat starts without a task in the URL. Once the first message
  // creates a task, adopt its URL so a refresh reconnects to the live stream and
  // follow-up messages have a task to target (instead of being lost in memory).
  //
  // Use the native History API (supported by the App Router) instead of
  // router.replace: it rewrites the URL in place WITHOUT re-running the route or
  // unmounting this chat, so the in-flight event stream keeps going and the UI
  // doesn't flicker. A hard refresh still lands on /tasks/[id], which replays
  // history from the DB.
  const handleTaskCreated = React.useCallback(
    (taskId: string) => {
      if (typeof window !== "undefined") {
        window.history.replaceState(
          null,
          "",
          workspaceHref(`/tasks/${taskId}`)
        );
      }
    },
    [workspaceHref]
  );

  return (
    <FullChat
      agent={selectedAgent}
      initialInput={initialInput}
      initialConnections={initialConnections}
      availableAgents={availableAgents}
      onAgentChange={setSelectedAgent}
      availableProjects={availableProjects}
      availableTaskPolicies={availableTaskPolicies}
      runOptions={runOptions}
      startCentered
      badgeSuggestions={badgeSuggestions}
      welcomeComponent={<ChatWelcome icon={Sparkles} title={t("title")} />}
      onTaskCreated={handleTaskCreated}
    />
  );
}

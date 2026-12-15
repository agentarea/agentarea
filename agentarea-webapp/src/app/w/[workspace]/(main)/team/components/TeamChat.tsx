"use client";

import { useState } from "react";
import { MessageCircle } from "lucide-react";
import { ChatWelcome } from "@/components/Chat/componets/ChatWelcome";
import FullChat, { type Agent } from "@/components/Chat/FullChat";
import {
  TaskConversation,
  type TaskConversationTask,
} from "@/components/Chat/TaskConversation";
import { useAuth } from "@/hooks/useAuth";
import type { RunOptions } from "@/lib/run-targets";
import { TEAM_CHAT_PARAMETER } from "./teamChatParameter";

export type TeamChatTask = TaskConversationTask;

/**
 * One endless conversation with an agent, as with a colleague in a messenger:
 * the first message starts it, every later one continues it.
 */
export function TeamChat({
  agent,
  chats,
  runOptions,
}: {
  agent: Agent;
  /** This agent's conversations, newest first; the viewer's is among them. */
  chats: TeamChatTask[];
  runOptions?: RunOptions | null;
}) {
  const { user, isLoaded } = useAuth();
  const [parameters] = useState({ [TEAM_CHAT_PARAMETER]: true });
  if (!isLoaded) return null;
  const mine = chats.find((chat) => chat.created_by === user?.id);
  if (mine) {
    return (
      <div className="flex h-full min-h-0 w-full flex-col">
        <TaskConversation task={mine} withControls continuous />
      </div>
    );
  }
  return (
    <div className="h-full p-4">
      <FullChat
        agent={agent}
        runOptions={runOptions}
        parameters={parameters}
        continuous
        startCentered
        welcomeComponent={
          <ChatWelcome icon={MessageCircle} title={agent.name} />
        }
      />
    </div>
  );
}

"use client";

import React from "react";
import { useTranslations } from "next-intl";
import LLMResponseMessage from "@/components/Chat/componets/LLMResponseMessage";
import MessageWrapper from "@/components/Chat/componets/MessageWrapper";
import { extractTaskResult, getTaskResultDetails } from "../taskResult";

interface TaskResultMessageProps {
  id: string;
  agentId: string;
  result: unknown;
  agentName?: string | null;
}

const preClass =
  "mt-2 max-w-full overflow-x-auto whitespace-pre-wrap break-words rounded bg-muted/40 p-2 font-mono text-caption [overflow-wrap:anywhere]";

/**
 * The task's recorded result, set as the agent's answer, for a transcript
 * that carries none of its own. Known response envelopes read as markdown;
 * any other object stays reachable under a structured-result disclosure.
 */
export function TaskResultMessage({
  id,
  agentId,
  result,
  agentName,
}: TaskResultMessageProps) {
  const t = useTranslations("Chat.result");
  const view = extractTaskResult(result);
  if (view.kind === "empty") return null;
  const details = getTaskResultDetails(result);
  const name = agentName || t("assistant");

  if (view.kind === "structured") {
    return (
      <MessageWrapper>
        <div className="min-w-0 flex-1 pb-1">
          <div className="text-meta leading-4 text-muted-foreground">
            {name}
          </div>
          <details className="mt-1">
            <summary className="cursor-pointer text-body text-muted-foreground hover:text-foreground">
              {t("structured")}
            </summary>
            <pre className={preClass}>{view.content}</pre>
          </details>
        </div>
      </MessageWrapper>
    );
  }

  return (
    <>
      <LLMResponseMessage
        data={{
          id,
          timestamp: "",
          agent_id: agentId,
          event_type: "llm.call.completed",
          content: view.content,
        }}
        agent_name={name}
      />
      {details && (
        <details className="ml-9 mt-2 border-t border-border/60 pt-2">
          <summary className="cursor-pointer text-caption text-muted-foreground hover:text-foreground">
            {t("details")}
          </summary>
          <pre className={preClass}>{JSON.stringify(details, null, 2)}</pre>
        </details>
      )}
    </>
  );
}

"use client";

import React, { useState } from "react";
import { useTranslations } from "next-intl";
import { ChevronRight, Radio } from "lucide-react";
import { UserMessage } from "@/components/Chat/componets/UserMessage";
import { cn } from "@/lib/utils";
import { useFormatTimestamp } from "@/utils/dateUtils";
import type { Part } from "../contract";
import { messageSender } from "./message-sender";

/** One line that opens the text behind it. */
function DisclosureLine({
  icon,
  label,
  content,
  timestamp,
  className,
}: {
  icon?: React.ReactNode;
  label: string;
  content: string;
  timestamp?: string;
  className?: string;
}) {
  const formatTimestamp = useFormatTimestamp();
  const [open, setOpen] = useState(false);
  return (
    <div className={cn("min-w-0", className)}>
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="flex items-center gap-2 rounded-md px-1 py-0.5 text-[13px] leading-5 text-muted-foreground hover:text-foreground"
      >
        {icon}
        <span>{label}</span>
        {timestamp && (
          <span className="text-muted-foreground/70">
            {formatTimestamp(timestamp)}
          </span>
        )}
        <ChevronRight
          aria-hidden
          className={cn(
            "h-3.5 w-3.5 transition-transform motion-reduce:transition-none",
            open && "rotate-90"
          )}
        />
      </button>
      {open && (
        <pre className="mt-1 max-h-80 overflow-auto whitespace-pre-wrap break-words rounded-md bg-muted/50 px-3 py-2 font-mono text-[11.5px] leading-5 text-muted-foreground">
          {content}
        </pre>
      )}
    </div>
  );
}

/**
 * A message that entered the run: a person's (with their avatar, and what the
 * agent was told with it on demand), an event a
 * stream monitor delivered (one line), or the run's own nudge to the model,
 * which nobody wrote and the transcript leaves out.
 */
export const MessagePart: React.FC<{ part: Part }> = ({ part }) => {
  const t = useTranslations("Chat.conversation");
  const sender = messageSender(part.data.sender);
  const content =
    typeof part.data.content === "string" && part.data.content
      ? part.data.content
      : part.data.content_stored_separately === true
        ? t("messageStoredSeparately")
        : "";
  const timestamp =
    typeof part.data.timestamp === "string" ? part.data.timestamp : "";

  if (sender.kind === "platform") return null;
  if (sender.kind === "stream") {
    return (
      <DisclosureLine
        icon={<Radio aria-hidden className="h-3.5 w-3.5 shrink-0" />}
        label={
          sender.name
            ? t("streamEvent", { stream: sender.name })
            : t("streamEventUnnamed")
        }
        content={content}
        timestamp={timestamp}
      />
    );
  }
  const context =
    typeof part.data.context === "string" ? part.data.context : "";
  return (
    <>
      <UserMessage
        id={part.partId}
        content={content}
        timestamp={timestamp}
        authorId={sender.kind === "user" ? sender.id : null}
      />
      {context && (
        <DisclosureLine
          label={t("messageContext")}
          content={context}
          className="mt-1 flex flex-col items-end pr-[2.125rem]"
        />
      )}
    </>
  );
};

export default MessagePart;

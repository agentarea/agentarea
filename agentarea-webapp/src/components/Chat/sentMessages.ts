import type { Part } from "@/lib/events/contract";
import { messageSender } from "@/lib/events/parts/message-sender";

/** A message sent from the composer, shown before the run's events carry it. */
export type SentMessage = {
  id: string;
  content: string;
  sentAt: string;
  /** How many of the sender's messages the transcript held when it was sent. */
  after: number;
};

function isFrom(part: Part, userId: string | null): boolean {
  if (part.kind !== "message") return false;
  const sender = messageSender(part.data.sender);
  return sender.kind === "user" && (sender.id === null || sender.id === userId);
}

/** How many messages from userId the transcript holds. */
export function messagesFrom(parts: Part[], userId: string | null): number {
  return parts.filter((part) => isFrom(part, userId)).length;
}

/**
 * The sent messages the transcript does not show yet. Each takes, in order,
 * the first message from its sender that arrived after it was sent; its text
 * is not compared, since the run may record it reworded.
 */
export function unshownMessages(
  sent: SentMessage[],
  parts: Part[],
  userId: string | null
): SentMessage[] {
  const arrived = messagesFrom(parts, userId);
  let taken = 0;
  return sent.filter((message) => {
    taken = Math.max(taken, message.after);
    if (taken < arrived) {
      taken += 1;
      return false;
    }
    return true;
  });
}

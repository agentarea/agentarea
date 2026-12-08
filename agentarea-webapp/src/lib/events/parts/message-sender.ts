/** Who a message that entered a run came from, as its event names them. */
export type MessageSender =
  | { kind: "user"; id: string | null }
  | { kind: "agent"; id: string | null }
  | { kind: "stream"; name: string | null }
  | { kind: "platform" };

export function messageSender(raw: unknown): MessageSender {
  const sender =
    raw && typeof raw === "object" ? (raw as Record<string, unknown>) : {};
  const text = (value: unknown) =>
    typeof value === "string" && value ? value : null;
  switch (sender.type) {
    case "stream":
      return { kind: "stream", name: text(sender.name) };
    case "platform":
      return { kind: "platform" };
    case "agent":
      return { kind: "agent", id: text(sender.id) };
  }
  return { kind: "user", id: text(sender.id) };
}

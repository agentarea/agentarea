import { describe, expect, it } from "vitest";
import type { AgentToolIcon } from "@/utils/agentToolIcons";
import { agentInbound, channelKinds, splitAgentTools } from "./inbound";

const smetchik = {
  id: "s-id",
  slug: "constractio-smetchik",
  name: "Сметчик",
  tools: [],
};
const chat = {
  id: "c-id",
  slug: "constractio",
  name: "Constractio",
  tools: [{ type: "agent" as const, name: "constractio-smetchik" }],
};
const ceo = {
  id: "ceo-id",
  slug: "ceo",
  name: "CEO",
  tools: [
    { type: "agent" as const, name: "s-id" },
    { type: "code" as const, name: "files" },
  ],
};

const telegram = {
  name: "@smetchik_bot",
  address: null,
  identity: {
    kind: "stream" as const,
    sources: ["https://telegram.org/favicon.ico"],
  },
  typeName: "Telegram",
};

describe("agentInbound", () => {
  it("groups the agent's active triggers by lane, each with what feeds it, and names who delegates to it", () => {
    const got = agentInbound(
      smetchik,
      [
        {
          agent_id: "s-id",
          name: "Support chat",
          is_active: true,
          lane: "channel",
          sources: [telegram],
        },
        {
          agent_id: "s-id",
          name: "Nightly",
          is_active: true,
          lane: "schedule",
          cron_expression: "0 9 * * *",
        },
        { agent_id: "s-id", name: "Off", is_active: false, lane: "event" },
        {
          agent_id: "c-id",
          name: "Other agent's",
          is_active: true,
          lane: "event",
        },
      ],
      [smetchik, chat, ceo]
    );
    expect(got).toEqual({
      channel: [
        {
          name: "Support chat",
          via: "Telegram",
          identity: telegram.identity,
          cron: null,
        },
      ],
      event: [],
      schedule: [
        { name: "Nightly", via: null, identity: null, cron: "0 9 * * *" },
      ],
      delegators: ["Constractio", "CEO"],
    });
  });

  it("is empty for an agent nothing reaches but a person", () => {
    expect(agentInbound(chat, [], [smetchik, chat, ceo])).toEqual({
      channel: [],
      event: [],
      schedule: [],
      delegators: [],
    });
  });
});

describe("channelKinds", () => {
  it("is one mark per kind of channel, so two Telegram bots show one logo", () => {
    const item = (name: string, via: string | null) => ({
      name,
      via,
      identity: via ? { kind: "stream" as const, sources: [via] } : null,
      cron: null,
    });
    const kinds = channelKinds([
      item("Support", "Telegram"),
      item("Sales", "Telegram"),
      item("Team", "Slack"),
      item("Unknown", null),
    ]);
    expect(kinds.map((k) => k.via)).toEqual(["Telegram", "Slack", null]);
  });
});

describe("splitAgentTools", () => {
  it("keeps outside apps apart from the platform's own tools and drops delegations", () => {
    const icons: AgentToolIcon[] = [
      { kind: "builtin", toolName: "files", label: "Files" },
      { kind: "mcp", label: "GitHub", resolved: true },
      { kind: "openapi", label: "Stripe", resolved: true },
      { kind: "agent", label: "smetchik" },
      { kind: "connection", label: "gone", resolved: false },
    ];
    const { connections, builtin } = splitAgentTools(icons);
    expect(connections.map((t) => t.label)).toEqual([
      "GitHub",
      "Stripe",
      "gone",
    ]);
    expect(builtin.map((t) => t.label)).toEqual(["Files"]);
  });
});

import { describe, expect, it } from "vitest";
import {
  freeStreamName,
  sourceDisplay,
  type SourceServer,
} from "./sourceDisplay";

const rss = { name: "RSS / Atom feed", icon_url: "/icons/webhook.svg" };
const tool = { name: "MCP tool", icon_url: "/icons/webhook.svg" };

const telegram: SourceServer = {
  id: "11111111-1111-1111-1111-111111111111",
  name: "Telegram",
  json_spec: { icons: [{ src: "https://cdn.example/telegram.svg" }] },
};
const servers = new Map([[telegram.id, telegram]]);

describe("sourceDisplay", () => {
  it("names a feed by its site and draws the site's favicon", () => {
    const d = sourceDisplay(
      {
        kind: "poll",
        source_type: "rss",
        config: { url: "https://www.theverge.com/rss/index.xml" },
        webhook_url: null,
      },
      rss,
      servers
    );
    expect(d.name).toBe("theverge.com");
    expect(d.address).toBe("https://www.theverge.com/rss/index.xml");
    expect(d.identity.sources[0]).toBe("https://www.theverge.com/favicon.ico");
    expect(d.typeName).toBe("RSS / Atom feed");
  });

  it("names an MCP tool source by its server and what it asks for, and draws the server's logo", () => {
    const d = sourceDisplay(
      {
        kind: "poll",
        source_type: "mcp_tool",
        config: {
          mcp_instance_id: telegram.id,
          tool: "get_channel_posts",
          arguments: '{"channel": "@ai_newz", "limit": 20}',
        },
        webhook_url: null,
      },
      tool,
      servers
    );
    expect(d.name).toBe("Telegram · @ai_newz · 20");
    expect(d.address).toBe("get_channel_posts · channel=@ai_newz · limit=20");
    expect(d.identity).toMatchObject({
      kind: "mcp",
      sources: ["https://cdn.example/telegram.svg"],
    });
  });

  it("names an MCP source by its tool when it takes no arguments, and by its type when the server is gone", () => {
    const own = sourceDisplay(
      {
        kind: "poll",
        source_type: "mcp_tool",
        config: { mcp_instance_id: telegram.id, tool: "list_mentions" },
        webhook_url: null,
      },
      tool,
      servers
    );
    expect(own.name).toBe("Telegram · list_mentions");

    const gone = sourceDisplay(
      {
        kind: "poll",
        source_type: "mcp_tool",
        config: {
          mcp_instance_id: "22222222-2222-2222-2222-222222222222",
          arguments: { channel: "@gone" },
        },
        webhook_url: null,
      },
      tool,
      servers
    );
    expect(gone.name).toBe("MCP tool · @gone");
    expect(gone.identity.kind).toBe("mcp");
  });

  it("keeps a webhook source's type name, its catalog artwork and the URL it is posted to", () => {
    const d = sourceDisplay(
      {
        kind: "webhook",
        source_type: "github",
        config: {},
        webhook_url: "https://api.example/webhooks/abc",
      },
      { name: "GitHub", icon_url: "/icons/github.svg" },
      servers
    );
    expect(d).toMatchObject({
      name: "GitHub",
      address: "https://api.example/webhooks/abc",
      identity: { kind: "stream", sources: ["/icons/github.svg"] },
    });
  });
});

describe("freeStreamName", () => {
  it("keeps a name no stream holds and numbers one that is taken", () => {
    expect(freeStreamName("hnrss.org", ["Demo"])).toBe("hnrss.org");
    expect(freeStreamName("Telegram", ["telegram", "Telegram 2"])).toBe(
      "Telegram 3"
    );
  });
});

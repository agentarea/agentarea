import { describe, expect, it } from "vitest";
import { folderLinkToken, pinnedWorkspace } from "./consent-resource";

describe("consent resource", () => {
  it("reads a folder link's token from its MCP address", () => {
    expect(
      folderLinkToken("https://api.example.com/mcp/s/Ab3_-xY9Ab3_-xY9Ab3_")
    ).toBe("Ab3_-xY9Ab3_-xY9Ab3_");
    expect(
      folderLinkToken("https://api.example.com/mcp/s/Ab3_-xY9Ab3_-xY9Ab3_/")
    ).toBe("Ab3_-xY9Ab3_-xY9Ab3_");
    expect(folderLinkToken("https://api.example.com/mcp/w/acme")).toBeNull();
    expect(folderLinkToken("https://api.example.com/mcp/s/x")).toBeNull();
    expect(folderLinkToken(null)).toBeNull();
    expect(folderLinkToken("not a url")).toBeNull();
  });

  it("reads the workspace a pinned MCP address names", () => {
    expect(pinnedWorkspace("https://api.example.com/mcp/w/acme-2")).toBe(
      "acme-2"
    );
    expect(pinnedWorkspace("https://api.example.com/mcp")).toBeNull();
    expect(pinnedWorkspace(undefined)).toBeNull();
  });
});

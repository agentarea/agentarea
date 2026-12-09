import { describe, expect, it } from "vitest";
import { parseMcpAppLink, parseMcpFileLink } from "./links";

describe("parseMcpAppLink", () => {
  it("reads the tool and its string parameters", () => {
    expect(
      parseMcpAppLink(
        "agentarea-app://show_lead_card?contact_id=ct_093&days=30"
      )
    ).toEqual({
      toolName: "show_lead_card",
      params: { contact_id: "ct_093", days: "30" },
    });
  });

  it("keeps the tool name exactly as written", () => {
    expect(parseMcpAppLink("agentarea-app://Show_Lead.Card")?.toolName).toBe(
      "Show_Lead.Card"
    );
    expect(parseMcpAppLink("agentarea-app:show_lead_card")?.toolName).toBe(
      "show_lead_card"
    );
  });

  it("is not an app link for other schemes, missing tools or extra path", () => {
    expect(parseMcpAppLink("https://example.com/show_lead_card")).toBeNull();
    expect(parseMcpAppLink("agentarea-app://")).toBeNull();
    expect(parseMcpAppLink("agentarea-app://show_lead_card/extra")).toBeNull();
    expect(parseMcpAppLink("not a url")).toBeNull();
  });
});

describe("parseMcpFileLink", () => {
  it("reads a folder-relative path with encoded segments", () => {
    expect(
      parseMcpFileLink(
        "agentarea-file:wiki/sources/%D0%BF%D1%80%D0%BE%D1%82%D0%BE%D0%BA%D0%BE%D0%BB%201.md"
      )
    ).toBe("wiki/sources/протокол 1.md");
    expect(parseMcpFileLink("agentarea-file:/AGENTS.md")).toBe("AGENTS.md");
  });

  it("refuses other schemes, an empty path and a path out of the folder", () => {
    expect(parseMcpFileLink("https://example.com/a.md")).toBeNull();
    expect(parseMcpFileLink("agentarea-file:")).toBeNull();
    expect(parseMcpFileLink("agentarea-file:wiki/../../secret.md")).toBeNull();
    expect(parseMcpFileLink("agentarea-file:a%2F..%2Fb")).toBeNull();
  });
});

import { describe, expect, it } from "vitest";
import { pageAnswer, pageMessage, pageNeeds } from "./live-page";

const page = (
  declared: string,
  attributes = 'type="application/json" id="agentarea"'
) => `<!doctype html><head><script ${attributes}>${declared}</script></head>`;

describe("pageNeeds", () => {
  it("is null for a page that declares nothing", () => {
    expect(
      pageNeeds("<h1>Report</h1><script>tools.CRM.listOrders()</script>")
    ).toBeNull();
    expect(pageNeeds(page("{}", 'id="agentarea-theme"'))).toBeNull();
  });

  it("reads the declaration wherever its id stands", () => {
    const needs = pageNeeds(
      page(
        '{"reads":{"CRM":["listOrders"]}}',
        "id=agentarea type=application/json"
      )
    );
    expect(needs).toEqual({ reads: { CRM: ["listOrders"] } });
    const app = { reads: { CRM: ["listOrders"] }, why: { CRM: "Sales" } };
    expect(pageNeeds(page(JSON.stringify(app)))).toEqual(app);
    const deployed = { ...app, connections: { CRM: "c-1" } };
    expect(pageNeeds(page(JSON.stringify(deployed)))).toEqual(deployed);
  });

  it("reads a page made to be slow as fast as any other", () => {
    const started = performance.now();
    expect(pageNeeds("<script id ".repeat(100_000))).toBeNull();
    expect(pageNeeds(`${"<script id=x>".repeat(100_000)}`)).toBeNull();
    expect(performance.now() - started).toBeLessThan(1_000);
  });

  it("refuses a declaration it cannot read in full", () => {
    expect(() => pageNeeds(page("{reads}"))).toThrow(/not JSON/);
    expect(() =>
      pageNeeds(page('{"reads":{},"writes":{"CRM":["createOrder"]}}'))
    ).toThrow(/writes/);
    expect(() => pageNeeds(page('{"reads":{"CRM":[]}}'))).toThrow();
  });
});

describe("pageMessage", () => {
  it("takes the page's own messages and nothing else", () => {
    expect(pageMessage({ method: "agentarea/open", session: "s" })).toEqual({
      method: "agentarea/open",
      session: "s",
    });
    expect(
      pageMessage({
        method: "agentarea/read",
        session: "s",
        id: 1,
        connector: "CRM",
        tool: "t",
        args: {},
      })
    ).toMatchObject({ tool: "t" });
    expect(
      pageMessage({
        method: "agentarea/read",
        session: "s",
        id: 1,
        connector: "",
        tool: "t",
        args: {},
      })
    ).toBeNull();
    expect(pageMessage({ jsonrpc: "2.0", method: "ui/initialize" })).toBeNull();
    expect(pageMessage("agentarea/open")).toBeNull();
  });
});

describe("pageAnswer", () => {
  const text = (said: string, more = {}) =>
    JSON.stringify({ content: [{ type: "text", text: said }], ...more });

  it("gives JSON as data and other text as text", () => {
    expect(pageAnswer(text('{"orders":[1]}'), false)).toEqual({
      ok: true,
      data: { orders: [1] },
    });
    expect(pageAnswer(text("done"), false)).toEqual({ ok: true, data: "done" });
    expect(
      pageAnswer(text("ignored", { structuredContent: { n: 1 } }), false)
    ).toEqual({
      ok: true,
      data: { n: 1 },
    });
  });

  it("says what went wrong", () => {
    expect(pageAnswer("Permission denied", true)).toEqual({
      ok: false,
      error: "Permission denied",
    });
    expect(pageAnswer(text("HTTP 500", { is_error: true }), false)).toEqual({
      ok: false,
      error: "HTTP 500",
    });
    expect(
      pageAnswer('{"action_required":{},"connector":"CRM"}', false)
    ).toEqual({
      ok: false,
      error: "Sign in to CRM first",
    });
    expect(pageAnswer("<html>", false)).toEqual({
      ok: false,
      error: "Unexpected answer",
    });
  });

  it("does not pass an answer cut in the middle for a whole one", () => {
    expect(
      pageAnswer(
        text('[{"id":1},{"i...[truncated, original 204800 bytes]'),
        false
      )
    ).toEqual({
      ok: false,
      error:
        "The answer is 200 KB, over the 64 KB a page can read at once: ask for fewer rows",
    });
  });
});

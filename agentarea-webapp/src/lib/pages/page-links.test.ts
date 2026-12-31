import { describe, expect, it } from "vitest";
import { collectUrls, pageLink } from "./page-links";

describe("pageLink", () => {
  it("opens the workspace's screens that only show", () => {
    expect(pageLink("/tasks/7f1c")).toEqual({
      kind: "inside",
      path: "/tasks/7f1c",
    });
    expect(pageLink("/events?stream=s-1&event=e-1")).toEqual({
      kind: "inside",
      path: "/events?stream=s-1&event=e-1",
    });
    for (const href of [
      "/workplace?prompt=pay",
      "/approve/1",
      "/connect/1",
      "/tasks/../approve/1",
      "/tasks/%2e%2e/approve/1",
      "/tasks\\..\\approve/1",
      "/tasks?run=1",
      "/events?oauth=error",
      "//evil.example/x",
      "/\\evil.example/x",
      "tasks/1",
    ]) {
      expect(pageLink(href), href).toBeNull();
    }
  });

  it("goes to another screen of the app by its file", () => {
    expect(pageLink("money.html")).toEqual({ kind: "view", view: "money" });
    expect(pageLink("index.html")).toEqual({ kind: "view", view: "open" });
    expect(pageLink("../money.html")).toBeNull();
  });

  it("tells a web address from everything else", () => {
    expect(pageLink("https://github.com/a/b/pull/1")).toEqual({
      kind: "outside",
      url: "https://github.com/a/b/pull/1",
    });
    for (const href of [
      "javascript:alert(1)",
      "data:text/html,x",
      "https://user:secret@example.com/",
      "https://",
      "",
    ]) {
      expect(pageLink(href), href).toBeNull();
    }
  });

  it("names a source and its tool", () => {
    expect(pageLink("source:my%20crm/list_deals")).toEqual({
      kind: "source",
      connector: "my crm",
      tool: "list_deals",
    });
    expect(pageLink("source:crm")).toEqual({
      kind: "source",
      connector: "crm",
      tool: null,
    });
    expect(pageLink("source:%")).toBeNull();
  });
});

describe("collectUrls", () => {
  it("takes the addresses that are whole values, however deep", () => {
    const known = new Set<string>();
    collectUrls(
      {
        items: [{ html_url: "https://github.com/a/b/issues/1", n: 1 }, null],
        text: "see https://evil.example/ for more",
        site: "https://example.com",
      },
      known
    );
    expect([...known].sort()).toEqual([
      "https://example.com/",
      "https://github.com/a/b/issues/1",
    ]);
  });
});

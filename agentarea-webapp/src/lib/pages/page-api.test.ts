import { describe, expect, it } from "vitest";
import { pageApiSource, withPageApi } from "./page-api";

type Tools = Record<
  string,
  Record<string, (args?: object) => Promise<unknown>>
>;
type Sent = Record<string, unknown> & { id: number };

class FakeElement {
  constructor(
    private attributes: Record<string, string>,
    readonly tagName = "FORM"
  ) {}
  getAttribute(name: string) {
    return this.attributes[name] ?? null;
  }
}

/** The page's script with a viewer that records what it is asked. */
function open() {
  const sent: Sent[] = [];
  const parent = { postMessage: (message: Sent) => void sent.push(message) };
  let receive: (event: object) => void = () => {};
  const window = {} as { tools: Tools };
  const listeners: Record<string, (event: object) => void> = {};
  new Function(
    "window",
    "parent",
    "addEventListener",
    "Element",
    pageApiSource
  )(
    window,
    parent,
    (kind: string, listener: typeof receive) => {
      listeners[kind] = listener;
      if (kind === "message") receive = listener;
    },
    FakeElement
  );
  const answer = (source: object, data: object) =>
    receive({
      source,
      data: { method: "agentarea/answer", session: sent[0].session, ...data },
    });
  return {
    sent,
    listeners,
    tools: window.tools,
    tell: (data: object) => answer(parent, data),
    forge: (data: object) => answer({}, data),
  };
}

describe("the tools of a live page", () => {
  it("asks the viewer for the connection's tool", () => {
    const { tools, sent } = open();
    void tools["my-crm"].list_orders({ page: 1 });
    void tools.bank.balance();
    expect(sent).toEqual([
      { method: "agentarea/open", session: expect.any(String) },
      expect.objectContaining({
        method: "agentarea/read",
        connector: "my-crm",
        tool: "list_orders",
        args: { page: 1 },
      }),
      expect.objectContaining({ connector: "bank", tool: "balance", args: {} }),
    ]);
  });

  it("settles each call with its own answer, from the viewer alone", async () => {
    const { tools, tell, forge } = open();
    const orders = tools.crm.orders();
    const debts = tools.crm.debts();
    forge({ id: 1, ok: true, data: "forged" });
    tell({ id: 2, ok: false, error: "Permission denied" });
    tell({ id: 1, ok: true, data: [1] });
    await expect(orders).resolves.toEqual([1]);
    await expect(debts).rejects.toThrow("Permission denied");
  });

  it("refuses arguments that are not an object instead of waiting", async () => {
    const { tools, sent } = open();
    for (const wrong of [null, [1], "x"]) {
      await expect(tools.crm.orders(wrong as object)).rejects.toThrow(
        "must be an object"
      );
    }
    expect(sent).toHaveLength(1);
  });

  it("stops a script put into a form, whatever its fields are named", () => {
    const { listeners } = open();
    const stopped = (action: string, field?: object) => {
      const form = new FakeElement({ action });
      if (field) Object.assign(form, { getAttribute: field });
      const event = {
        target: form,
        submitter: null,
        prevented: false,
        preventDefault() {
          this.prevented = true;
        },
        stopImmediatePropagation() {},
      };
      listeners.submit(event);
      return event.prevented;
    };
    expect(stopped("javascript:steal()")).toBe(true);
    expect(stopped("java\nscript:steal()", { tagName: "INPUT" })).toBe(true);
    expect(stopped("#search")).toBe(false);
  });

  it("hands a click on a link to the viewer, and keeps the page in place", () => {
    const { listeners, sent } = open();
    const click = (href: string, given: object = {}) => {
      const event = {
        type: "click",
        button: 0,
        metaKey: false,
        ctrlKey: false,
        defaultPrevented: false,
        composedPath: () => [{}, new FakeElement({ href }, "a")],
        prevented: false,
        preventDefault() {
          this.prevented = true;
        },
        ...given,
      };
      listeners.click(event);
      return event.prevented;
    };
    expect(click("/tasks/1")).toBe(true);
    expect(click("https://example.com/", { metaKey: true })).toBe(true);
    expect(sent.slice(1)).toEqual([
      expect.objectContaining({
        method: "agentarea/link",
        href: "/tasks/1",
        newTab: false,
      }),
      expect.objectContaining({ href: "https://example.com/", newTab: true }),
    ]);
    expect(click("#total")).toBe(false);
    expect(click("/tasks/1", { defaultPrevented: true })).toBe(false);
    expect(sent).toHaveLength(3);
  });

  it("can be handed around by async code", async () => {
    const { tools, sent } = open();
    const crm = await Promise.resolve(tools.crm);
    void crm.orders();
    expect(sent).toHaveLength(2);
  });
});

describe("withPageApi", () => {
  const before = (html: string, mark: string) => {
    const out = withPageApi(html);
    return out.indexOf("agentarea/open") < out.indexOf(mark);
  };
  it("goes first in the head and leaves the doctype first in the page", () => {
    expect(
      before("<!doctype html><html><head><script>mine</script></head>", "mine")
    ).toBe(true);
    for (const html of [
      "<!DOCTYPE html><p>x</p>",
      "<!doctype html><html lang=en><body><header>x</header>",
    ]) {
      expect(
        withPageApi(html).toLowerCase().startsWith("<!doctype html>")
      ).toBe(true);
    }
    expect(before("<body><header>x</header>", "<header>")).toBe(true);
    const started = performance.now();
    withPageApi("<head ".repeat(200_000));
    expect(performance.now() - started).toBeLessThan(1_000);
    expect(withPageApi("<p>x</p>").endsWith("<p>x</p>")).toBe(true);
  });

  it("puts the viewer's look before the page's own, which can change it", () => {
    const out = withPageApi(
      "<html><head><style>mine</style></head>",
      "dark",
      ":root{--a:1}"
    );
    const look = out.indexOf("<style>:root{--a:1}</style>");
    expect(look).toBeGreaterThan(0);
    expect(look).toBeLessThan(out.indexOf("mine"));
  });
});

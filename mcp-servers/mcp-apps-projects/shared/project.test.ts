import { describe, expect, test } from "bun:test";
import demo from "../data/demo.json";
import { addDays, assess, daysBetween } from "./health";
import { projectSchema, validate, type Project } from "./model";
import { TraceIndex } from "./trace";

const base = (): Project => projectSchema.parse(structuredClone(demo));
const stream = (project: Project, today: string, key: string) => assess(project, today).streams.find((s) => s.key === key)!;

describe("dates", () => {
  test("add and count days across a month end", () => {
    expect(addDays("2026-10-30", 3)).toBe("2026-11-02");
    expect(daysBetween("2026-10-30", "2026-11-02")).toBe(3);
  });
});

describe("validate", () => {
  test("the demo project is consistent", () => {
    expect(validate(base())).toEqual([]);
  });

  test("names a dangling link, a duplicate id and a task that ends before it starts", () => {
    const p = base();
    p.problems[0].sourceIds.push("s-missing");
    p.areas.push({ ...p.areas[0] });
    p.tasks[0].end = "2026-10-01";
    const errors = validate(p);
    expect(errors.some((e) => e.includes('no sources with id "s-missing"'))).toBe(true);
    expect(errors.some((e) => e.includes(`id "${p.areas[0].id}" is used twice`))).toBe(true);
    expect(errors.some((e) => e.includes("ends (2026-10-01) before it starts"))).toBe(true);
  });
});

describe("assess", () => {
  test("a past meeting with no record is unconfirmed, and over a quarter of due meetings turns the stream red", () => {
    const p = base();
    expect(stream(p, "2026-10-09", "meetings")).toMatchObject({ rag: "amber", counts: { unconfirmed: 0, pendingProtocol: 1 } });
    expect(stream(p, "2026-10-14", "meetings")).toMatchObject({ rag: "amber", counts: { due: 4, unconfirmed: 1 } });
    expect(stream(p, "2026-10-17", "meetings")).toMatchObject({ rag: "red", counts: { due: 5, unconfirmed: 2 } });
  });

  test("cancelled and moved meetings are not due", () => {
    const p = base();
    for (const m of p.meetings) if (m.date >= "2026-10-13") m.status = "cancelled";
    expect(stream(p, "2026-10-20", "meetings").counts.unconfirmed).toBe(0);
  });

  test("overdue inputs: any is amber, over 30% is red", () => {
    const p = base();
    expect(stream(p, "2026-10-07", "inputs").rag).toBe("green");
    expect(stream(p, "2026-10-08", "inputs")).toMatchObject({ rag: "amber", counts: { overdue: 1 } });
    expect(stream(p, "2026-10-09", "inputs")).toMatchObject({ rag: "red", counts: { overdue: 2 } });
  });

  test("an overdue milestone turns the schedule red", () => {
    const p = base();
    expect(stream(p, "2026-10-23", "schedule").rag).toBe("amber");
    expect(stream(p, "2026-10-24", "schedule").rag).toBe("red");
  });

  test("the lead's call overrides only the overall color", () => {
    const p = base();
    p.health = { rag: "green", note: "Agreed with the sponsor" };
    const h = assess(p, "2026-10-24");
    expect(h.rag).toBe("green");
    expect(h.derivedRag).toBe("red");
  });

  test("our own team does not count as interviewed stakeholders", () => {
    const h = assess(base(), "2026-10-09");
    expect(h.metrics.stakeholders).toMatchObject({ total: 4, interviewed: 3 });
  });

  test("the next milestone is the first open one from today", () => {
    expect(assess(base(), "2026-10-09").metrics.nextMilestone).toMatchObject({ id: "m-review", inDays: 14 });
  });
});

describe("TraceIndex", () => {
  test("links run both ways", () => {
    const index = new TraceIndex(base());
    expect(index.linked({ collection: "problems", id: "pr-2" }, "requirements")).toEqual(["r-2"]);
    expect(index.linked({ collection: "requirements", id: "r-2" }, "problems")).toEqual(["pr-2"]);
  });

  test("an item recorded in a protocol leads to the meeting the protocol belongs to", () => {
    const index = new TraceIndex(base());
    expect(index.linked({ collection: "requirements", id: "r-2" }, "meetings")).toEqual(["mt-2"]);
    expect(index.linked({ collection: "meetings", id: "mt-2" }, "problems")).toEqual(["pr-2"]);
  });
});

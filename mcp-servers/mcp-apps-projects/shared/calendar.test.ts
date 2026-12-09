import { describe, expect, test } from "bun:test";
import { calendarDays, initialMonth, monthGrid, shiftMonth } from "./calendar";
import { projectSchema } from "./model";

describe("monthGrid", () => {
  test("pads a month that starts on a Thursday and ends on a Saturday", () => {
    const grid = monthGrid("2026-10");
    expect(grid[0]).toEqual(["2026-09-28", "2026-09-29", "2026-09-30", "2026-10-01", "2026-10-02", "2026-10-03", "2026-10-04"]);
    expect(grid.at(-1)![6]).toBe("2026-11-01");
    expect(grid.every((week) => week.length === 7)).toBe(true);
    expect(grid).toHaveLength(5);
  });

  test("a month starting on Monday has no leading padding", () => {
    expect(monthGrid("2026-06")[0][0]).toBe("2026-06-01");
  });

  test("February 2027 fits four weeks exactly", () => {
    expect(monthGrid("2027-02")).toHaveLength(4);
  });
});

describe("calendarDays", () => {
  const project = projectSchema.parse({
    name: "P",
    phases: [{ id: "ph", name: "Discovery", start: "2026-10-29", end: "2026-11-02" }],
    tasks: [
      { id: "m", name: "Kickoff", start: "2026-11-01", end: "2026-11-01", milestone: true },
      { id: "t", name: "Work", start: "2026-11-01", end: "2026-11-01" },
    ],
    meetings: [
      { id: "m2", number: 2, date: "2026-11-01", time: "15:00", title: "B" },
      { id: "m1", number: 1, date: "2026-11-01", time: "10:00", title: "A" },
    ],
    deliverables: [{ id: "d", name: "Doc", due: "2026-11-02" }],
    inputs: [
      { id: "i1", name: "Open", due: "2026-11-02", status: "requested" },
      { id: "i2", name: "Done", due: "2026-11-02", status: "received" },
      { id: "i3", name: "Skip", due: "2026-11-02", status: "not_needed" },
    ],
  });
  const days = calendarDays(project, "2026-10-28", "2026-11-03");

  test("phases cover each day of their span, clipped to the range", () => {
    expect(days.get("2026-10-28")!.phases).toHaveLength(0);
    expect(days.get("2026-10-29")!.phases).toHaveLength(1);
    expect(days.get("2026-11-02")!.phases).toHaveLength(1);
    expect(days.get("2026-11-03")!.phases).toHaveLength(0);
  });

  test("milestones only, meetings sorted by time", () => {
    const day = days.get("2026-11-01")!;
    expect(day.milestones.map((x) => x.id)).toEqual(["m"]);
    expect(day.meetings.map((x) => x.id)).toEqual(["m1", "m2"]);
  });

  test("deliverables by due date and only outstanding inputs", () => {
    const day = days.get("2026-11-02")!;
    expect(day.deliverables.map((x) => x.id)).toEqual(["d"]);
    expect(day.inputs.map((x) => x.id)).toEqual(["i1"]);
  });

  test("opens on today's month and shifts across a year end", () => {
    expect(initialMonth(project, "2026-12-07")).toBe("2026-12");
    expect(shiftMonth("2026-12", 1)).toBe("2027-01");
    expect(shiftMonth("2026-01", -1)).toBe("2025-12");
  });
});

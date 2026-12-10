import { describe, expect, it } from "vitest";
import { accessRows } from "./access-rows";

const row = (
  id: string,
  role: "viewer" | "editor" | "manager",
  from: "here" | "folder" | "workspace"
) => ({
  id: `${id}-${from}`,
  subject: { id, email: null },
  role,
  inherited: from !== "here",
  inherited_from: from === "here" ? null : { type: from },
});

describe("accessRows", () => {
  it("keeps one row per person, the strongest role they hold", () => {
    const rows = accessRows([
      row("artem", "manager", "here"),
      row("artem", "manager", "folder"),
      row("artem", "manager", "workspace"),
      row("yulia", "viewer", "here"),
      row("yulia", "editor", "workspace"),
    ]);
    expect(rows.map((r) => r.id)).toEqual(["artem-here", "yulia-workspace"]);
  });

  it("on a tie prefers the nearer source", () => {
    const rows = accessRows([
      row("misha", "viewer", "workspace"),
      row("misha", "viewer", "folder"),
    ]);
    expect(rows.map((r) => r.id)).toEqual(["misha-folder"]);
  });
});

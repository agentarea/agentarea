import { describe, expect, it } from "vitest";
import { activeNavUrl } from "./nav-active";

// A pinned app at /apps/x lit up both itself and Apps.
describe("activeNavUrl", () => {
  it("picks the most specific link that holds the page", () => {
    expect(activeNavUrl("/apps/x", ["/apps", "/apps/x", "/tasks"])).toBe(
      "/apps/x"
    );
    expect(activeNavUrl("/apps/y/edit", ["/apps", "/apps/x"])).toBe("/apps");
  });
  it("does not match a link that only shares a prefix", () => {
    expect(activeNavUrl("/appsettings", ["/apps"])).toBeNull();
  });
});

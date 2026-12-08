import { describe, expect, it } from "vitest";
import {
  navSectionsForAccess,
  workspaceAccessRedirect,
} from "./workspace-access";

describe("workspaceAccessRedirect", () => {
  it("opens every page to whole-workspace access", () => {
    expect(workspaceAccessRedirect("all", "/agents")).toBeNull();
    expect(workspaceAccessRedirect(undefined, "/members")).toBeNull();
  });

  it("keeps selected access inside the folder pages", () => {
    expect(workspaceAccessRedirect("selected", "/projects")).toBeNull();
    expect(workspaceAccessRedirect("selected", "/projects/1/files")).toBeNull();
    expect(
      workspaceAccessRedirect("selected", "/projects?tab=table")
    ).toBeNull();
    expect(workspaceAccessRedirect("selected", "/projects/")).toBeNull();
  });

  it("sends selected access to the folders list from anywhere else", () => {
    expect(workspaceAccessRedirect("selected", "/")).toBe("/projects");
    expect(workspaceAccessRedirect("selected", "/dashboard")).toBe("/projects");
    expect(workspaceAccessRedirect("selected", "/projectsx")).toBe("/projects");
    expect(workspaceAccessRedirect("selected", "/projects/create")).toBe(
      "/projects"
    );
  });
});

describe("navSectionsForAccess", () => {
  const sections = [
    { items: [{ url: "/dashboard" }, { url: "/projects" }] },
    { items: [{ url: "/agents" }] },
  ];

  it("leaves whole-workspace navigation alone", () => {
    expect(navSectionsForAccess("all", sections)).toBe(sections);
  });

  it("keeps only folders for selected access", () => {
    expect(navSectionsForAccess("selected", sections)).toEqual([
      { items: [{ url: "/projects" }] },
    ]);
  });
});

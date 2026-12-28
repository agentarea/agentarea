import { describe, expect, it } from "vitest";
import {
  isPersonalWorkspace,
  landingWorkspace,
  withWorkspaceQuery,
  type Workspace,
} from "./workspaces";

const personal: Workspace = {
  id: "user-1",
  slug: "user-1",
  name: "Personal",
  owner_user_id: "user-1",
  can_administer: true,
};
const acme: Workspace = {
  id: "ws-acme",
  slug: "acme",
  name: "Acme",
  owner_user_id: "user-1",
  can_administer: true,
};
const globex: Workspace = {
  id: "ws-globex",
  slug: "globex",
  name: "Globex",
  owner_user_id: "user-2",
  can_administer: false,
};

describe("isPersonalWorkspace", () => {
  it("recognises the workspace whose id is its owner's", () => {
    expect(isPersonalWorkspace(personal)).toBe(true);
  });

  it("does not treat a workspace you own as personal", () => {
    // Alice owns Acme, but it is a real shared workspace: ownership is not
    // the marker, the id being the owner's own id is.
    expect(isPersonalWorkspace(acme)).toBe(false);
  });
});

describe("landingWorkspace", () => {
  const folders: Workspace = { ...globex, access: "selected" };

  it("is the personal workspace when there is one", () => {
    expect(landingWorkspace([acme, personal, globex])).toBe(personal);
  });

  it("without one is the first workspace the caller reads whole", () => {
    expect(landingWorkspace([folders, acme, globex])).toBe(acme);
  });

  it("is a workspace with shared folders when that is all there is", () => {
    expect(landingWorkspace([folders])).toBe(folders);
  });

  it("is null for someone in no workspace", () => {
    expect(landingWorkspace([])).toBeNull();
  });
});

describe("withWorkspaceQuery", () => {
  it("appends the workspace to a URL", () => {
    expect(withWorkspaceQuery("/api/sse/x", "acme")).toBe(
      "/api/sse/x?workspace=acme"
    );
    expect(withWorkspaceQuery("/api/proxy/x?a=1", "a b")).toBe(
      "/api/proxy/x?a=1&workspace=a%20b"
    );
  });

  it("leaves the URL alone without a workspace", () => {
    expect(withWorkspaceQuery("/api/sse/x", null)).toBe("/api/sse/x");
  });
});

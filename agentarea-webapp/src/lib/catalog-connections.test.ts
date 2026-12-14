import { describe, expect, it } from "vitest";
import {
  existingConnectionsHref,
  fromCatalogItem,
  isCatalogApi,
  nextConnectionName,
  parseCatalogSource,
} from "./catalog-connections";

const ITEM = "0b1c5e1e-6a39-4f0f-9a43-1d0c2a6e6c11";

describe("existingConnectionsHref", () => {
  it("is nothing for an item never connected", () => {
    expect(existingConnectionsHref(ITEM, [])).toBeNull();
  });

  it("opens the one MCP connection", () => {
    expect(existingConnectionsHref(ITEM, [{ id: "i1", kind: "mcp" }])).toBe(
      "/connections/i1"
    );
  });

  it("opens the one API connection on the same page an MCP one has", () => {
    expect(existingConnectionsHref(ITEM, [{ id: "c1", kind: "openapi" }])).toBe(
      "/connections/c1"
    );
  });

  it("opens the list narrowed to the item when there are several", () => {
    expect(
      existingConnectionsHref(ITEM, [
        { id: "i1", kind: "mcp" },
        { id: "c1", kind: "openapi" },
      ])
    ).toBe(`/connections?source=${ITEM}`);
  });
});

describe("parseCatalogSource", () => {
  it("ignores an empty or repeated param", () => {
    expect(parseCatalogSource("")).toBeNull();
    expect(parseCatalogSource(["a", "b"])).toBeNull();
    expect(parseCatalogSource(ITEM)).toBe(ITEM);
  });
});

describe("fromCatalogItem", () => {
  it("keeps instances whose spec came from the item and API connections from it", () => {
    const result = fromCatalogItem(
      ITEM,
      [
        { id: "from-copy", server_spec_id: "spec-copy" },
        { id: "manual", server_spec_id: "spec-manual" },
        { id: "spec-not-loaded", server_spec_id: "spec-missing" },
      ],
      [
        { id: "spec-copy", registry_item_id: ITEM },
        { id: "spec-manual", registry_item_id: null },
      ],
      [
        { id: "api", registry_item_id: ITEM },
        { id: "other-api", registry_item_id: "another-item" },
        { id: "manual-api", registry_item_id: null },
      ]
    );

    expect(result.instances.map((i) => i.id)).toEqual(["from-copy"]);
    expect(result.openApiConnections.map((c) => c.id)).toEqual(["api"]);
  });
});

describe("isCatalogApi", () => {
  it("is an HTTP API only for an openapi connection", () => {
    expect(isCatalogApi({ connection_type: "openapi" })).toBe(true);
  });

  it("is not for a remote MCP server or a spec without a type", () => {
    expect(isCatalogApi({ connection_type: "url" })).toBe(false);
    expect(isCatalogApi({})).toBe(false);
    expect(isCatalogApi(null)).toBe(false);
  });
});

describe("nextConnectionName", () => {
  it("is the item's name for the first connection", () => {
    expect(nextConnectionName("Pets", [])).toBe("Pets");
  });

  it("numbers the next one past the ones there are", () => {
    expect(nextConnectionName("Pets", ["Pets"])).toBe("Pets 2");
    expect(nextConnectionName("Pets", ["My pets"])).toBe("Pets 2");
    expect(nextConnectionName("Pets", ["Pets", "Pets 2"])).toBe("Pets 3");
  });

  it("skips a name already taken", () => {
    expect(nextConnectionName("Pets", ["Pets 2"])).toBe("Pets 3");
    expect(nextConnectionName("Pets", ["Pets", "Pets 3"])).toBe("Pets 4");
  });
});

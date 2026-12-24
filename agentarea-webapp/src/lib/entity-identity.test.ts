import { describe, expect, it } from "vitest";
import {
  domainInitials,
  faviconSources,
  mcpIdentity,
  nameInitials,
  openApiIdentity,
} from "./entity-identity";

describe("faviconSources", () => {
  it("asks the host itself, then the site behind its service label", () => {
    expect(faviconSources("https://api.agentarea.ai/v1")).toEqual([
      "https://api.agentarea.ai/favicon.ico",
      "https://agentarea.ai/favicon.ico",
    ]);
  });

  it("does not strip a label that would leave a bare suffix", () => {
    expect(faviconSources("https://api.dev")).toEqual([
      "https://api.dev/favicon.ico",
    ]);
  });

  it("asks over https even when the service is reached over http", () => {
    expect(faviconSources("http://internal.agentarea.ai")).toEqual([
      "https://internal.agentarea.ai/favicon.ico",
    ]);
  });

  it("accepts a bare host, which is all the topology carries for MCP", () => {
    expect(faviconSources("mcp.agentarea.ai")).toEqual([
      "https://mcp.agentarea.ai/favicon.ico",
      "https://agentarea.ai/favicon.ico",
    ]);
  });

  it("asks nobody about an address inside a network", () => {
    expect(faviconSources("http://10.0.0.7/mcp")).toEqual([]);
    expect(faviconSources("http://gw.default.svc.cluster.local")).toEqual([]);
  });

  it("has nothing to offer for a missing or unusable URL", () => {
    expect(faviconSources(null)).toEqual([]);
    expect(faviconSources("not a url")).toEqual([]);
  });
});

describe("domainInitials", () => {
  it("names a connection by its registrable domain, not its subdomain", () => {
    expect(domainInitials("https://api-metrika.agentarea.ai")).toBe("AG");
  });

  it("falls back to the connection name when the URL is unusable", () => {
    expect(domainInitials("", "Deleted API")).toBe("DE");
    expect(domainInitials(null, null)).toBe("API");
  });
});

describe("mcpIdentity", () => {
  it("tries every logo it can find, the connection's own first", () => {
    const { sources } = mcpIdentity(
      { json_spec: { icons: [{ src: "https://cdn/instance.png" }] } },
      {
        remote_url: "https://mcp.acme.example/sse",
        json_spec: {
          icons: [{ mimeType: "png" }, { src: "https://cdn/spec.png" }],
          repository: { url: "https://github.com/acme/mcp" },
        },
      }
    );
    expect(sources).toEqual([
      "https://cdn/instance.png",
      "https://cdn/spec.png",
      "https://mcp.acme.example/favicon.ico",
      "https://acme.example/favicon.ico",
      "https://github.com/acme.png?size=128",
    ]);
  });

  it("has nothing for a server that names no logo, site or repository", () => {
    const json_spec = {
      icons: [{ src: "javascript:alert(1)" }],
      endpoint_url: "http://10.0.0.7:8080/mcp",
    };
    expect(mcpIdentity({ json_spec }, null).sources).toEqual([]);
  });
});

describe("openApiIdentity", () => {
  it("wears its catalog item's logo before the API host's favicon", () => {
    const { sources } = openApiIdentity({
      icon_url: "https://cdn/youtube.png",
      base_url: "https://youtube.googleapis.com",
    });
    expect(sources).toEqual([
      "https://cdn/youtube.png",
      "https://youtube.googleapis.com/favicon.ico",
    ]);
  });
});

describe("nameInitials", () => {
  it("skips the short prefix every name in a set shares", () => {
    expect(nameInitials("aa-github")).toBe("G");
    expect(nameInitials("aa-postgres-ro")).toBe("P");
  });

  it("takes two words when the name has them", () => {
    expect(nameInitials("google-analytics")).toBe("GA");
    expect(nameInitials("Sales CRM")).toBe("SC");
  });

  it("falls back to the short words when there is nothing else", () => {
    expect(nameInitials("ai")).toBe("A");
  });
});

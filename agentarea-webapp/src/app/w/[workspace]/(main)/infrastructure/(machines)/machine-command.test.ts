import { execFileSync } from "node:child_process";
import { describe, expect, it } from "vitest";
import {
  apiReach,
  machineCommand,
  shellQuote,
  type MachineCommandInput,
} from "./machine-command";

const input: MachineCommandInput = {
  purpose: "claude",
  name: "office",
  apiUrl: "https://api.example.com",
  imageTag: "1.2.3",
  joinToken: { id: "0beddb24-8846-4df7-8f37-109e3020a1ee", token: "aadpj_x" },
  userId: "7e000000-0000-4000-8000-000000000001",
};

describe("shellQuote", () => {
  it.each(["office", "my server", "it's", '$(id) `id` "x" \\', "a\nb"])(
    "reaches the program as it was typed: %j",
    (value) => {
      const out = execFileSync("sh", ["-c", `printf %s ${shellQuote(value)}`]);
      expect(out.toString()).toBe(value);
    }
  );
});

describe("machineCommand", () => {
  it("never puts the token among the program's arguments", () => {
    for (const purpose of ["mcp", "claude", "codex"]) {
      const lines = machineCommand({ ...input, purpose }).split("\n");
      const holding = lines.filter((line) => line.includes("aadpj_x"));
      expect(holding).toHaveLength(1);
      expect(holding[0]).toMatch(/^AGENTAREA_DATAPLANE_JOIN_TOKEN='aadpj_x' /);
    }
  });

  it("allows unsandboxed turns only for a CLI without a sandbox", () => {
    expect(machineCommand(input)).toContain("--allow-unsandboxed");
    const codex = machineCommand({ ...input, purpose: "codex" });
    expect(codex).not.toContain("--allow-unsandboxed");
    expect(codex).toContain("--setup-codex");
  });

  it("signs Claude Code in where the machine looks for this person's login", () => {
    expect(machineCommand(input)).toContain(
      "profile=\"$HOME/.agentarea/harness/profiles/\"'7e000000-0000-4000-8000-000000000001'/claude"
    );
    const codex = machineCommand({ ...input, purpose: "codex" });
    expect(codex).not.toContain("claude auth login");
  });

  it("accepts cleartext only where the deployment itself is on http", () => {
    expect(machineCommand(input)).not.toContain("--insecure");
    const http = { ...input, apiUrl: "http://10.0.0.5:8000" };
    expect(machineCommand(http)).toContain("--insecure");
  });

  it("keeps the key of each machine on a host apart", () => {
    const other = { id: "11111111-0000-4000-8000-000000000000", token: "t" };
    for (const purpose of ["mcp", "claude"]) {
      const first = machineCommand({ ...input, purpose });
      const second = machineCommand({ ...input, purpose, joinToken: other });
      expect(first).toContain("-0beddb24");
      expect(second).toContain("-11111111");
      expect(second).not.toContain("0beddb24");
    }
  });
});

describe("apiReach", () => {
  it.each([
    ["https://api.example.com", "https"],
    ["http://10.0.0.5:8000", "cleartext"],
    ["http://localhost:8000", "loopback"],
    ["http://127.0.0.1:8000", "loopback"],
    ["http://[::1]:8000", "loopback"],
  ])("%s is %s", (url, reach) => {
    expect(apiReach(url)).toBe(reach);
  });
});

/** What a new machine is set up for: hosting MCP servers, or one harness CLI. */
export const MCP_PURPOSE = "mcp";

export interface MachineCommandInput {
  /** `mcp` or a harness kind. */
  purpose: string;
  name: string;
  apiUrl: string;
  /** The tag of the agentarea-platform image the machine runs. */
  imageTag: string;
  joinToken: { id: string; token: string };
  /** Who adds the machine: Claude Code keeps a sign-in of its own for each person. */
  userId: string;
}

/** Only Codex keeps a turn's commands off the rest of the machine. */
export function hasCommandSandbox(purpose: string): boolean {
  return purpose === "codex";
}

/** A value as one word of a POSIX shell, whatever it holds. */
export function shellQuote(value: string): string {
  return `'${value.replaceAll("'", `'\\''`)}'`;
}

/** What of the API's address the command alone cannot settle. */
export type ApiReach = "https" | "cleartext" | "loopback";

export function apiReach(apiUrl: string): ApiReach {
  const { protocol, hostname } = new URL(apiUrl);
  if (/^(localhost|127(\.\d+){3}|\[::1\])$/.test(hostname)) return "loopback";
  return protocol === "https:" ? "https" : "cleartext";
}

/**
 * The command that joins a machine. What it leaves on the host carries the
 * join token's id: a host that was a machine before still holds that one's
 * key, and would come back as the old, maybe revoked, machine.
 */
export function machineCommand({
  purpose,
  name,
  apiUrl,
  imageTag,
  joinToken,
  userId,
}: MachineCommandInput): string {
  const image = `agentarea/agentarea-platform:${imageTag}`;
  const suffix = joinToken.id.slice(0, 8);
  const token = `AGENTAREA_DATAPLANE_JOIN_TOKEN=${shellQuote(joinToken.token)}`;
  const insecure = apiReach(apiUrl) === "cleartext" ? " --insecure" : "";
  const identity = `--api=${shellQuote(apiUrl)}${insecure} --name=${shellQuote(name)}`;

  if (purpose === MCP_PURPOSE) {
    return [
      "docker network inspect agentarea-mcp >/dev/null 2>&1 || docker network create agentarea-mcp",
      `${token} docker run -d --name agentarea-dataplane-${suffix} --restart unless-stopped --user 0 \\`,
      "  --network agentarea-mcp \\",
      "  -e AGENTAREA_DATAPLANE_JOIN_TOKEN \\",
      "  -e AGENTAREA_MCP_BACKEND=docker -e AGENTAREA_MCP_NETWORK=agentarea-mcp \\",
      "  -v /var/run/docker.sock:/var/run/docker.sock \\",
      `  -v agentarea-dataplane-${suffix}:/var/lib/agentarea/dataplane \\`,
      `  ${image} \\`,
      `  dataplane ${identity}`,
    ].join("\n");
  }

  const home = "$HOME/.agentarea";
  const binary = `"${home}/agentarea-${suffix}"`;
  const steps = [
    `mkdir -p "${home}"`,
    `id=$(docker create ${image})`,
    `docker cp "$id":/usr/local/bin/agentarea ${binary}`,
    'docker rm "$id"',
  ];
  if (purpose === "codex") steps.push(`${binary} dataplane --setup-codex`);
  if (purpose === "claude") {
    // Where the machine looks for this person's sign-in (harness.profileHome).
    steps.push(
      `profile="${home}/harness/profiles/"${shellQuote(userId)}/claude`,
      'mkdir -p "$profile"',
      'HOME="$profile" CLAUDE_CONFIG_DIR="$profile" claude auth login'
    );
  }
  steps.push(
    [
      `${token} ${binary} dataplane`,
      `  ${identity}`,
      `  --state-dir="${home}/machine-${suffix}"`,
      `  --role=harness --harness=${purpose}${hasCommandSandbox(purpose) ? "" : " --allow-unsandboxed"}`,
    ].join(" \\\n")
  );
  return steps.join(" &&\n");
}

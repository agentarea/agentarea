"use client";

import { useCallback, useEffect, useState } from "react";
import type {
  ConnectionResponse,
  SecretResponse,
  SkillResponse,
  WorkspaceFileInfo,
} from "@/api/client/types.gen";
import type { McpInstance, McpServer } from "@/lib/mcp/resolveMcpRef";
import {
  listConnectionsAction,
  listMCPServerInstancesAction,
  listMCPServerSpecsAction,
  listSkillsAction,
  listWorkspaceFilesAction,
  listWorkspaceSecretsAction,
} from "@/lib/server-actions";

/** Which fetch failed, so a picker can report only its own bad news. */
export type AttachableKind =
  | "skills"
  | "mcps"
  | "connections"
  | "files"
  | "secrets";

export interface AttachableResources {
  skills: SkillResponse[];
  /** Configured MCP instances — what a task, client or project can attach. */
  mcpInstances: McpInstance[];
  /** Server specs, needed to resolve an instance's display name and icon. */
  mcpServers: McpServer[];
  /** Connections of both kinds (ADR-0071); only populated when asked for. */
  connections: ConnectionResponse[];
  /** Only populated when asked for; task surfaces attach these too. */
  files: WorkspaceFileInfo[];
  secrets: SecretResponse[];
  loading: boolean;
  failed: AttachableKind[];
  refresh: () => void;
  /** Bumped by `refresh`, for consumers that key their own fetches off it. */
  revision: number;
}

export interface AttachableResourcesOptions {
  /** Opt in so screens that only attach skills and MCP make two calls, not four. */
  withFiles?: boolean;
  withSecrets?: boolean;
  /** Folders and clients bind a connection of either kind. */
  withConnections?: boolean;
  /** False for a caller the lists would answer 403: nothing is fetched. */
  enabled?: boolean;
}

/** The skills and MCP servers any screen can attach to something.
 *
 * Every attach surface needs the same three lists, and each used to fetch them
 * itself with its own loading flag and error handling — which is how the same
 * picker ended up showing different things in different places. Screens now
 * call this once and hand the result to the pickers.
 */
export function useAttachableResources({
  withFiles = false,
  withSecrets = false,
  withConnections = false,
  enabled = true,
}: AttachableResourcesOptions = {}): AttachableResources {
  const [skills, setSkills] = useState<SkillResponse[]>([]);
  const [mcpInstances, setMcpInstances] = useState<McpInstance[]>([]);
  const [mcpServers, setMcpServers] = useState<McpServer[]>([]);
  const [connections, setConnections] = useState<ConnectionResponse[]>([]);
  const [files, setFiles] = useState<WorkspaceFileInfo[]>([]);
  const [secrets, setSecrets] = useState<SecretResponse[]>([]);
  const [loading, setLoading] = useState(enabled);
  const [failed, setFailed] = useState<AttachableKind[]>([]);
  const [revision, setRevision] = useState(0);

  const refresh = useCallback(() => setRevision((n) => n + 1), []);

  useEffect(() => {
    if (!enabled) {
      setLoading(false);
      return;
    }
    let cancelled = false;
    setLoading(true);

    async function load() {
      const [
        skillsResult,
        instancesResult,
        filesResult,
        secretsResult,
        connectionsResult,
      ] = await Promise.allSettled([
        listSkillsAction(),
        listMCPServerInstancesAction(),
        withFiles ? listWorkspaceFilesAction() : Promise.resolve(null),
        withSecrets ? listWorkspaceSecretsAction() : Promise.resolve(null),
        withConnections ? listConnectionsAction() : Promise.resolve(null),
      ]);
      const instances =
        instancesResult.status === "fulfilled"
          ? (instancesResult.value.data ?? [])
          : [];
      // Exactly the specs these instances use: the paged spec list would leave
      // out any whose spec is not on its first page.
      const [specsResult] = await Promise.allSettled([
        listMCPServerSpecsAction(instances.map((instance) => instance.server_spec_id)),
      ]);
      if (cancelled) return;

      const broke = (result: PromiseSettledResult<{ error?: unknown } | null>) =>
        result.status === "rejected" || Boolean(result.value?.error);

      setSkills(
        skillsResult.status === "fulfilled"
          ? ((skillsResult.value.data as SkillResponse[]) ?? [])
          : []
      );
      setMcpInstances(instances);
      setMcpServers(
        specsResult.status === "fulfilled"
          ? ((specsResult.value.data ?? []) as McpServer[])
          : []
      );
      setConnections(
        connectionsResult.status === "fulfilled"
          ? (connectionsResult.value?.data ?? [])
          : []
      );
      setFiles(
        filesResult.status === "fulfilled"
          ? (filesResult.value?.data?.files ?? [])
          : []
      );
      setSecrets(
        secretsResult.status === "fulfilled" && secretsResult.value?.data
          ? secretsResult.value.data.filter((secret) => !secret.owner)
          : []
      );
      setFailed([
        ...(broke(skillsResult) ? (["skills"] as const) : []),
        // The picker lists instances, so only that call failing makes MCP
        // unusable; a missing spec costs an icon, not the entry itself.
        ...(broke(instancesResult) ? (["mcps"] as const) : []),
        ...(withConnections && broke(connectionsResult)
          ? (["connections"] as const)
          : []),
        ...(withFiles && broke(filesResult) ? (["files"] as const) : []),
        ...(withSecrets && broke(secretsResult) ? (["secrets"] as const) : []),
      ]);
      setLoading(false);
    }

    load();
    return () => {
      cancelled = true;
    };
  }, [revision, withFiles, withSecrets, withConnections, enabled]);

  return {
    skills,
    mcpInstances,
    mcpServers,
    connections,
    files,
    secrets,
    loading,
    failed,
    refresh,
    revision,
  };
}

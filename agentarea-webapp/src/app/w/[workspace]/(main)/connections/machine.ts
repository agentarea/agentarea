/**
 * Where a container connection runs: AgentArea, one of the workspace's own
 * machines (`run_on: machine` and its `dataplane_id`), or any of them
 * (`run_on: machines`) (ADR-0077).
 */

import type { DataplaneResponse, McpTransport } from "@/api/client/types.gen";

export type RunOn = "platform" | "machine" | "machines";

/** The picker's values: a select item cannot carry "", nor two fields. */
export const PLATFORM = "platform";
export const ANY_MACHINE = "machines";

/** The picker value of where a connection runs; a machine is its id. */
export function placementValue(
  runOn: RunOn | undefined,
  machineId: string | null | undefined
): string {
  if (runOn === "machines") return ANY_MACHINE;
  if (machineId) return machineId;
  return PLATFORM;
}

/** The update a picker value asks for. */
export function placementPatch(value: string): {
  run_on: RunOn;
  dataplane_id: string | null;
} {
  if (value === PLATFORM) return { run_on: "platform", dataplane_id: null };
  if (value === ANY_MACHINE) return { run_on: "machines", dataplane_id: null };
  return { run_on: "machine", dataplane_id: value };
}

/** A machine as the picker lists it. */
export interface MachineOption {
  id: string;
  name: string;
}

/**
 * What the picker offers. `hidden`: the caller may not list the machines,
 * so a named one shows by its id and is not changed here.
 */
export type MachineChoices =
  | { status: "ready"; machines: MachineOption[] }
  | { status: "hidden" }
  | { status: "error"; message: string };

/** Only docker and command connections run a workload a machine can take. */
export function runsOnAMachine(transport: McpTransport): boolean {
  return transport === "docker" || transport === "command";
}

/** The machines that host MCP servers; others only run harness turns. */
export function toMachineOptions(
  machines: DataplaneResponse[]
): MachineOption[] {
  return machines
    .filter((machine) => !machine.revoked_at && machine.roles.includes("mcp"))
    .map((machine) => ({ id: machine.id, name: machine.name }));
}

/**
 * Whether the connection page shows where it runs: always once it runs on a
 * machine, else only when there is a machine to choose or the list failed.
 */
export function showsMachine(
  choices: MachineChoices,
  runOn: RunOn | undefined,
  machineId: string | null | undefined
): boolean {
  if (machineId || runOn === "machines") return true;
  if (choices.status === "ready") return choices.machines.length > 0;
  return choices.status === "error";
}

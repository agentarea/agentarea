/**
 * Where a container connection runs: AgentArea, or one of the workspace's
 * own machines, by its id under `dataplane_id` (ADR-0077).
 */

import type { DataplaneResponse, McpTransport } from "@/api/client/types.gen";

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

export function toMachineOptions(
  machines: DataplaneResponse[]
): MachineOption[] {
  return machines
    .filter((machine) => !machine.revoked_at)
    .map((machine) => ({ id: machine.id, name: machine.name }));
}

/**
 * Whether the connection page shows where it runs: always once it names a
 * machine, else only when there is a machine to choose or the list failed.
 */
export function showsMachine(
  choices: MachineChoices,
  machineId: string | null | undefined
): boolean {
  if (machineId) return true;
  if (choices.status === "ready") return choices.machines.length > 0;
  return choices.status === "error";
}

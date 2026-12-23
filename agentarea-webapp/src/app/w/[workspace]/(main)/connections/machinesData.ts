import { getTranslations } from "next-intl/server";
import { listDataplanes } from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import { toMachineOptions, type MachineChoices } from "./machine";

/**
 * The machines a container connection may run on, or null where the
 * deployment serves none. Only admins may list them: anyone else sees the
 * named machine by its id. A failed load is a message for the page to show.
 */
export async function loadMachineChoices(): Promise<MachineChoices | null> {
  const [result, t] = await Promise.all([
    listDataplanes(),
    getTranslations("Machines"),
  ]);
  if (result.status === 404) return null;
  if (result.status === 403) return { status: "hidden" };
  if (result.error || !result.data) {
    console.error("Failed to load machines", result.status, result.error);
    return {
      status: "error",
      message: apiErrorMessage(result, t("loadFailed")),
    };
  }
  return { status: "ready", machines: toMachineOptions(result.data) };
}

import { parseAsStringLiteral, useQueryState } from "nuqs";

/** What is open beside the conversation in place of the info panel, in the URL. */
export function useTaskSide() {
  return useQueryState("side", parseAsStringLiteral(["browser"] as const));
}

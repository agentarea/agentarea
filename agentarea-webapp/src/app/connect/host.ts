import { headers } from "next/headers";

/** The address the page is open on: a link opens only on the one it was made for. */
export async function openedOn(): Promise<string | undefined> {
  const h = await headers();
  return h.get("x-forwarded-host") || h.get("host") || undefined;
}

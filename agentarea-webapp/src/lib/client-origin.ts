/**
 * Who a server-side call to the API is made for: the browser's address, as our
 * gateway appended it, and its name. Without them the API's audit trail and
 * request log name this server for everything people do on the site.
 */
export function clientOriginHeaders(
  incoming: Pick<Headers, "get">
): Record<string, string> {
  const out: Record<string, string> = {};
  for (const name of ["x-forwarded-for", "user-agent"]) {
    const value = incoming.get(name);
    if (value) out[name] = value;
  }
  return out;
}

/** The same, of the request this server code runs for. */
export async function requestOriginHeaders(): Promise<Record<string, string>> {
  try {
    // Imported lazily: the generated client is also in the browser bundle.
    const { headers } = await import("next/headers");
    return clientOriginHeaders(await headers());
  } catch (error) {
    // Only the API's log loses by it, so the call goes out all the same.
    console.warn("[client-origin] No request to name the caller of:", error);
    return {};
  }
}

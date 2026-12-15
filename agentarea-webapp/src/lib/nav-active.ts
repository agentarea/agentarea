/** The sidebar link the page is under: the longest one that holds it, so a
 * pinned /apps/x lights up alone and not together with /apps. */
export function activeNavUrl(
  pathname: string,
  urls: readonly string[]
): string | null {
  let best: string | null = null;
  for (const url of urls) {
    const holds = pathname === url || pathname.startsWith(`${url}/`);
    if (holds && (best === null || url.length > best.length)) best = url;
  }
  return best;
}

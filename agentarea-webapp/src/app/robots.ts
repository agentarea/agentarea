import type { MetadataRoute } from "next";

/**
 * The app is behind sign-in and has nothing to index, yet crawling stays
 * allowed on purpose. Every response says noindex, nofollow (X-Robots-Tag in
 * next.config.ts, the robots meta tag in the root layout). A "Disallow: /"
 * would stop Google from fetching the URLs it already indexed, so it would
 * never see the noindex and would keep them as "indexed, though blocked by
 * robots.txt". The proxy matcher leaves /robots.txt alone, so it is served
 * without a session.
 */
export default function robots(): MetadataRoute.Robots {
  return { rules: { userAgent: "*", allow: "/" } };
}

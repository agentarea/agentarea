import type { MetadataRoute } from "next";

/**
 * The app is behind sign-in and has nothing to index. Crawlers that follow
 * links into it land on the login page, and each visit starts a new Kratos
 * flow; this file tells them to stay out. The proxy matcher leaves
 * /robots.txt alone, so it is served without a session.
 */
export default function robots(): MetadataRoute.Robots {
  return { rules: { userAgent: "*", disallow: "/" } };
}

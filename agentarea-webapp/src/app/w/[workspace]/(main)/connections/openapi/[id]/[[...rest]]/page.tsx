import { redirect } from "next/navigation";
import { workspacePath } from "@/lib/workspace-routes";

interface Props {
  params: Promise<{ workspace: string; id: string; rest?: string[] }>;
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}

/**
 * An API connection used to live under /connections/openapi/{id}. A
 * connection has one page whatever its kind (ADR-0071), so an old link, tab
 * and query included, lands on it.
 */
export default async function OpenAPIConnectionRedirect({
  params,
  searchParams,
}: Props) {
  const { workspace, id, rest = [] } = await params;
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(await searchParams)) {
    for (const v of Array.isArray(value) ? value : value ? [value] : []) {
      query.append(key, v);
    }
  }
  const path = [id, ...rest].map(encodeURIComponent).join("/");
  const search = query.toString();
  redirect(
    workspacePath(
      workspace,
      `/connections/${path}${search ? `?${search}` : ""}`
    )
  );
}

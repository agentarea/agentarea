import type { Metadata } from "next";
import { PolicyEditorPageData } from "../components/PolicyEditorPageData";

export const metadata: Metadata = {
  title: "New Policy",
};

export default async function NewPolicyPage({
  searchParams,
}: {
  searchParams: Promise<{ agent?: string }>;
}) {
  const { agent } = await searchParams;
  return <PolicyEditorPageData agentId={agent} />;
}

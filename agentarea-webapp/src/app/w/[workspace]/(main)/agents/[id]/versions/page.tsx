import { Suspense } from "react";
import type { Metadata } from "next";
import { DetailSkeleton } from "@/components/Skeleton";
import AgentVersionsContent from "./components/AgentVersionsContent";

export const metadata: Metadata = {
  title: "Agent Versions",
};

interface Props {
  params: Promise<{ id: string }>;
  searchParams: Promise<{ [key: string]: string | string[] | undefined }>;
}

export default async function AgentVersionsPage({
  params,
  searchParams,
}: Props) {
  const [{ id }, { v, against }] = await Promise.all([params, searchParams]);
  const picked = typeof v === "string" ? Number(v) : NaN;

  return (
    <div className="h-full overflow-auto px-4 py-5">
      <Suspense fallback={<DetailSkeleton />}>
        <AgentVersionsContent
          agentRef={id}
          picked={Number.isInteger(picked) && picked > 0 ? picked : null}
          againstCurrent={against === "current"}
        />
      </Suspense>
    </div>
  );
}

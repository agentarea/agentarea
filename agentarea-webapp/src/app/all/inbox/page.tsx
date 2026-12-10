import { Suspense } from "react";
import type { Metadata } from "next";
import { InboxPageSkeleton } from "@/components/Inbox/InboxPageSkeleton";
import { AllInboxData } from "./AllInboxData";

export const metadata: Metadata = {
  title: "Inbox",
};

export default function AllInboxPage() {
  return (
    <Suspense fallback={<InboxPageSkeleton />}>
      <AllInboxData />
    </Suspense>
  );
}

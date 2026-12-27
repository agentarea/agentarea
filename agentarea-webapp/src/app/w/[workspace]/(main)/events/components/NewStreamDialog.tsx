"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { streamFeedHref } from "@/lib/eventFeed";
import { freeStreamName } from "@/lib/sourceDisplay";
import type { SourceType } from "@/lib/sourceTypes";
import { createSourcedStreamAction } from "../../triggers/create/actions";
import AddSourceDialog from "../[streamId]/components/AddSourceDialog";

/** A new stream with its first source, opened in the feed once it is made. */
export default function NewStreamDialog({
  types,
  taken,
}: {
  types: SourceType[];
  /** The names the workspace's streams already have. */
  taken: string[];
}) {
  const t = useTranslations("EventsPage.rail");
  const router = useWorkspaceRouter();
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button className="shrink-0" size="xs" onClick={() => setOpen(true)}>
        <Plus />
        {t("add")}
      </Button>
      <AddSourceDialog
        types={types}
        open={open}
        onOpenChange={setOpen}
        onCreated={(id) => router.push(streamFeedHref(id))}
        createStream={(name, request) =>
          createSourcedStreamAction(freeStreamName(name, taken), request)
        }
      />
    </>
  );
}

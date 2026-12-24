"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import CreateProjectDialog from "./CreateProjectDialog";

export default function CreateProjectButton() {
  const t = useTranslations("ProjectsPage");
  const [open, setOpen] = useState(false);

  return (
    <>
      <Button className="shrink-0" size="xs" onClick={() => setOpen(true)}>
        <Plus />
        {t("newProject")}
      </Button>
      <CreateProjectDialog open={open} onOpenChange={setOpen} />
    </>
  );
}

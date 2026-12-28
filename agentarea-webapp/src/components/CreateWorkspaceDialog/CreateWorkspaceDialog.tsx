"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "next/navigation";
import FormError from "@/components/FormError";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { resetCurrencyCache } from "@/hooks/useCurrency";
import { createWorkspaceAction } from "@/lib/workspace-actions";
import { WORKSPACE_HOME, workspacePath } from "@/lib/workspace-routes";

/** Names a new workspace, creates it and opens it. */
export default function CreateWorkspaceDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const t = useTranslations("CreateWorkspace");
  const tCommon = useTranslations("Common");
  const router = useRouter();
  const [isPending, startTransition] = useTransition();
  const [name, setName] = useState("");
  const [error, setError] = useState<string | null>(null);

  const changeOpen = (next: boolean) => {
    setError(null);
    onOpenChange(next);
  };

  const create = () => {
    setError(null);
    startTransition(async () => {
      const result = await createWorkspaceAction(name);
      if (result.error !== undefined) {
        setError(result.error);
        return;
      }
      setName("");
      changeOpen(false);
      // A new workspace is the active one, and it can bill in another currency.
      resetCurrencyCache();
      router.push(workspacePath(result.data.slug, WORKSPACE_HOME));
      router.refresh();
    });
  };

  return (
    <Dialog open={open} onOpenChange={changeOpen}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("title")}</DialogTitle>
          <DialogDescription>{t("description")}</DialogDescription>
        </DialogHeader>
        <div className="space-y-2">
          <Label htmlFor="workspace-name">{t("name")}</Label>
          <Input
            id="workspace-name"
            value={name}
            onChange={(event) => setName(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter" && name.trim() && !isPending) {
                create();
              }
            }}
            placeholder="Acme Inc"
            autoFocus
          />
          {error && <FormError>{error}</FormError>}
        </div>
        <DialogFooter>
          <Button
            variant="ghost"
            onClick={() => changeOpen(false)}
            disabled={isPending}
          >
            {tCommon("cancel")}
          </Button>
          <Button onClick={create} disabled={isPending || !name.trim()}>
            {isPending ? t("creating") : t("create")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

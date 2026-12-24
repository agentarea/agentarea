"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { FileText, FolderTree } from "lucide-react";
import FormError from "@/components/FormError";
import FormLabel from "@/components/FormLabel/FormLabel";
import {
  BlueprintDialogContent,
  BlueprintFields,
} from "@/components/ui/blueprint-sheet";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { apiErrorMessage, formatApiError } from "@/lib/api-errors";
import { createProjectAction } from "@/lib/server-actions";
import { toProjectPayload } from "../shared/projectContract";

const FORM_ID = "create-project-form";

/**
 * A new project: its name and what it is for. Everything else, instructions
 * included, is added in the project, which opens once it is made.
 */
export default function CreateProjectDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const t = useTranslations("ProjectsPage");
  const router = useWorkspaceRouter();
  const [name, setName] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();

  const create = (form: FormData) => {
    setError(null);
    startTransition(async () => {
      const failed = t("form.createFailed");
      try {
        const result = await createProjectAction(
          toProjectPayload({
            name,
            description: String(form.get("description") ?? ""),
            instructions: "",
          })
        );
        const id = (result.data as { id?: string } | undefined)?.id;
        if (result.error || !id) {
          setError(apiErrorMessage(result, failed));
          return;
        }
        router.push(`/projects/${id}`);
      } catch (err) {
        console.error("Failed to create project", err);
        setError(`${failed}: ${formatApiError(err)}`);
      }
    });
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <BlueprintDialogContent
        title={t("create.title")}
        description={t("create.hint")}
        actions={
          <Button
            type="submit"
            size="sm"
            form={FORM_ID}
            isLoading={pending}
            disabled={pending || !name.trim()}
          >
            {t("create.submit")}
          </Button>
        }
      >
        <form
          id={FORM_ID}
          onSubmit={(event) => {
            event.preventDefault();
            create(new FormData(event.currentTarget));
          }}
        >
          <BlueprintFields>
            <div className="space-y-2">
              <FormLabel htmlFor="new-project-name" icon={FolderTree} required>
                {t("form.name")}
              </FormLabel>
              <Input
                id="new-project-name"
                value={name}
                onChange={(event) => setName(event.target.value)}
                placeholder={t("form.namePlaceholder")}
                maxLength={255}
                autoComplete="off"
              />
            </div>
            <div className="space-y-2">
              <FormLabel
                htmlFor="new-project-description"
                icon={FileText}
                optional
              >
                {t("form.description")}
              </FormLabel>
              <Input
                id="new-project-description"
                name="description"
                placeholder={t("form.descriptionPlaceholder")}
                autoComplete="off"
              />
            </div>
            {error && <FormError>{error}</FormError>}
          </BlueprintFields>
        </form>
      </BlueprintDialogContent>
    </Dialog>
  );
}

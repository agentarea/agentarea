"use client";

import { useRef, useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { Files, Upload } from "lucide-react";
import DeleteButton from "@/components/DeleteButton";
import FormError from "@/components/FormError";
import {
  SectionCard,
  SectionCardHead,
} from "@/components/Overview/OverviewCard";
import { Button } from "@/components/ui/button";
import { useWorkspaceSlug } from "@/hooks/useWorkspaceNavigation";
import {
  apiErrorMessage,
  formatApiError,
  type ApiResultLike,
} from "@/lib/api-errors";
import { withWorkspaceQuery } from "@/lib/workspaces";
import {
  MAX_SERVER_FILES_BYTES,
  packServerFiles,
  ServerFileNameError,
} from "../server-files";

/**
 * The files an MCP server keeps between runs. They may hold logins, so they
 * can be added and deleted here, and nobody can download them.
 */
export function ServerFilesSection({ connectionId }: { connectionId: string }) {
  const t = useTranslations("ServerFiles");
  const workspace = useWorkspaceSlug();
  const inputRef = useRef<HTMLInputElement>(null);
  const [note, setNote] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();

  const url = withWorkspaceQuery(
    `/api/connections/${connectionId}/files`,
    workspace
  );

  const send = async (init: RequestInit): Promise<ApiResultLike> => {
    const response = await fetch(url, init);
    return response.ok ? {} : failure(response);
  };

  const run = (work: () => Promise<string | null>) => {
    setError(null);
    setNote(null);
    startTransition(async () => {
      try {
        setNote(await work());
      } catch (err) {
        console.error("MCP server files:", err);
        setError(
          err instanceof ServerFileNameError
            ? t("nameTooLong", { name: err.message })
            : formatApiError(err)
        );
      }
    });
  };

  const upload = (event: React.ChangeEvent<HTMLInputElement>) => {
    const picked = Array.from(event.target.files ?? []);
    event.target.value = "";
    if (picked.length === 0) return;
    run(async () => {
      const size = picked.reduce((total, file) => total + file.size, 0);
      if (size > MAX_SERVER_FILES_BYTES) throw new Error(t("tooLarge"));
      const files = await Promise.all(
        picked.map(async (file) => ({
          name: file.name,
          modified: file.lastModified,
          body: new Uint8Array(await file.arrayBuffer()),
        }))
      );
      const result = await send({
        method: "POST",
        headers: { "Content-Type": "application/x-tar" },
        body: packServerFiles(files),
      });
      if (result.error)
        throw new Error(apiErrorMessage(result, t("saveFailed")));
      return t("uploaded", { names: picked.map((f) => f.name).join(", ") });
    });
  };

  return (
    <SectionCard>
      <SectionCardHead icon={<Files />} title={t("title")} />
      <div className="space-y-3 px-[15px] py-3">
        <p className="text-[12.5px]">{t("description")}</p>
        <p className="note">{t("uploadHint")}</p>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            variant="outline"
            size="xs"
            onClick={() => inputRef.current?.click()}
            isLoading={pending}
            disabled={pending}
          >
            {!pending && <Upload />}
            {t("upload")}
          </Button>
          <DeleteButton
            itemId={connectionId}
            itemName={t("title")}
            size="xs"
            title={t("clearTitle")}
            description={t("clearDescription")}
            errorMessages={{ failedToDelete: t("saveFailed") }}
            onDelete={() => send({ method: "DELETE" })}
            onSuccess={() => {
              setError(null);
              setNote(t("cleared"));
            }}
          />
        </div>
        <input
          ref={inputRef}
          type="file"
          multiple
          className="hidden"
          aria-label={t("upload")}
          onChange={upload}
        />
        {note && (
          <p role="status" className="note">
            {note}
          </p>
        )}
        {error && <FormError>{error}</FormError>}
      </div>
    </SectionCard>
  );
}

async function failure(response: Response): Promise<ApiResultLike> {
  const text = await response.text();
  try {
    return { error: JSON.parse(text), status: response.status };
  } catch {
    return { error: text || {}, status: response.status };
  }
}

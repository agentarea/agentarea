"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import type {
  CatalogKeyFieldResponse,
  ConnectionResponse,
} from "@/api/client/types.gen";
import FormError from "@/components/FormError";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { formatApiError } from "@/lib/api-errors";
import { connectCatalogApiAction } from "@/lib/server-actions";
import { ConnectKeyForm } from "./ConnectKeyForm";

/**
 * Connect a catalog API that takes keys rather than a sign-in: one form for
 * every key the vendor needs, and the connection exists once they are saved.
 */
export function CatalogKeyConnect({
  itemId,
  provider,
  fields,
  next,
}: {
  itemId: string;
  provider: string;
  fields: CatalogKeyFieldResponse[];
  /** Once connected: the page to land on, or what to do with the new connection. */
  next: string | ((connection: ConnectionResponse) => void);
}) {
  const t = useTranslations("MCPServersPage.catalogConnect");
  const router = useWorkspaceRouter();
  const [pending, startTransition] = useTransition();
  const [error, setError] = useState<string | null>(null);

  function save(values: Record<string, string>) {
    setError(null);
    startTransition(async () => {
      try {
        const result = await connectCatalogApiAction(itemId, {
          credentials: fields.map((field) => ({
            name: field.name,
            value: values[field.name] ?? "",
          })),
        });
        if (!result.data) {
          setError(result.error);
          return;
        }
        if (typeof next === "string") router.replace(next);
        else next(result.data);
      } catch (err) {
        console.error("Failed to connect a catalog API", err);
        setError(formatApiError(err));
      }
    });
  }

  return (
    <div className="space-y-4">
      <ConnectKeyForm
        fields={fields.map((field) => ({
          name: field.name,
          label: field.label,
          description: field.description ?? undefined,
          isSecret: true,
        }))}
        title={t("keysTitle", { provider, count: fields.length })}
        detail={t("keysDetail", { provider, count: fields.length })}
        pending={pending}
        onSave={save}
      />
      {error && <FormError>{error}</FormError>}
    </div>
  );
}

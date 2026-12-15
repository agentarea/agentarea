"use client";

import { useState, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import type { LucideIcon } from "lucide-react";
import ConfigSheet from "@/components/ConfigSheet";
import FormError from "@/components/FormError";
import { PickerPanel } from "@/components/ResourcePicker/PickerPanel";
import { ResourcePickerList } from "@/components/ResourcePicker/ResourcePicker";
import {
  apiErrorMessage,
  formatApiError,
  type ApiResultLike,
} from "@/lib/api-errors";

export type AttachmentItem = {
  id: string;
  name: string;
  description?: string | null;
};

/** What a server action returns: `{ error }` on failure, anything else on success. */
export type MutationResult = { error?: unknown } | void;

/**
 * An attached item comes back from the API as an `{id, name}` reference; pair it
 * with the full record from the listing so the section can show its description
 * and icon.
 */
export function hydrateAttachments<T extends AttachmentItem>(
  refs: { id: string; name: string }[] | null | undefined,
  all: T[]
): (T | AttachmentItem)[] {
  const byId = new Map(all.map((item) => [String(item.id), item]));
  return (refs ?? []).map(
    (ref) => byId.get(String(ref.id)) ?? { id: String(ref.id), name: ref.name }
  );
}

/**
 * The write half of an attachment UI: runs an add / remove action, tracks the
 * item in flight and the last error, then lets the owner refetch.
 */
export function useAttachmentWrites<T extends AttachmentItem>(
  onChanged?: () => Promise<void> | void
) {
  const t = useTranslations("AttachmentSection");
  const [pendingId, setPendingId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const run = async (
    item: T,
    action: (item: T) => Promise<MutationResult>,
    verb: "add" | "remove"
  ) => {
    const label =
      verb === "add"
        ? t("addFailed", { item: item.name })
        : t("removeFailed", { item: item.name });
    setPendingId(item.id);
    setError(null);
    try {
      const result = await action(item);
      if (result && result.error) {
        setError(apiErrorMessage(result as ApiResultLike, label));
        return;
      }
    } catch (err) {
      console.error(`Failed to ${verb} attachment`, err);
      setError(`${label}: ${formatApiError(err)}`);
      return;
    } finally {
      setPendingId(null);
    }
    // The write went through; a failed refetch is its own error, not the write's.
    try {
      await onChanged?.();
    } catch (err) {
      console.error("Failed to reload after attachment change", err);
      setError(formatApiError(err));
    }
  };

  return { run, pendingId, error, setError };
}

type AttachmentPickerSheetProps<T extends AttachmentItem> = {
  /** The glyph on a row's tile when the item has no avatar of its own. */
  icon: LucideIcon;
  sheetTitle: string;
  sheetDescription: string;
  /** Heading above the pickable list inside the sheet. */
  availableTitle: string;
  available: T[];
  attachedIds: string[];
  loading?: boolean;
  /** Shown inside the sheet when nothing can be picked. */
  emptyTitle: string;
  emptyHint?: string;
  /** The footer link to where these are managed. */
  manageText?: string;
  manageHref?: string;
  onAdd: (item: T) => void;
  onRemove: (item: T) => void;
  error?: string | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  triggerComponent: ReactNode;
  /** A logo for the row's tile, in place of the section glyph. */
  extractIconSrc?: (item: T) => string | null | undefined;
  /** The item's own avatar on its row, 32px, in place of the tile. */
  renderAvatar?: (item: T) => ReactNode;
};

/**
 * The picker the agent form uses, in a side sheet: every available item, with
 * the attached ones ticked; ticking writes through `onAdd` / `onRemove`.
 */
export function AttachmentPickerSheet<T extends AttachmentItem>({
  icon: Icon,
  sheetTitle,
  sheetDescription,
  availableTitle,
  available,
  attachedIds,
  loading = false,
  emptyTitle,
  emptyHint,
  manageText,
  manageHref,
  onAdd,
  onRemove,
  error,
  open,
  onOpenChange,
  triggerComponent,
  extractIconSrc,
  renderAvatar,
}: AttachmentPickerSheetProps<T>) {
  const [query, setQuery] = useState("");

  return (
    <ConfigSheet
      title={sheetTitle}
      description={sheetDescription}
      triggerComponent={triggerComponent}
      open={open}
      onOpenChange={(next) => {
        if (!next) setQuery("");
        onOpenChange(next);
      }}
      panel
    >
      <PickerPanel
        title={sheetTitle}
        description={sheetDescription}
        onSearch={setQuery}
        manageText={manageText}
        manageHref={manageHref}
      >
        {error && (
          <div className="px-5 pb-2">
            <FormError>{error}</FormError>
          </div>
        )}
        <ResourcePickerList
          query={query}
          heading={availableTitle}
          items={available}
          selectedIds={attachedIds}
          onAdd={onAdd}
          onRemove={onRemove}
          extractTitle={(item) => item.name}
          extractSubtitle={(item) => item.description}
          extractIcon={() => <Icon strokeWidth={1.85} />}
          extractIconSrc={extractIconSrc}
          renderAvatar={renderAvatar}
          loading={loading}
          failed={false}
          onRefresh={() => undefined}
          emptyTitle={emptyTitle}
          emptyHint={emptyHint}
        />
      </PickerPanel>
    </ConfigSheet>
  );
}

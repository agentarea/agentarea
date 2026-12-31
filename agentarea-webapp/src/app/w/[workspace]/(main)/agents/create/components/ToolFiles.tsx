import { useState } from "react";
import { useTranslations } from "next-intl";
import { Folder, FolderOpen, Plus, Trash2 } from "lucide-react";
import type { UseFormSetValue } from "react-hook-form";
import type { CodeToolFile } from "@/api/client/types.gen";
import { FileTypeIcon } from "@/components/Chat/utils/fileIcon";
import FormLabel from "@/components/FormLabel/FormLabel";
import { FilePickerPanel } from "@/components/ResourcePicker/FilePickerPanel";
import { Button } from "@/components/ui/button";
import { SegmentedControl } from "@/components/ui/segmented-control";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Sheet, SheetContent, SheetTrigger } from "@/components/ui/sheet";
import { useAttachableResources } from "@/hooks/use-attachable-resources";
import type { AgentFormValues } from "../types";
import {
  ALL_FILES,
  reachedFiles,
  reachesAllFiles,
  withFile,
  withoutFile,
} from "../utils/toolFiles";
import { SelectedItemRow, SelectedItems } from "./SelectedItemRow";

type FilesProps = {
  files: CodeToolFile[];
  onChange: (files: CodeToolFile[]) => void;
};

/** The workspace's files, loaded once the sheet is open. */
function FilesPicker({ files, onChange }: FilesProps) {
  const t = useTranslations("AgentsPage.create.toolFiles");
  const resources = useAttachableResources({ withFiles: true });
  const paths = resources.files.map((file) => file.path);
  const reached = reachedFiles(files, paths);
  return (
    <FilePickerPanel
      title={t("pickTitle")}
      description={t("pickHint")}
      files={resources.files}
      selected={reached}
      onChange={(next) =>
        onChange(
          [
            ...reached
              .filter((path) => !next.includes(path))
              .map((path) => ({ path, on: false })),
            ...next
              .filter((path) => !reached.includes(path))
              .map((path) => ({ path, on: true })),
          ].reduce(
            (given, { path, on }) =>
              on ? withFile(given, path) : withoutFile(given, path, paths),
            files
          )
        )
      }
      onCheckFolder={(folder, on) =>
        onChange(
          on
            ? withFile(files, `${folder}/`)
            : withoutFile(files, `${folder}/`, paths)
        )
      }
      loading={resources.loading}
      failed={resources.failed.includes("files")}
      onRefresh={resources.refresh}
    />
  );
}

/** Which of the workspace's files the agent reaches: every one, or a chosen few. */
export function ToolFiles({
  index,
  value,
  setValue,
}: {
  index: number;
  value: CodeToolFile[] | null | undefined;
  setValue: UseFormSetValue<AgentFormValues>;
}) {
  const t = useTranslations("AgentsPage.create.toolFiles");
  const [open, setOpen] = useState(false);
  const all = reachesAllFiles(value);
  const files = all ? [] : (value ?? []);
  const onChange = (next: CodeToolFile[]) =>
    setValue(`tools_config.builtin_tools.${index}.files`, next, {
      shouldDirty: true,
    });

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <FormLabel icon={FolderOpen}>{t("label")}</FormLabel>
        <SegmentedControl
          layoutId={`tool-files-${index}`}
          value={all ? "all" : "chosen"}
          onChange={(mode) => onChange(mode === "all" ? ALL_FILES : [])}
          items={[
            { value: "all", label: t("all") },
            { value: "chosen", label: t("chosen") },
          ]}
        />
      </div>
      {!all && (
        <>
          <SelectedItems count={files.length} empty={t("pickAtLeastOne")}>
            {files.map((file) => (
              <SelectedItemRow
                key={file.path}
                avatar={
                  <span className="grid h-6 w-6 place-items-center">
                    {file.path.endsWith("/") ? (
                      <Folder className="h-4 w-4 text-muted-foreground" />
                    ) : (
                      <FileTypeIcon name={file.path} className="h-4 w-4" />
                    )}
                  </span>
                }
                title={
                  <span className="break-all">
                    {file.path === "/" ? t("everything") : file.path}
                  </span>
                }
                end={
                  <div className="flex items-center gap-1">
                    <Select
                      value={file.access ?? "read"}
                      onValueChange={(access: "read" | "write") =>
                        onChange(
                          files.map((other) =>
                            other === file ? { ...file, access } : other
                          )
                        )
                      }
                    >
                      <SelectTrigger
                        className="h-7 w-[150px] text-caption"
                        aria-label={t("access", { path: file.path })}
                      >
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="read">{t("read")}</SelectItem>
                        <SelectItem value="write">{t("write")}</SelectItem>
                      </SelectContent>
                    </Select>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      className="h-7 w-7 text-muted-foreground"
                      aria-label={t("remove", { path: file.path })}
                      onClick={() =>
                        onChange(files.filter((other) => other !== file))
                      }
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                }
              />
            ))}
          </SelectedItems>
          <Sheet open={open} onOpenChange={setOpen}>
            <SheetTrigger asChild>
              <Button type="button" variant="outline" size="sm">
                <Plus />
                {t("pick")}
              </Button>
            </SheetTrigger>
            {/* Sized like the task composer's attach sheet, which it mirrors. */}
            <SheetContent
              side="right"
              hideOverlay
              className="flex flex-col gap-0 overflow-hidden p-0 sm:w-[420px] sm:max-w-[420px]"
            >
              <FilesPicker files={files} onChange={onChange} />
            </SheetContent>
          </Sheet>
        </>
      )}
    </div>
  );
}

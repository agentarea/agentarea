"use client";

import { useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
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

/** Ask for a folder's (or a new file's) name and create it inside `parent`.
 *
 * The name is checked here (no slashes or control characters, nothing already
 * at that path); `onCreate` does the creating and answers an error message to
 * show, or null once the folder exists. */
export function NewFolderDialog({
  kind = "folder",
  open,
  onOpenChange,
  parent,
  parentLabel,
  exists,
  onCreate,
}: {
  /** What is being created: the dialog's wording and the name it starts with. */
  kind?: "folder" | "file";
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The folder it goes in; "" is the root. */
  parent: string;
  /** How the parent is named in the dialog. */
  parentLabel: string;
  /** Whether a file or folder already sits at this path. */
  exists: (path: string) => boolean;
  onCreate: (path: string) => Promise<string | null>;
}) {
  const t = useTranslations("FilesPage");
  const startName = kind === "file" ? "Untitled.md" : "";
  const [name, setName] = useState(startName);
  const [error, setError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const trimmed = name.trim();
    if (
      !trimmed ||
      trimmed === "." ||
      trimmed === ".." ||
      /[/\\\x00-\x1f\x7f]/.test(trimmed)
    ) {
      setError(t("invalidFolderName"));
      return;
    }
    const path = [parent, trimmed].filter(Boolean).join("/");
    if (exists(path)) {
      setError(t("folderExists"));
      return;
    }
    setCreating(true);
    setError(null);
    try {
      const failed = await onCreate(path);
      if (failed) {
        setError(failed);
        return;
      }
      setName(startName);
      onOpenChange(false);
    } finally {
      setCreating(false);
    }
  };

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (creating) return;
        if (!next) {
          setName(startName);
          setError(null);
        }
        onOpenChange(next);
      }}
    >
      <DialogContent>
        <form onSubmit={submit} className="space-y-4">
          <DialogHeader>
            <DialogTitle>
              {kind === "file" ? t("newFile") : t("newFolder")}
            </DialogTitle>
            <DialogDescription className="break-all">
              {t("createIn", { path: parentLabel })}
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-2">
            <Label htmlFor="folder-name">
              {kind === "file" ? t("fileName") : t("folderName")}
            </Label>
            <Input
              id="folder-name"
              autoFocus
              autoComplete="off"
              value={name}
              disabled={creating}
              onChange={(event) => {
                setName(event.target.value);
                setError(null);
              }}
              aria-invalid={Boolean(error)}
              aria-describedby={error ? "folder-error" : undefined}
            />
            {error && (
              <p
                id="folder-error"
                role="alert"
                className="text-body text-destructive"
              >
                {error}
              </p>
            )}
          </div>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              disabled={creating}
              onClick={() => onOpenChange(false)}
            >
              {t("cancel")}
            </Button>
            <Button type="submit" isLoading={creating} disabled={!name.trim()}>
              {kind === "file" ? t("createFile") : t("createFolder")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

/** Whether a file or folder of the listing sits at `path`. */
export function pathTaken(
  files: { path: string }[],
  directories: string[],
  path: string
): boolean {
  return (
    files.some(
      (file) => file.path === path || file.path.startsWith(`${path}/`)
    ) ||
    directories.some(
      (directory) =>
        directory.replace(/\/$/, "") === path ||
        directory.startsWith(`${path}/`)
    )
  );
}

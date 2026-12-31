"use client";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type ChangeEvent,
} from "react";
import { useTranslations } from "next-intl";
import { useSearchParams } from "next/navigation";
import { ChevronDown, FolderUp, Upload } from "lucide-react";
import type { WorkspaceFileListResponse } from "@/api/client/types.gen";
import BaseModal from "@/components/BaseModal";
import ContentBlock from "@/components/ContentBlock";
import {
  FileBrowser,
  type FileBrowserState,
  type RenameFileFn,
  type RestoreVersionFn,
  type SaveFileFn,
} from "@/components/files/file-browser";
import { retitledPath, untitledPath } from "@/components/files/file-name";
import type { BrowsedFile, FolderLabels } from "@/components/files/file-tree";
import {
  NewFolderDialog,
  pathTaken,
} from "@/components/files/new-folder-dialog";
import { PageActions } from "@/components/files/page-actions";
import { openTab, renameTab } from "@/components/files/tab-state";
import { useFileTabs } from "@/components/files/use-file-tabs";
import FormError from "@/components/FormError";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { apiErrorMessage, formatApiError } from "@/lib/api-errors";
import { apiProxyUrl } from "@/lib/api-proxy-url";
import type { DroppedFile } from "@/lib/file-drop";
import { uploadAll } from "@/lib/presigned-upload";
import {
  createWorkspaceDirectoryAction,
  deleteWorkspaceFileAction,
  downloadWorkspaceFileAction,
  listWorkspaceFilesAction,
  moveWorkspaceFileAction,
  planWorkspaceUploadsAction,
  restoreWorkspaceFileAction,
  workspaceFileHistoryAction,
} from "@/lib/server-actions";

export default function WorkspaceFilesClient({
  initialData,
  initialLoadError = null,
  folderLabels,
}: {
  initialData: WorkspaceFileListResponse;
  initialLoadError?: string | null;
  folderLabels?: FolderLabels;
}) {
  const t = useTranslations("FilesPage");
  const router = useWorkspaceRouter();
  const searchParams = useSearchParams();
  const currentFolder = searchParams.get("folder") || "";
  const fileInputRef = useRef<HTMLInputElement>(null);
  const folderInputRef = useRef<HTMLInputElement>(null);
  const uploadFolderRef = useRef("");
  const [files, setFiles] = useState<BrowsedFile[]>(initialData.files);
  const [directories, setDirectories] = useState<string[]>(
    initialData.directories ?? []
  );
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(initialLoadError);
  const [truncated, setTruncated] = useState(Boolean(initialData.truncated));
  const [uploading, setUploading] = useState(false);
  const [moving, setMoving] = useState(false);
  const [folderDialog, setFolderDialog] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);
  const [pendingDelete, setPendingDelete] = useState<BrowsedFile | null>(null);

  const fetchFiles = useCallback(async () => {
    setLoadError(null);
    try {
      const result = await listWorkspaceFilesAction();
      if (result.error || !result.data) {
        setLoadError(apiErrorMessage(result, t("loadFailed")));
        return;
      }
      setFiles(result.data.files);
      setDirectories(result.data.directories ?? []);
      setTruncated(Boolean(result.data.truncated));
    } catch (err) {
      console.error("Failed to load workspace files", err);
      setLoadError(`${t("loadFailed")}: ${formatApiError(err)}`);
    } finally {
      setLoading(false);
    }
  }, [t]);
  // The folder stays in the URL — it is a place, and the back button should
  // walk it. The open tabs do not: they are remembered per browser instead, so
  // the address bar holds one short link however many files are open.
  const linkedFile = useRef(searchParams.get("file"));
  const [tabs, setTabs] = useFileTabs("workspace", linkedFile.current);
  const browserState: FileBrowserState = { folder: currentFolder, tabs };
  const setBrowserState = useCallback(
    (next: FileBrowserState) => {
      setTabs(next.tabs);
      if (next.folder === currentFolder) return;
      const params = new URLSearchParams(searchParams.toString());
      if (next.folder) params.set("folder", next.folder);
      else params.delete("folder");
      router.push(`/files${params.size ? `?${params}` : ""}`, {
        scroll: false,
      });
    },
    [currentFolder, router, searchParams, setTabs]
  );
  // A link naming a file has done its job once that file is a tab; leaving it
  // in the address bar would reopen it on every later reload.
  useEffect(() => {
    if (!searchParams.has("file")) return;
    const params = new URLSearchParams(searchParams.toString());
    params.delete("file");
    router.replace(`/files${params.size ? `?${params}` : ""}`, {
      scroll: false,
    });
  }, [searchParams, router]);

  const chooseUpload = (folder: boolean) => {
    uploadFolderRef.current = currentFolder;
    (folder ? folderInputRef : fileInputRef).current?.click();
  };
  const openNewFolder = () => setFolderDialog(true);
  const uploadFiles = useCallback(
    async (selected: DroppedFile[], destination: string) => {
      if (!selected.length) return;
      setUploading(true);
      setActionError(null);
      try {
        const failed = await uploadAll(
          selected.map(({ file, relativePath }) => ({
            file,
            label: relativePath,
            path: [destination, relativePath].filter(Boolean).join("/"),
          })),
          planWorkspaceUploadsAction,
          formatApiError
        );
        if (failed.length)
          setActionError(
            `${t("uploadFailed")}: ${t("uploadFailedDescription", {
              count: failed.length,
              total: selected.length,
              names: failed.join(", "),
            })}`
          );
        await fetchFiles();
      } finally {
        setUploading(false);
      }
    },
    [fetchFiles, t]
  );
  const handleUpload = async (event: ChangeEvent<HTMLInputElement>) => {
    const input = event.target;
    // A folder upload reports each file's path within it; a file upload does not.
    const selected = Array.from(input.files ?? []).map((file) => ({
      file,
      relativePath: file.webkitRelativePath || file.name,
    }));
    try {
      await uploadFiles(selected, uploadFolderRef.current);
    } finally {
      input.value = "";
    }
  };

  const handleMove = useCallback(
    async (source: string, destinationFolder: string) => {
      const name = source.split("/").filter(Boolean).pop() ?? source;
      const destination = [destinationFolder, name].filter(Boolean).join("/");
      if (destination === source) return;
      setMoving(true);
      setActionError(null);
      try {
        const result = await moveWorkspaceFileAction(source, destination);
        if (result.error) {
          setActionError(apiErrorMessage(result, t("moveFailed", { name })));
          return;
        }
        await fetchFiles();
      } catch (err) {
        console.error("Failed to move workspace file", err);
        setActionError(`${t("moveFailed", { name })}: ${formatApiError(err)}`);
      } finally {
        setMoving(false);
      }
    },
    [fetchFiles, t]
  );

  // A text file's new contents go up like any upload, over the old version.
  const saveText = async (path: string, text: string) => {
    const name = path.split("/").pop() || path;
    const failed = await uploadAll(
      [
        {
          file: new File([text], name, { type: "text/plain" }),
          path,
          label: name,
        },
      ],
      planWorkspaceUploadsAction,
      formatApiError
    );
    if (failed.length) return t("saveFailed", { name: failed.join(", ") });
    await fetchFiles();
    return null;
  };
  const saveFile: SaveFileFn = async (file, text) => {
    const failed = await saveText(file.path, text);
    if (failed) throw new Error(failed);
  };
  const restoreVersion: RestoreVersionFn = async (previousPath) => {
    const result = await restoreWorkspaceFileAction(previousPath);
    if (result.error) {
      throw new Error(apiErrorMessage(result, t("restoreFailed")));
    }
    await fetchFiles();
  };

  // A note is renamed from its name in the header: a move to the same folder.
  const renameFile: RenameFileFn = async (file, title) => {
    const path = retitledPath(file.path, title);
    if (!path) return;
    const name = path.split("/").pop() ?? path;
    if (files.some((other) => other.path === path)) {
      throw new Error(t("folderExists"));
    }
    const result = await moveWorkspaceFileAction(file.path, path);
    if (result.error) {
      throw new Error(apiErrorMessage(result, t("moveFailed", { name })));
    }
    const listed = await listWorkspaceFilesAction();
    if (listed.error || !listed.data) {
      throw new Error(apiErrorMessage(listed, t("loadFailed")));
    }
    // The listing and the tab change together: a listing without the old
    // path would otherwise close its tab before it points at the new one.
    setFiles(listed.data.files);
    setDirectories(listed.data.directories ?? []);
    setTruncated(Boolean(listed.data.truncated));
    setTabs(renameTab(tabs, file.path, path));
  };
  // As in a notes app: a new note is made at once as "Untitled", its name
  // selected in the header to be typed over.
  const newFile = async () => {
    setActionError(null);
    const path = untitledPath(
      currentFolder,
      t("untitled"),
      files.map((file) => file.path)
    );
    const failed = await saveText(path, "");
    if (failed) {
      setActionError(failed);
      return;
    }
    setTabs(openTab(tabs, path));
  };
  const createFolder = async (path: string): Promise<string | null> => {
    setActionError(null);
    try {
      const result = await createWorkspaceDirectoryAction({ path });
      if (result.error || !result.data) {
        return apiErrorMessage(result, t("createFailed"));
      }
      const created = result.data.path;
      setDirectories((previous) => [...new Set([...previous, created])]);
      await fetchFiles();
      return null;
    } catch (err) {
      console.error("Failed to create workspace folder", err);
      return `${t("createFailed")}: ${formatApiError(err)}`;
    }
  };

  const handleDelete = async () => {
    if (!pendingDelete) return;
    setActionError(null);
    try {
      const result = await deleteWorkspaceFileAction(pendingDelete.path);
      if (result.error) {
        setActionError(apiErrorMessage(result, t("deleteFailed")));
        return;
      }
      await fetchFiles();
    } catch (err) {
      console.error("Failed to delete workspace file", err);
      setActionError(`${t("deleteFailed")}: ${formatApiError(err)}`);
    }
  };
  const fetchUrl = useCallback(async (path: string) => {
    const result = await downloadWorkspaceFileAction(path);
    return {
      ...result,
      data: result.data?.url ? apiProxyUrl(result.data.url) : null,
    };
  }, []);
  const fetchHistory = useCallback(async (path: string) => {
    const result = await workspaceFileHistoryAction(path);
    return { ...result, data: result.data?.events };
  }, []);

  return (
    <ContentBlock
      header={{
        breadcrumb: [{ label: t("title") }],
        // The page's primary action sits in the header, like every other
        // list page; FileBrowser's own action bar stays for the embedded
        // task / project file views.
        controls: (
          <div className="flex shrink-0 items-center">
            <Button
              size="xs"
              className="rounded-r-none"
              disabled={loading || Boolean(loadError)}
              isLoading={uploading}
              onClick={() => chooseUpload(false)}
            >
              {!uploading && <Upload />}
              {uploading ? t("uploading") : t("uploadFiles")}
            </Button>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  size="xs"
                  className="rounded-l-none border-l border-primary-foreground/25"
                  disabled={loading || uploading || Boolean(loadError)}
                  aria-label={t("uploadOptions")}
                >
                  <ChevronDown />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem onSelect={() => chooseUpload(false)}>
                  <Upload className="mr-2 h-4 w-4" />
                  {t("uploadFiles")}
                </DropdownMenuItem>
                <DropdownMenuItem onSelect={() => chooseUpload(true)}>
                  <FolderUp className="mr-2 h-4 w-4" />
                  {t("uploadFolder")}
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        ),
      }}
      className="min-h-0 overflow-hidden p-0"
    >
      {actionError && <FormError className="m-3 mb-0">{actionError}</FormError>}
      {truncated && !loadError && (
        <Alert className="m-3 mb-0 w-auto">{t("truncated")}</Alert>
      )}
      <FileBrowser
        files={files}
        directories={directories}
        state={browserState}
        onChange={setBrowserState}
        loading={loading}
        error={loadError}
        onRetry={() => {
          setActionError(null);
          setLoading(true);
          void fetchFiles();
        }}
        onDelete={setPendingDelete}
        fetchUrl={fetchUrl}
        fetchHistory={fetchHistory}
        onUploadFiles={uploadFiles}
        onMove={handleMove}
        onBrowseFiles={() => chooseUpload(false)}
        onBrowseFolder={() => chooseUpload(true)}
        onNewFolder={openNewFolder}
        onNewFile={() => void newFile()}
        onSave={saveFile}
        onRename={renameFile}
        onRestore={restoreVersion}
        pageActions={(path) => <PageActions path={path} />}
        busy={uploading || moving}
        folderLabels={folderLabels}
      />
      <input
        ref={fileInputRef}
        type="file"
        multiple
        className="hidden"
        aria-label={t("uploadFiles")}
        onChange={handleUpload}
      />
      <input
        ref={folderInputRef}
        type="file"
        multiple
        className="hidden"
        aria-label={t("uploadFolder")}
        onChange={handleUpload}
        {...({ webkitdirectory: "", directory: "" } as Record<string, string>)}
      />
      <BaseModal
        type="delete"
        title={t("deleteFile", { name: pendingDelete?.path ?? "" })}
        description={t("confirmDelete", { name: pendingDelete?.path ?? "" })}
        onConfirm={handleDelete}
        open={pendingDelete !== null}
        onOpenChange={(open) => {
          if (!open) setPendingDelete(null);
        }}
      />
      <NewFolderDialog
        open={folderDialog}
        onOpenChange={setFolderDialog}
        parent={currentFolder}
        parentLabel={currentFolder || t("allFiles")}
        exists={(path) => pathTaken(files, directories, path)}
        onCreate={createFolder}
      />
    </ContentBlock>
  );
}

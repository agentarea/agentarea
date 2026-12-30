"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { useParams, useSearchParams } from "next/navigation";
import {
  FileBrowser,
  useFileBrowserState,
  type BrowsedFile,
  type RenameFileFn,
  type RestoreVersionFn,
  type SaveFileFn,
} from "@/components/files/file-browser";
import { retitledPath, untitledPath } from "@/components/files/file-name";
import {
  NewFolderDialog,
  pathTaken,
} from "@/components/files/new-folder-dialog";
import { openTab, renameTab } from "@/components/files/tab-state";
import FormError from "@/components/FormError";
import { Skeleton } from "@/components/ui/skeleton";
import { useViewerCapabilities } from "@/components/ViewerCapabilities";
import { apiErrorMessage, formatApiError } from "@/lib/api-errors";
import { apiProxyUrl } from "@/lib/api-proxy-url";
import type { DroppedFile } from "@/lib/file-drop";
import { uploadAll } from "@/lib/presigned-upload";
import {
  createProjectDirectoryAction,
  downloadProjectFileAction,
  listProjectFilesAction,
  moveWorkspaceFileAction,
  planProjectUploadsAction,
  restoreWorkspaceFileAction,
  workspaceFileHistoryAction,
} from "@/lib/server-actions";
import { useProjectAccess } from "../components/ProjectAccess";

export default function ProjectFilesPage() {
  const params = useParams();
  const projectId = params.id as string;
  const t = useTranslations("ProjectFilesPage");
  const tFiles = useTranslations("FilesPage");
  const { canWrite } = useProjectAccess();
  // File history is a workspace route a folder guest cannot read yet.
  const historyReadable = useViewerCapabilities().access !== "selected";
  const fileInputRef = useRef<HTMLInputElement>(null);

  const [files, setFiles] = useState<BrowsedFile[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);
  const [uploadError, setUploadError] = useState<string | null>(null);
  // Folders the project lists by themselves, empty ones included.
  const [directories, setDirectories] = useState<string[]>([]);
  const [folderDialog, setFolderDialog] = useState(false);
  const [fileDialog, setFileDialog] = useState(false);
  // `?file=` is a link to one file, e.g. from the overview or an app.
  const linkedFile = useSearchParams().get("file");
  const [browserState, setBrowserState] = useFileBrowserState(
    `project:${projectId}`,
    linkedFile
  );

  const fetchFiles = useCallback(async () => {
    setLoadError(null);
    try {
      const result = await listProjectFilesAction(projectId);
      if (result.error) {
        setLoadError(apiErrorMessage(result, t("loadFailed")));
        return;
      }
      setFiles(result.data?.files ?? []);
      setDirectories(result.data?.directories ?? []);
    } catch (err) {
      console.error("Failed to load project files", err);
      setLoadError(`${t("loadFailed")}: ${formatApiError(err)}`);
    }
  }, [projectId, t]);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      await fetchFiles();
    } finally {
      setLoading(false);
    }
  }, [fetchFiles]);

  useEffect(() => {
    void load();
  }, [load]);

  // Every way a file arrives: the upload button, a drop from the desktop, a
  // new file, a save. Each goes up through the project's own upload plan.
  const uploadFiles = useCallback(
    async (items: { file: Blob; path: string; label: string }[]) => {
      if (!items.length) return [];
      setUploading(true);
      setUploadError(null);
      try {
        const failed = await uploadAll(
          items,
          (entries) => planProjectUploadsAction(projectId, entries),
          formatApiError
        );
        await fetchFiles();
        return failed;
      } finally {
        setUploading(false);
      }
    },
    [projectId, fetchFiles]
  );
  const uploadDropped = async (dropped: DroppedFile[], destination: string) => {
    const failed = await uploadFiles(
      dropped.map(({ file, relativePath }) => ({
        file,
        label: relativePath,
        path: [destination, relativePath].filter(Boolean).join("/"),
      }))
    );
    if (failed.length)
      setUploadError(t("uploadFailed", { name: failed.join(", ") }));
  };
  const handleUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const input = e.target;
    try {
      await uploadDropped(
        Array.from(input.files ?? []).map((file) => ({
          file,
          relativePath: file.name,
        })),
        browserState.folder
      );
    } finally {
      input.value = "";
    }
  };
  const saveText = async (path: string, text: string) => {
    const name = path.split("/").pop() || path;
    const failed = await uploadFiles([
      {
        file: new File([text], name, { type: "text/plain" }),
        path,
        label: name,
      },
    ]);
    return failed.length
      ? tFiles("saveFailed", { name: failed.join(", ") })
      : null;
  };
  const saveFile: SaveFileFn = async (file, text) => {
    const failed = await saveText(file.path, text);
    if (failed) throw new Error(failed);
  };

  const createFolder = async (path: string): Promise<string | null> => {
    try {
      const result = await createProjectDirectoryAction(projectId, { path });
      if (result.error || !result.data) {
        return apiErrorMessage(result, tFiles("createFailed"));
      }
      await fetchFiles();
      setBrowserState({ ...browserState, folder: path });
      return null;
    } catch (err) {
      console.error("Failed to create project folder", err);
      return `${tFiles("createFailed")}: ${formatApiError(err)}`;
    }
  };

  const restoreVersion: RestoreVersionFn = async (previousPath) => {
    const result = await restoreWorkspaceFileAction(previousPath);
    if (result.error) {
      throw new Error(apiErrorMessage(result, tFiles("restoreFailed")));
    }
    await fetchFiles();
  };

  // A note is renamed from its name in the header, through the same workspace
  // store a move uses; a folder guest cannot reach it yet.
  const canRename = canWrite && historyReadable;
  const renameFile: RenameFileFn = async (file, title) => {
    const path = retitledPath(file.path, title);
    if (!path) return;
    const name = path.split("/").pop() ?? path;
    if (files.some((other) => other.path === path)) {
      throw new Error(tFiles("folderExists"));
    }
    const result = await moveWorkspaceFileAction(
      `projects/${projectId}/${file.path}`,
      `projects/${projectId}/${path}`
    );
    if (result.error) {
      throw new Error(apiErrorMessage(result, tFiles("moveFailed", { name })));
    }
    const listed = await listProjectFilesAction(projectId);
    if (listed.error) throw new Error(apiErrorMessage(listed, t("loadFailed")));
    // The listing and the tab change together: a listing without the old
    // path would otherwise close its tab before it points at the new one.
    setFiles(listed.data?.files ?? []);
    setDirectories(listed.data?.directories ?? []);
    setBrowserState({
      ...browserState,
      tabs: renameTab(browserState.tabs, file.path, path),
    });
  };

  // As in a notes app: a new note is made at once as "Untitled", its name
  // selected in the header to be typed over. Without renaming, ask first.
  const newFile = async () => {
    if (!canRename) {
      setFileDialog(true);
      return;
    }
    const path = untitledPath(
      browserState.folder,
      tFiles("untitled"),
      files.map((file) => file.path)
    );
    const failed = await saveText(path, "");
    if (failed) {
      setUploadError(failed);
      return;
    }
    setBrowserState({
      ...browserState,
      tabs: openTab(browserState.tabs, path),
    });
  };

  // A project's files sit under projects/<id>/ in the workspace store, so a
  // member who reads the workspace's files moves them there; a folder guest
  // cannot, and gets no drag-to-move.
  const moveFile = async (source: string, destinationFolder: string) => {
    const name = source.split("/").filter(Boolean).pop() ?? source;
    const destination = [destinationFolder, name].filter(Boolean).join("/");
    if (destination === source) return;
    setUploadError(null);
    try {
      const result = await moveWorkspaceFileAction(
        `projects/${projectId}/${source}`,
        `projects/${projectId}/${destination}`
      );
      if (result.error) {
        setUploadError(apiErrorMessage(result, tFiles("moveFailed", { name })));
        return;
      }
      await fetchFiles();
    } catch (err) {
      console.error("Failed to move project file", err);
      setUploadError(
        `${tFiles("moveFailed", { name })}: ${formatApiError(err)}`
      );
    }
  };

  const fetchUrl = useCallback(
    async (path: string) => {
      const result = await downloadProjectFileAction(projectId, path);
      const fileData = result.data as { url?: string } | undefined;
      return {
        ...result,
        data: fileData?.url ? apiProxyUrl(fileData.url) : null,
      };
    },
    [projectId]
  );

  const fetchHistory = useCallback(
    async (path: string) => {
      const result = await workspaceFileHistoryAction(
        `projects/${projectId}/${path}`
      );
      return { ...result, data: result.data?.events };
    },
    [projectId]
  );

  if (loading) {
    return (
      <div className="flex h-[calc(100vh-8rem)] flex-col" aria-hidden="true">
        <div className="flex items-center justify-between border-b px-4 py-2">
          <Skeleton className="h-4 w-24" />
          <Skeleton className="h-7 w-28 rounded-md" />
        </div>
        <div className="flex-1 space-y-2 p-4">
          {Array.from({ length: 8 }).map((_, i) => (
            <div key={i} className="flex items-center gap-2">
              <Skeleton className="h-4 w-4 rounded-sm" />
              <Skeleton
                className="h-4"
                style={{ width: `${40 + ((i * 11) % 40)}%` }}
              />
            </div>
          ))}
        </div>
      </div>
    );
  }

  return (
    <>
      {uploadError && <FormError className="m-4 mb-0">{uploadError}</FormError>}
      <FileBrowser
        files={files}
        state={browserState}
        onChange={setBrowserState}
        fetchUrl={fetchUrl}
        fetchHistory={historyReadable ? fetchHistory : undefined}
        error={loadError}
        onRetry={() => void load()}
        directories={directories}
        busy={uploading}
        onNewFolder={canWrite ? () => setFolderDialog(true) : undefined}
        onNewFile={canWrite ? () => void newFile() : undefined}
        onSave={canWrite ? saveFile : undefined}
        onRename={canRename ? renameFile : undefined}
        onRestore={canRename ? restoreVersion : undefined}
        onUploadFiles={canWrite ? uploadDropped : undefined}
        onMove={canWrite && historyReadable ? moveFile : undefined}
        onBrowseFiles={
          canWrite ? () => fileInputRef.current?.click() : undefined
        }
        emptyMessage={t("empty")}
        className="h-[calc(100vh-8rem)]"
      />
      {canWrite && (
        <input
          ref={fileInputRef}
          type="file"
          multiple
          className="hidden"
          onChange={handleUpload}
        />
      )}
      <NewFolderDialog
        kind="file"
        open={fileDialog}
        onOpenChange={setFileDialog}
        parent={browserState.folder}
        parentLabel={browserState.folder || tFiles("allFiles")}
        exists={(path) => pathTaken(files, directories, path)}
        onCreate={async (path) => {
          const failed = await saveText(path, "");
          if (!failed)
            setBrowserState({
              ...browserState,
              tabs: openTab(browserState.tabs, path),
            });
          return failed;
        }}
      />
      <NewFolderDialog
        open={folderDialog}
        onOpenChange={setFolderDialog}
        parent={browserState.folder}
        parentLabel={browserState.folder || tFiles("allFiles")}
        exists={(path) => pathTaken(files, directories, path)}
        onCreate={createFolder}
      />
    </>
  );
}

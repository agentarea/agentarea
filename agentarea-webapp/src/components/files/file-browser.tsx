"use client";

import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { useTranslations } from "next-intl";
import {
  ChevronRight,
  FilePlus,
  FolderPlus,
  FolderTree,
  FolderUp,
  Plus,
  Upload,
} from "lucide-react";
import EmptyState from "@/components/EmptyState/EmptyState";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  ResizableHandle,
  ResizablePanel,
  ResizablePanelGroup,
} from "@/components/ui/resizable";
import { Tabs, TabsContent } from "@/components/ui/tabs";
import {
  TaskFileLinkContext,
  TaskFileOpenContext,
} from "@/lib/events/parts/TaskFileUrl";
import { type DroppedFile } from "@/lib/file-drop";
import { cn } from "@/lib/utils";
import { FileTabStrip } from "./file-tabs";
import {
  buildTree,
  FileTree,
  sortedChildren,
  type BrowsedFile,
  type FolderLabels,
  type TreeNode,
} from "./file-tree";
import {
  FileViewerContent,
  type FetchHistoryFn,
  type FetchUrlFn,
  type RenameFileFn,
  type RestoreVersionFn,
  type SaveFileFn,
} from "./file-viewer";
import { FolderTable } from "./folder-table";
import {
  closeTab,
  FOLDER_TAB,
  openTab,
  pruneTabs,
  showFolder,
  type TabState,
} from "./tab-state";
import { useFileTabs } from "./use-file-tabs";
import { useFolderDnd } from "./use-folder-dnd";

/** Where the browser is: the folder on screen and the open tabs.
 *
 * One value rather than two so a page storing it in the URL writes a single
 * entry per change — navigating into a folder also brings its listing forward,
 * and two separate writes in one tick would clobber each other. */
export interface FileBrowserState {
  /** The folder on screen; "" is the root. */
  folder: string;
  tabs: TabState;
}

const fileLink = (path: string) => `?file=${encodeURIComponent(path)}`;

export const initialBrowserState: FileBrowserState = {
  folder: "",
  tabs: { open: [], active: null },
};

/** Browse a set of files: a tree to navigate, then the folder and any open
 * files as tabs.
 *
 * One component serves the workspace, a project and a live task sandbox, so a
 * file looks and behaves the same wherever it is opened. Every write handler
 * is optional — a read-only surface simply omits it, and the matching
 * affordance disappears with it. */
export function FileBrowser({
  files,
  directories = [],
  state,
  onChange,
  fetchUrl,
  fetchHistory,
  loading = false,
  error = null,
  onRetry,
  busy,
  title,
  actions,
  toolbar,
  emptyMessage,
  onDelete,
  onUploadFiles,
  onMove,
  onNewFolder,
  onNewFile,
  onSave,
  onRename,
  onRestore,
  onBrowseFiles,
  onBrowseFolder,
  rootLabel,
  folderLabels,
  className,
  pageActions,
}: {
  files: BrowsedFile[];
  directories?: string[];
  /** Names for folders whose path segment is an id, e.g. a project's. */
  folderLabels?: FolderLabels;
  state: FileBrowserState;
  onChange: (state: FileBrowserState) => void;
  fetchUrl: FetchUrlFn;
  fetchHistory?: FetchHistoryFn;
  loading?: boolean;
  error?: string | null;
  onRetry?: () => void;
  /** Dims nothing, but tells assistive tech an upload or move is in flight. */
  busy?: boolean;
  /** Left side of the header row; omit for no header. */
  title?: ReactNode;
  /** Right side of the header row. */
  actions?: ReactNode;
  /** Controls beside the folder search, such as upload. */
  toolbar?: ReactNode;
  /** Replaces the stock description when the browser holds no files at all. */
  emptyMessage?: string;
  onDelete?: (file: BrowsedFile) => void;
  onUploadFiles?: (files: DroppedFile[], destination: string) => void;
  onMove?: (source: string, destination: string) => void;
  onNewFolder?: () => void;
  /** Starts a new text file in the folder on screen. */
  onNewFile?: () => void;
  /** Saves an edited text file; without it files are only viewed. */
  onSave?: SaveFileFn;
  /** Lets the name in a file's header rename it. */
  onRename?: RenameFileFn;
  /** Lets a file's history bring a replaced version back. */
  onRestore?: RestoreVersionFn;
  /** What else can be done with an HTML file, shown above it. */
  pageActions?: (path: string) => ReactNode;
  onBrowseFiles?: () => void;
  onBrowseFolder?: () => void;
  /** What the files are, above the tree; the workspace by default. */
  rootLabel?: string;
  className?: string;
}) {
  const t = useTranslations("FilesPage");
  const [search, setSearch] = useState("");
  const [showTree, setShowTree] = useState(false);
  // Where the last right-click landed, or null when no menu is open. Radix has
  // no context-menu primitive installed here, so the dropdown is anchored to a
  // zero-size element parked at those coordinates — which keeps its focus
  // trapping and keyboard navigation without pulling in another package.
  const [menuAt, setMenuAt] = useState<{ x: number; y: number } | null>(null);
  const { folder, tabs } = state;
  const setTabs = (next: TabState) => onChange({ folder, tabs: next });
  const dnd = useFolderDnd({ folder, onUploadFiles, onMove });

  const root = useMemo(
    () => buildTree(files, directories, folderLabels),
    [files, directories, folderLabels]
  );
  const current = folder
    .split("/")
    .filter(Boolean)
    .reduce<TreeNode | undefined>(
      (node, part) => node?.children.get(part),
      root
    );
  const entries = (current ? sortedChildren(current) : [])
    .filter((node) =>
      node.name.toLocaleLowerCase().includes(search.toLocaleLowerCase())
    )
    .map((node) => ({ ...node, id: node.path }));
  const folderName =
    folderLabels?.[folder] ||
    folder.split("/").filter(Boolean).at(-1) ||
    t("allFiles");
  // Decided over the whole listing rather than the folder on screen, so the
  // table keeps its columns while moving between folders.
  const hasDates = files.some((file) => Boolean(file.last_modified));
  const hasSizes = files.some((file) => typeof file.size === "number");
  const canCreate = Boolean(onNewFolder || onNewFile);
  // A tree with nothing in it and no way to add a folder is only an empty
  // column, so the listing takes the whole width instead.
  const hasTree = canCreate || files.length > 0 || directories.length > 0;
  // An empty writable folder turns its whole area into the upload affordance.
  // It then owns the drag feedback, so the pane-wide overlay stands down
  // rather than drawing a second dashed rectangle on top of it.
  const showUploadZone =
    !loading && !error && !entries.length && !search && Boolean(onBrowseFiles);

  // A tab whose file has been deleted or moved away must not linger pointing
  // at nothing. Skipped while the listing is unavailable, when every path
  // would look missing.
  useEffect(() => {
    if (loading || error) return;
    const next = pruneTabs(
      state.tabs,
      files.map((file) => file.path)
    );
    if (next !== state.tabs) onChange({ ...state, tabs: next });
  }, [files, loading, error, state, onChange]);

  const navigate = (path: string) => {
    setSearch("");
    setShowTree(false);
    // Stepping into a folder is a request to see it, so the listing comes
    // forward; whatever was open stays open behind it.
    onChange({ folder: path, tabs: showFolder(tabs) });
  };
  const open = (path: string) => setTabs(openTab(tabs, path));

  // A menu holds focus until it has closed, then gives it back to its
  // button: a dialog or field opened from an item would lose it, typing would
  // land on the button, and Enter would open the menu again. What an item
  // opens therefore waits for the menu to close and keeps focus off the button.
  const afterMenu = useRef<(() => void) | null>(null);
  const pick = (action: () => void) => () => {
    afterMenu.current = action;
  };
  const runAfterMenu = (event: Event) => {
    const action = afterMenu.current;
    if (!action) return;
    afterMenu.current = null;
    event.preventDefault();
    action();
  };

  const newItems = (
    <>
      {onNewFile && (
        <DropdownMenuItem onSelect={pick(onNewFile)}>
          <FilePlus className="mr-2 h-4 w-4" />
          {t("newFile")}
        </DropdownMenuItem>
      )}
      {onNewFolder && (
        <DropdownMenuItem onSelect={pick(onNewFolder)}>
          <FolderPlus className="mr-2 h-4 w-4" />
          {t("newFolder")}
        </DropdownMenuItem>
      )}
      {(onBrowseFiles || onBrowseFolder) && <DropdownMenuSeparator />}
      {onBrowseFiles && (
        <DropdownMenuItem onSelect={() => onBrowseFiles()}>
          <Upload className="mr-2 h-4 w-4" />
          {t("uploadFiles")}
        </DropdownMenuItem>
      )}
      {onBrowseFolder && (
        <DropdownMenuItem onSelect={() => onBrowseFolder()}>
          <FolderUp className="mr-2 h-4 w-4" />
          {t("uploadFolder")}
        </DropdownMenuItem>
      )}
    </>
  );

  return (
    <div
      className={cn(
        "flex h-full min-h-0 min-w-0 flex-col bg-background",
        className
      )}
      aria-label={t("fileManager")}
    >
      {(title || actions) && (
        <div className="flex shrink-0 items-center justify-between gap-3 border-b px-4 py-2">
          {title}
          {actions}
        </div>
      )}
      <ResizablePanelGroup
        direction="horizontal"
        className="min-h-0 min-w-0 flex-1"
      >
        {hasTree && (
          <ResizablePanel
            id="files-tree"
            order={1}
            defaultSize={22}
            minSize={12}
            maxSize={40}
            className={cn(
              "bg-muted/20",
              showTree ? "block" : "hidden md:block"
            )}
          >
            <aside
              aria-label={t("fileTree")}
              className="h-full overflow-auto p-2"
            >
              {rootLabel && (
                <p className="px-2 pb-1 pt-1 text-caption text-muted-foreground">
                  {rootLabel}
                </p>
              )}
              <FileTree
                files={files}
                directories={directories}
                selectedPath={tabs.active}
                onSelect={(file) => open(file.path)}
                selectedFolder={tabs.active ? undefined : folder}
                onSelectFolder={navigate}
                nodeProps={dnd.entryProps}
                folderLabels={folderLabels}
                className="border-0"
              />
              {canCreate && (
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <button
                      type="button"
                      className="mt-1 flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-body text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring"
                    >
                      <Plus className="h-4 w-4 shrink-0" />
                      {t("new")}
                    </button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent
                    align="start"
                    className="w-48"
                    onCloseAutoFocus={runAfterMenu}
                  >
                    {newItems}
                  </DropdownMenuContent>
                </DropdownMenu>
              )}
            </aside>
          </ResizablePanel>
        )}
        {hasTree && (
          <ResizableHandle
            withHandle
            className={cn(showTree ? "flex" : "hidden md:flex")}
          />
        )}
        <ResizablePanel
          id="files-content"
          order={2}
          minSize={30}
          className="flex min-h-0 min-w-0 flex-col"
        >
          <Tabs
            value={tabs.active ?? FOLDER_TAB}
            onValueChange={(value) =>
              setTabs(
                value === FOLDER_TAB ? showFolder(tabs) : openTab(tabs, value)
              )
            }
            className="flex min-h-0 flex-1 flex-col"
          >
            <div className="flex shrink-0 items-stretch border-b bg-muted/30">
              <Button
                size="icon"
                variant="ghost"
                className="size-11 md:size-9 shrink-0 rounded-none border-r md:hidden"
                aria-label={t("toggleTree")}
                aria-expanded={showTree}
                onClick={() => setShowTree(!showTree)}
              >
                <FolderTree />
              </Button>
              {tabs.open.length > 0 ? (
                <FileTabStrip
                  open={tabs.open}
                  active={tabs.active}
                  onClose={(path) => setTabs(closeTab(tabs, path))}
                />
              ) : (
                <FolderBreadcrumb
                  label={t("breadcrumb")}
                  rootLabel={rootLabel || t("allFiles")}
                  folder={folder}
                  folderLabels={folderLabels}
                  onNavigate={navigate}
                  targetProps={dnd.folderTarget}
                />
              )}
            </div>
            <TabsContent
              value={FOLDER_TAB}
              forceMount
              className={cn(
                "mt-0 min-h-0 focus-visible:ring-0",
                tabs.active === null ? "flex flex-1 flex-col" : "hidden"
              )}
            >
              <section
                {...dnd.paneProps}
                onDragOver={(event) => {
                  dnd.paneProps.onDragOver(event);
                  // A folder target stops the event before it gets here, so
                  // reaching this point means the cursor is over open space.
                  dnd.clearHover();
                }}
                onContextMenu={(event) => {
                  if (!canCreate) return;
                  event.preventDefault();
                  setMenuAt({ x: event.clientX, y: event.clientY });
                }}
                className="relative min-h-0 flex-1 overflow-auto p-4"
                aria-label={t("folderContents")}
                aria-busy={loading || busy}
              >
                {dnd.isDragging &&
                  dnd.hoveredFolder === null &&
                  !showUploadZone && (
                    <div className="pointer-events-none absolute inset-2 z-10 flex items-center justify-center rounded border-2 border-dashed border-primary bg-primary/5">
                      <p className="rounded bg-background px-3 py-1.5 text-body font-medium">
                        {t("dropToUpload", { path: folderName })}
                      </p>
                    </div>
                  )}
                {error ? (
                  // The same empty state as an empty folder, so a failed
                  // listing reads as the folder's state rather than a banner.
                  <div role="alert">
                    <EmptyState
                      variant="error"
                      title={t("listLoadFailed")}
                      description={error}
                      className="border-0 bg-transparent py-12 shadow-none"
                      action={
                        onRetry
                          ? { label: t("retry"), onClick: onRetry }
                          : undefined
                      }
                    />
                  </div>
                ) : (
                  <FolderTable
                    entries={entries}
                    search={search}
                    onSearchChange={setSearch}
                    onOpen={(entry) =>
                      entry.file ? open(entry.file.path) : navigate(entry.path)
                    }
                    onDelete={onDelete}
                    entryProps={dnd.entryProps}
                    loading={loading}
                    onBrowseFiles={onBrowseFiles}
                    showUploadZone={showUploadZone}
                    isDragging={dnd.isDragging}
                    emptyMessage={folder ? undefined : emptyMessage}
                    showModified={hasDates}
                    showSize={hasSizes}
                    toolbar={
                      canCreate || toolbar ? (
                        <>
                          {canCreate && (
                            <DropdownMenu>
                              <DropdownMenuTrigger asChild>
                                <Button
                                  size="sm"
                                  variant="outline"
                                  className="h-8 gap-1.5"
                                >
                                  <Plus className="h-4 w-4" />
                                  {t("new")}
                                </Button>
                              </DropdownMenuTrigger>
                              <DropdownMenuContent
                                align="end"
                                className="w-48"
                                onCloseAutoFocus={runAfterMenu}
                              >
                                {newItems}
                              </DropdownMenuContent>
                            </DropdownMenu>
                          )}
                          {toolbar}
                        </>
                      ) : undefined
                    }
                  />
                )}
              </section>
            </TabsContent>
            {/* No forceMount here, unlike the folder above: Radix drops the
                inactive ones, so a session with many tabs open holds one
                viewer and one file in memory rather than all of them. The
                cost is re-reading a file when its tab comes back. */}
            {tabs.open.map((path) => {
              const file = files.find((item) => item.path === path);
              return (
                <TabsContent
                  key={path}
                  value={path}
                  // The display class has to be conditional. Radix keeps an
                  // empty div for a tab it has shown before and marks it with
                  // the `hidden` attribute, but a `flex` class outranks
                  // `[hidden]` in Tailwind's cascade — a constant `flex` here
                  // leaves those empty panels visible, and `flex-1` then hands
                  // each of them an equal share of the height.
                  className={cn(
                    "mt-0 min-h-0 overflow-hidden focus-visible:ring-0",
                    path === tabs.active ? "flex flex-1" : "hidden"
                  )}
                >
                  {file && (
                    // A link in a document to another file of the browser
                    // opens that file in a tab here.
                    <TaskFileOpenContext.Provider value={open}>
                      <TaskFileLinkContext.Provider value={fileLink}>
                        <FileViewerContent
                          file={file}
                          fetchUrl={fetchUrl}
                          fetchHistory={fetchHistory}
                          onDelete={onDelete}
                          onSave={onSave}
                          onRename={onRename}
                          onRestore={onRestore}
                          pageActions={pageActions}
                        />
                      </TaskFileLinkContext.Provider>
                    </TaskFileOpenContext.Provider>
                  )}
                </TabsContent>
              );
            })}
          </Tabs>
        </ResizablePanel>
      </ResizablePanelGroup>
      <DropdownMenu
        open={menuAt !== null}
        onOpenChange={(isOpen) => {
          if (!isOpen) setMenuAt(null);
        }}
      >
        <DropdownMenuTrigger
          aria-hidden="true"
          tabIndex={-1}
          className="fixed h-0 w-0"
          style={{ left: menuAt?.x ?? 0, top: menuAt?.y ?? 0 }}
        />
        <DropdownMenuContent
          align="start"
          className="w-48"
          onCloseAutoFocus={runAfterMenu}
        >
          {newItems}
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  );
}

/** Where the folder on screen sits: the root, then each folder down to it.
 * Each step opens that folder and takes a drop, like a folder in the tree. */
function FolderBreadcrumb({
  label,
  rootLabel,
  folder,
  folderLabels,
  onNavigate,
  targetProps,
}: {
  label: string;
  rootLabel: string;
  folder: string;
  folderLabels?: FolderLabels;
  onNavigate: (path: string) => void;
  targetProps: (path: string) => object;
}) {
  const parts = folder.split("/").filter(Boolean);
  const steps = [
    { path: "", label: rootLabel },
    ...parts.map((part, i) => {
      const path = parts.slice(0, i + 1).join("/");
      return { path, label: folderLabels?.[path] || part };
    }),
  ];
  return (
    <nav
      aria-label={label}
      className="flex h-9 min-w-0 flex-1 items-center gap-1 overflow-x-auto px-3 text-body"
    >
      {steps.map((step, i) => {
        const last = i === steps.length - 1;
        return (
          <span key={step.path} className="flex shrink-0 items-center gap-1">
            {i > 0 && (
              <ChevronRight className="h-3.5 w-3.5 text-muted-foreground" />
            )}
            <button
              type="button"
              onClick={() => onNavigate(step.path)}
              aria-current={last ? "location" : undefined}
              {...targetProps(step.path)}
              className={cn(
                "max-w-[200px] truncate rounded px-1 py-0.5 hover:bg-muted",
                last ? "font-medium text-foreground" : "text-muted-foreground"
              )}
            >
              {step.label}
            </button>
          </span>
        );
      })}
    </nav>
  );
}

/** Hold the browser's position: the folder for this visit, the tabs for good.
 *
 * `surface` separates one set of tabs from another — a project's from another
 * project's, and both from the workspace. A page that also wants the folder in
 * its URL builds the same shape from search params instead. */
export function useFileBrowserState(
  surface: string,
  seed?: string | null
): [FileBrowserState, (next: FileBrowserState) => void] {
  const [folder, setFolder] = useState("");
  const [tabs, setTabs] = useFileTabs(surface, seed);
  const state = useMemo(() => ({ folder, tabs }), [folder, tabs]);
  const update = useCallback(
    (next: FileBrowserState) => {
      setFolder(next.folder);
      setTabs(next.tabs);
    },
    [setTabs]
  );
  return [state, update];
}

export type {
  BrowsedFile,
  FetchUrlFn,
  FetchHistoryFn,
  RenameFileFn,
  RestoreVersionFn,
  SaveFileFn,
};

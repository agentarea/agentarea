"use client";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { useFormatter, useNow, useTranslations } from "next-intl";
import dynamic from "next/dynamic";
import type JSZip from "jszip";
import {
  Bot,
  ChevronRight,
  Code,
  Download,
  History,
  Loader2,
  Pencil,
  Trash2,
  User,
  X,
} from "lucide-react";
import { FileTypeIcon } from "@/components/Chat/utils/fileIcon";
import CopyContentsButton from "@/components/CopyContentsButton";
import FormError from "@/components/FormError";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import {
  apiErrorMessage,
  formatApiError,
  type ApiResultLike,
} from "@/lib/api-errors";
import { cn } from "@/lib/utils";
import { parseUtcTimestamp } from "@/utils/dateUtils";
import {
  concatBytes,
  looksTextual,
  mediaKind,
  readProbe,
  type MediaKind,
} from "./content-sniff";
import { isZip, packageKind, type PackageKind } from "./file-kind";
import { fileTitle, retitledPath } from "./file-name";
import type { BrowsedFile } from "./file-tree";
import { HtmlPreview } from "./html-preview";
import {
  ArchivePreview,
  DocxPreview,
  SheetPreview,
  SlidesPreview,
} from "./package-preview";
import { TextPreview } from "./text-preview";

type ViewerKind = MediaKind | PackageKind | "text" | "binary";

function CenteredSpinner() {
  return (
    <div className="flex h-full items-center justify-center">
      <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
    </div>
  );
}

// The editor is a large bundle, fetched on the first edit.
const MarkdownEditor = dynamic(() => import("./markdown-editor"), {
  ssr: false,
  loading: CenteredSpinner,
});

const isMarkdown = (path: string) => /\.(md|markdown)$/i.test(path);

/**
 * A renamed file opens in a new tab under its new path; this carries over
 * that its title was left with Enter, so the cursor lands in the page.
 */
let focusPageOnOpen: string | null = null;

/**
 * The file's name where the path ends, editable in place: renaming takes the
 * name without its extension and happens once focus leaves; Escape puts the
 * name back.
 */
function FileTitle({
  path,
  label,
  autoFocus,
  onDone,
  onRename,
}: {
  path: string;
  label: string;
  /** A note just made: its name is selected, ready to be typed over. */
  autoFocus: boolean;
  /** Enter moves on to the page below. */
  onDone: () => void;
  /** Resolves to whether the file now has the typed title; `moveOn` asks for
   * the cursor in the page once it does. */
  onRename?: (title: string, moveOn: boolean) => Promise<boolean>;
}) {
  const [value, setValue] = useState(() => fileTitle(path));
  const [busy, setBusy] = useState(false);
  const discard = useRef(false);
  const advance = useRef(false);

  const commit = async () => {
    const moveOn = advance.current;
    advance.current = false;
    if (discard.current) {
      discard.current = false;
      setValue(fileTitle(path));
      return;
    }
    if (!onRename || value.trim() === fileTitle(path)) {
      setValue(fileTitle(path));
      if (moveOn) onDone();
      return;
    }
    setBusy(true);
    const renamed = await onRename(value.trim(), moveOn);
    setBusy(false);
    if (!renamed) setValue(fileTitle(path));
  };

  return (
    // The hidden copy of the value sizes the field to its text.
    <span
      data-value={value || " "}
      className="inline-grid min-w-0 max-w-full after:invisible after:col-start-1 after:row-start-1 after:overflow-hidden after:whitespace-pre after:px-1 after:content-[attr(data-value)]"
    >
      <input
        aria-label={label}
        value={value}
        readOnly={!onRename || busy}
        spellCheck={false}
        onChange={(event) => setValue(event.target.value)}
        onBlur={() => void commit()}
        autoFocus={autoFocus}
        onFocus={(event) => {
          if (autoFocus) event.currentTarget.select();
        }}
        onKeyDown={(event) => {
          if (event.key === "Enter") {
            event.preventDefault();
            advance.current = true;
            event.currentTarget.blur();
          } else if (event.key === "Escape") {
            discard.current = true;
            event.currentTarget.blur();
          }
        }}
        size={1}
        className="col-start-1 row-start-1 w-full min-w-0 rounded-sm bg-transparent px-1 font-medium text-foreground outline-none hover:bg-muted focus:bg-muted read-only:hover:bg-transparent read-only:cursor-default"
      />
    </span>
  );
}

function FileNameField(props: Parameters<typeof FileTitle>[0]) {
  const name = props.path.split("/").pop() ?? props.path;
  const extension = name.slice(fileTitle(props.path).length);
  return (
    <span className="flex min-w-0 items-baseline">
      <FileTitle {...props} />
      <span className="shrink-0 text-muted-foreground">{extension}</span>
    </span>
  );
}

/** An office file or archive bigger than this is offered as a download: it is
 * opened in the browser's memory, all of it. */
const MAX_PACKAGE_BYTES = 50 * 1024 * 1024;

type Inspected = {
  kind: ViewerKind;
  text: string | null;
  bytes: Uint8Array | null;
  zip: JSZip | null;
};

async function readRest(
  reader: ReadableStreamDefaultReader<Uint8Array>,
  chunks: Uint8Array[]
): Promise<Uint8Array | null> {
  let total = chunks.reduce((sum, chunk) => sum + chunk.length, 0);
  for (;;) {
    const { done, value } = await reader.read();
    if (done) return concatBytes(chunks);
    total += value.length;
    if (total > MAX_PACKAGE_BYTES) {
      await reader.cancel();
      return null;
    }
    chunks.push(value);
  }
}

/** A ZIP is a Word, Excel or PowerPoint file, or an archive, by what is in it. */
async function inspectPackage(
  reader: ReadableStreamDefaultReader<Uint8Array>,
  chunks: Uint8Array[],
  head: Uint8Array
): Promise<Omit<Inspected, "text"> | null> {
  if (isZip(head)) {
    const bytes = await readRest(reader, chunks);
    if (!bytes) return null;
    const { default: JSZipLib } = await import("jszip");
    const zip = await JSZipLib.loadAsync(bytes);
    return { kind: packageKind(Object.keys(zip.files)), bytes, zip };
  }
  return null;
}

/** Read the opening bytes, then either the rest or nothing more.
 *
 * Text is shown in full, so it is read to the end. A video is handed to the
 * browser as a URL, so the transfer is cancelled once the probe has answered
 * the question — no megabytes are pulled in only to be thrown away. */
async function inspect(
  response: Response,
  declared: string | null
): Promise<Inspected> {
  const none = { text: null, bytes: null, zip: null };
  const body = response.body;
  if (!body) return { kind: mediaKind(declared) ?? "binary", ...none };

  const reader = body.getReader();
  const chunks = await readProbe(reader);
  const head = concatBytes(chunks);

  if (!looksTextual(head)) {
    const media = mediaKind(declared);
    if (!media) {
      const found = await inspectPackage(reader, chunks, head);
      if (found) return { ...found, text: null };
    }
    await reader.cancel();
    return { kind: media ?? "binary", ...none };
  }
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    chunks.push(value);
  }
  return {
    kind: "text",
    ...none,
    text: new TextDecoder().decode(concatBytes(chunks)),
  };
}

/** A picture, a clip or a recording, played by the browser from its URL. */
export function MediaPreview({
  kind,
  url,
  name,
  className,
}: {
  kind: "image" | "video" | "audio";
  url: string;
  name: string;
  className?: string;
}) {
  if (kind === "image") {
    // Not next/image: the optimiser fetches the source from the server, where
    // it carries none of the viewer's cookies, so every workspace file comes
    // back a 401 and renders broken. These are private files behind auth, not
    // assets worth optimising.
    // eslint-disable-next-line @next/next/no-img-element
    return (
      <img src={url} alt={name} className={cn("object-contain", className)} />
    );
  }
  if (kind === "video") {
    return <video src={url} controls className={className} />;
  }
  return <audio src={url} controls className={className} />;
}

export type FetchUrlFn = (path: string) => Promise<ApiResultLike<string>>;
/** Writes a text file's whole contents; throws when the write fails. */
export type SaveFileFn = (file: BrowsedFile, text: string) => Promise<void>;
/** Renames a file to a new title in its folder; throws when that fails. */
export type RenameFileFn = (file: BrowsedFile, title: string) => Promise<void>;

export type ArtifactEvent = {
  action: string;
  actor_type: string;
  created_by: string;
  agent_id?: string | null;
  task_id?: string | null;
  created_at: string;
  actor_display_name?: string | null;
  /** Why the file changed, when whoever changed it said so. */
  reason?: string | null;
  /** The version this change replaced, still there to bring back. */
  previous_path?: string | null;
};

export type FetchHistoryFn = (
  path: string
) => Promise<ApiResultLike<ArtifactEvent[]>>;
/** Brings a replaced version of a file back; throws when that fails. */
export type RestoreVersionFn = (previousPath: string) => Promise<void>;

/** Actions the artifact audit log records. An action added to the backend and
 * not yet listed here shows its own verb rather than a missing-key label. */
const ACTION_KEYS: Record<string, string> = {
  created: "action.created",
  modified: "action.modified",
  deleted: "action.deleted",
  moved: "action.moved",
  archived: "action.archived",
  restored: "action.restored",
};

const UUID_PATTERN = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i;

function useProvenance(file: BrowsedFile, fetchHistory?: FetchHistoryFn) {
  const t = useTranslations("FilesPage");
  const [events, setEvents] = useState<ArtifactEvent[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(Boolean(fetchHistory));

  useEffect(() => {
    if (!fetchHistory) return;
    let cancelled = false;
    setEvents(null);
    setError(null);
    setLoading(true);
    (async () => {
      try {
        const result = await fetchHistory(file.path);
        if (cancelled) return;
        if (result.error || !result.data) {
          setError(apiErrorMessage(result, t("historyLoadFailed")));
        } else {
          // Newest first regardless of the order the endpoint happens to
          // return, so the summary line always names the most recent change.
          setEvents(
            [...result.data].sort((a, b) =>
              b.created_at.localeCompare(a.created_at)
            )
          );
        }
      } catch (err) {
        console.error("Failed to load file history", err);
        if (!cancelled) {
          setError(`${t("historyLoadFailed")}: ${formatApiError(err)}`);
        }
      }
      if (!cancelled) setLoading(false);
    })();
    return () => {
      cancelled = true;
    };
  }, [file.path, fetchHistory, t]);

  return { events, error, loading };
}

/** Who changed the file and when, newest first: a pane beside the preview,
 * opened from the header. */
function HistoryPanel({
  file,
  fetchHistory,
  onRestore,
  onClose,
}: {
  file: BrowsedFile;
  fetchHistory: FetchHistoryFn;
  onRestore?: RestoreVersionFn;
  onClose: () => void;
}) {
  const t = useTranslations("FilesPage");
  const format = useFormatter();
  // An explicit clock for "5 minutes ago": without one next-intl falls back to
  // the render's own time and warns; ticking each minute keeps it current.
  const now = useNow({ updateInterval: 60_000 });
  const { events, error, loading } = useProvenance(file, fetchHistory);
  const [restoring, setRestoring] = useState<string | null>(null);
  const [restoreError, setRestoreError] = useState<string | null>(null);

  const restore = async (previousPath: string) => {
    if (!onRestore) return;
    setRestoring(previousPath);
    setRestoreError(null);
    try {
      await onRestore(previousPath);
    } catch (err) {
      console.error("Failed to restore a file version", err);
      setRestoreError(`${t("restoreFailed")}: ${formatApiError(err)}`);
    }
    setRestoring(null);
  };

  const describe = (event: ArtifactEvent) => {
    const actionKey = ACTION_KEYS[event.action];
    const isAgent = event.actor_type === "agent";
    const resolvedActorName = event.actor_display_name?.trim();
    const actorName =
      resolvedActorName && !UUID_PATTERN.test(resolvedActorName)
        ? resolvedActorName
        : !isAgent && !UUID_PATTERN.test(event.created_by)
          ? event.created_by
          : null;
    return t("changeBy", {
      action: actionKey ? t(actionKey) : event.action,
      actor: isAgent
        ? actorName
          ? t("agentActor", { id: actorName })
          : t("unnamedAgent")
        : actorName || t("unknownActor"),
    });
  };

  return (
    <aside
      aria-label={t("history")}
      className="flex w-72 shrink-0 flex-col border-l bg-background max-md:hidden"
    >
      <div className="flex h-9 shrink-0 items-center justify-between border-b pl-3 pr-1.5">
        <span className="text-caption font-medium">{t("history")}</span>
        <Button
          size="icon"
          variant="ghost"
          className="h-6 w-6 text-muted-foreground"
          aria-label={t("closePreview")}
          onClick={onClose}
        >
          <X className="h-3.5 w-3.5" />
        </Button>
      </div>
      <div className="min-h-0 flex-1 overflow-auto p-3 text-caption">
        {restoreError && <FormError className="mb-3">{restoreError}</FormError>}
        {loading ? (
          <div className="flex items-center gap-2 text-muted-foreground">
            <Loader2 className="h-3.5 w-3.5 animate-spin" />
            {t("historyLoading")}
          </div>
        ) : error ? (
          <FormError>{error}</FormError>
        ) : !events?.length ? (
          <p className="text-muted-foreground">{t("historyEmpty")}</p>
        ) : (
          <ol className="space-y-3">
            {events.map((event, index) => {
              const Icon = event.actor_type === "agent" ? Bot : User;
              const date = parseUtcTimestamp(event.created_at);
              const previousPath = event.previous_path;
              return (
                <li
                  key={`${event.created_at}-${index}`}
                  className="flex items-start gap-2"
                >
                  <Icon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                  <div className="flex min-w-0 flex-col gap-0.5 leading-tight">
                    <span className="text-foreground">{describe(event)}</span>
                    {event.reason && (
                      <span className="break-words">{event.reason}</span>
                    )}
                    <span
                      className="text-meta text-muted-foreground"
                      title={
                        date
                          ? format.dateTime(date, {
                              dateStyle: "medium",
                              timeStyle: "short",
                            })
                          : undefined
                      }
                    >
                      {date ? format.relativeTime(date, now) : event.created_at}
                    </span>
                    {onRestore && previousPath && (
                      <Button
                        size="xs"
                        variant="outline"
                        className="mt-1 self-start"
                        disabled={restoring !== null}
                        isLoading={restoring === previousPath}
                        onClick={() => void restore(previousPath)}
                      >
                        {t("restoreVersion")}
                      </Button>
                    )}
                  </div>
                </li>
              );
            })}
          </ol>
        )}
      </div>
    </aside>
  );
}

/**
 * One open file: where it is and what it is above, then its preview. Closing
 * belongs to its tab, which already carries the cross.
 */
export function FileViewerContent({
  file,
  fetchUrl,
  fetchHistory,
  onDelete,
  onSave,
  onRename,
  onRestore,
  onClose,
  pageActions,
}: {
  file: BrowsedFile;
  fetchUrl: FetchUrlFn;
  fetchHistory?: FetchHistoryFn;
  onDelete?: (file: BrowsedFile) => void;
  /** Writes a text file's new contents; without it the file is read-only. */
  onSave?: SaveFileFn;
  /** Lets a page's title above it rename the file. */
  onRename?: RenameFileFn;
  /** Lets the history bring a replaced version back. */
  onRestore?: RestoreVersionFn;
  /** Shown where the viewer is a pane beside other content. */
  onClose?: () => void;
  /** What else can be done with a file shown as a page. */
  pageActions?: (path: string) => ReactNode;
}) {
  const t = useTranslations("FilesPage");
  const editable = Boolean(onSave);
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState("");
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);
  const readEditor = useRef<(() => string) | null>(null);
  const focusEditor = useRef<(() => void) | null>(null);
  // A markdown file is edited in place and written a moment after typing
  // stops, the way a notes app keeps a page.
  const [autosave, setAutosave] = useState<"idle" | "saving" | "saved">("idle");
  const savedText = useRef<string | null>(null);
  const saveTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const saveChain = useRef<Promise<void>>(Promise.resolve());
  const latest = useRef({ file, onSave, onRename, t });
  useEffect(() => {
    latest.current = { file, onSave, onRename, t };
  });

  const writeNow = useCallback(() => {
    // Read now: the editor may be gone by the time the queue gets here.
    const next = readEditor.current?.();
    const { file, onSave, t } = latest.current;
    saveChain.current = saveChain.current.then(async () => {
      if (!onSave || next === undefined || next === savedText.current) return;
      setAutosave("saving");
      setSaveError(null);
      try {
        await onSave(file, next);
        savedText.current = next;
        setText(next);
        setAutosave("saved");
      } catch (err) {
        console.error("Failed to save file", err);
        setAutosave("idle");
        setSaveError(
          `${t("saveFailed", { name: file.path.split("/").pop() ?? file.path })}: ${formatApiError(err)}`
        );
      }
    });
  }, []);

  const scheduleSave = useCallback(() => {
    if (saveTimer.current) clearTimeout(saveTimer.current);
    saveTimer.current = setTimeout(() => {
      saveTimer.current = null;
      writeNow();
    }, 800);
  }, [writeNow]);

  const rename = useCallback(
    async (title: string, moveOn: boolean) => {
      const { file, onRename, t } = latest.current;
      if (!onRename) return false;
      const target = retitledPath(file.path, title);
      if (target === null) {
        setSaveError(t("invalidTitle"));
        return false;
      }
      // What was typed goes to the file under its old name first.
      if (saveTimer.current) clearTimeout(saveTimer.current);
      saveTimer.current = null;
      writeNow();
      await saveChain.current;
      setSaveError(null);
      focusPageOnOpen = moveOn ? target : null;
      try {
        await onRename(file, title);
        return true;
      } catch (err) {
        focusPageOnOpen = null;
        console.error("Failed to rename file", err);
        setSaveError(`${t("renameFailed")}: ${formatApiError(err)}`);
        return false;
      }
    },
    [writeNow]
  );

  // Leaving the file, or the page, still writes what was typed, including
  // the last keystrokes the editor has not reported yet.
  useEffect(() => {
    const flush = () => {
      if (saveTimer.current) clearTimeout(saveTimer.current);
      saveTimer.current = null;
      writeNow();
    };
    window.addEventListener("pagehide", flush);
    return () => {
      window.removeEventListener("pagehide", flush);
      flush();
    };
  }, [file.path, writeNow]);
  const [resolvedUrl, setResolvedUrl] = useState<{
    path: string;
    url: string;
  } | null>(null);
  const [kind, setKind] = useState<ViewerKind | null>(null);
  const [text, setText] = useState<string | null>(null);
  const [content, setContent] = useState<{
    bytes: Uint8Array | null;
    zip: JSZip | null;
  }>({ bytes: null, zip: null });
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // Counts restored versions: each one is read from the store again.
  const [restores, setRestores] = useState(0);

  const restoreVersion = async (previousPath: string) => {
    if (!onRestore) return;
    // What was typed is written first, so it is the version being replaced.
    if (saveTimer.current) clearTimeout(saveTimer.current);
    saveTimer.current = null;
    writeNow();
    await saveChain.current;
    const typed = readEditor.current?.();
    if (typed !== undefined && typed !== savedText.current) {
      throw new Error(t("saveFailed", { name: file.path.split("/").pop() ?? file.path }));
    }
    // Nothing can be typed over the file while the version comes back.
    readEditor.current = null;
    setLoading(true);
    try {
      await onRestore(previousPath);
      setRestores((count) => count + 1);
    } catch (err) {
      setLoading(false);
      throw err;
    }
  };

  useEffect(() => {
    let cancelled = false;
    setResolvedUrl(null);
    setKind(null);
    setText(null);
    setContent({ bytes: null, zip: null });
    setError(null);
    setEditing(false);
    setSaveError(null);
    setAutosave("idle");
    readEditor.current = null;
    savedText.current = null;
    setLoading(true);

    (async () => {
      let href: string;
      try {
        const result = await fetchUrl(file.path);
        if (cancelled) return;
        if (result.error || !result.data) {
          setError(apiErrorMessage(result, t("fileLoadFailed")));
          setLoading(false);
          return;
        }
        href = result.data;
      } catch (err) {
        console.error("Failed to resolve file URL", err);
        if (!cancelled) {
          setError(`${t("fileLoadFailed")}: ${formatApiError(err)}`);
          setLoading(false);
        }
        return;
      }
      setResolvedUrl({ path: file.path, url: href });

      // A picture or a PDF cannot also be source code, so those two are taken
      // at their word and never fetched here — the element does that itself.
      // Everything else is decided by looking, because a missing or wrong
      // content type is the common case rather than the exception.
      const declared = file.content_type ?? null;
      const shortcut = mediaKind(declared);
      if (shortcut === "image" || shortcut === "pdf") {
        setKind(shortcut);
        setLoading(false);
        return;
      }

      try {
        const response = await fetch(href);
        if (!response.ok) throw new Error(`HTTP ${response.status}`);
        const seen = await inspect(
          response,
          declared ?? response.headers.get("content-type")
        );
        if (cancelled) return;
        setKind(seen.kind);
        setText(seen.text);
        setContent({ bytes: seen.bytes, zip: seen.zip });
        savedText.current = seen.text;
        // An empty file was just made to be written in.
        if (
          editable &&
          seen.kind === "text" &&
          seen.text === "" &&
          !isMarkdown(file.path)
        ) {
          setDraft("");
          setEditing(true);
        }
      } catch (err) {
        console.error("Failed to read file", err);
        if (!cancelled) {
          setError(`${t("readFileFailed")}: ${formatApiError(err)}`);
        }
      }
      if (!cancelled) setLoading(false);
    })();

    return () => {
      cancelled = true;
    };
    // Keyed on the path: the listing refreshing after a save hands over a new
    // object for the same file, and reloading it would throw away the cursor.
  }, [file.path, file.content_type, fetchUrl, t, editable, restores]);
  const url = resolvedUrl?.path === file.path ? resolvedUrl.url : null;
  const markdown = isMarkdown(file.path);
  const live = editable && markdown && kind === "text" && text !== null;

  const startEditing = () => {
    setDraft(text ?? "");
    setSaveError(null);
    readEditor.current = null;
    setEditing(true);
  };

  const save = async () => {
    if (!onSave || text === null) return;
    const next = draft;
    // Opening and closing a file must never rewrite it.
    if (next === text) {
      setEditing(false);
      return;
    }
    setSaving(true);
    setSaveError(null);
    try {
      await onSave(file, next);
      setText(next);
      setEditing(false);
    } catch (err) {
      console.error("Failed to save file", err);
      setSaveError(
        `${t("saveFailed", { name: file.path.split("/").pop() ?? file.path })}: ${formatApiError(err)}`
      );
    } finally {
      setSaving(false);
    }
  };

  const [historyOpen, setHistoryOpen] = useState(false);
  const [showSource, setShowSource] = useState(false);
  const fileName = file.path.split("/").pop() || file.path;
  // A page is shown as a page; its markup is one press away.
  const isPage = kind === "text" && /\.html?$/i.test(file.path);
  // The folders above it, for a file opened from deep in the tree.
  const folders = file.path.split("/").slice(0, -1).filter(Boolean);

  const handleDownload = () => {
    if (!url) return;
    const a = document.createElement("a");
    a.href = url;
    a.download = fileName;
    a.click();
  };

  return (
    <div className="flex h-full min-h-0 w-full flex-col">
      <div className="flex shrink-0 items-center gap-2 border-b px-3 py-2">
        <FileTypeIcon name={fileName} className="h-3.5 w-3.5 shrink-0" />
        <span
          className="flex min-w-0 flex-1 items-center gap-1 text-body"
          title={file.path}
        >
          {folders.map((folder, index) => (
            <span
              key={`${index}:${folder}`}
              className="flex shrink-0 items-center gap-1 text-muted-foreground"
            >
              <span className="max-w-[160px] truncate">{folder}</span>
              <ChevronRight className="h-3 w-3" />
            </span>
          ))}
          {live ? (
            <FileNameField
              path={file.path}
              label={t("fileTitle")}
              autoFocus={text === "" && focusPageOnOpen !== file.path}
              onDone={() => focusEditor.current?.()}
              onRename={onRename ? rename : undefined}
            />
          ) : (
            <span className="truncate font-medium">{fileName}</span>
          )}
        </span>
        {editing ? (
          <>
            <Button
              size="sm"
              variant="ghost"
              className="h-7 shrink-0"
              disabled={saving}
              onClick={() => setEditing(false)}
            >
              {t("cancel")}
            </Button>
            <Button
              size="sm"
              className="h-7 shrink-0"
              isLoading={saving}
              onClick={() => void save()}
            >
              {t("save")}
            </Button>
          </>
        ) : (
          <>
            {live && autosave !== "idle" && (
              <span
                role="status"
                className="shrink-0 text-caption text-muted-foreground"
              >
                {autosave === "saving" ? t("saving") : t("saved")}
              </span>
            )}
            {isPage && pageActions?.(file.path)}
            {editable && !markdown && kind === "text" && text !== null && (
              <Button
                size="icon"
                variant="ghost"
                className="h-7 w-7 shrink-0 text-muted-foreground"
                aria-label={isPage ? t("editCode") : t("edit")}
                title={isPage ? t("editCode") : t("edit")}
                onClick={startEditing}
              >
                <Pencil className="h-4 w-4" />
              </Button>
            )}
            {kind === "text" && text !== null && (
              <CopyContentsButton text={text} />
            )}
            {isPage && !editable && (
              <Button
                size="icon"
                variant="ghost"
                className={cn(
                  "h-7 w-7 shrink-0 text-muted-foreground",
                  showSource && "bg-muted text-foreground"
                )}
                aria-label={t("showSource")}
                aria-pressed={showSource}
                title={t("showSource")}
                onClick={() => setShowSource(!showSource)}
              >
                <Code className="h-4 w-4" />
              </Button>
            )}
            {fetchHistory && (
              <Button
                size="icon"
                variant="ghost"
                className={cn(
                  "h-7 w-7 shrink-0 text-muted-foreground",
                  historyOpen && "bg-muted text-foreground"
                )}
                aria-label={t("history")}
                aria-pressed={historyOpen}
                title={t("history")}
                onClick={() => setHistoryOpen(!historyOpen)}
              >
                <History className="h-4 w-4" />
              </Button>
            )}
            <Button
              size="icon"
              variant="ghost"
              className="h-7 w-7 shrink-0 text-muted-foreground"
              aria-label={t("download")}
              disabled={!url}
              onClick={handleDownload}
            >
              <Download className="h-4 w-4" />
            </Button>
            {onDelete && (
              <Button
                size="icon"
                variant="ghost"
                className="h-7 w-7 shrink-0 text-muted-foreground hover:text-status-danger"
                aria-label={t("deleteFile", { name: fileName })}
                onClick={() => onDelete(file)}
              >
                <Trash2 className="h-4 w-4" />
              </Button>
            )}
            {onClose && (
              <Button
                size="icon"
                variant="ghost"
                className="h-7 w-7 shrink-0 text-muted-foreground"
                aria-label={t("closePreview")}
                onClick={onClose}
              >
                <X className="h-4 w-4" />
              </Button>
            )}
          </>
        )}
      </div>
      {saveError && <FormError className="m-3 mb-0">{saveError}</FormError>}

      <div className="flex min-h-0 flex-1">
        <div
          className={cn(
            "min-h-0 min-w-0 flex-1 overflow-auto",
            editing || live ? "bg-background" : "bg-muted/20"
          )}
        >
          {loading && <CenteredSpinner />}

          {!loading && !error && live && (
            <MarkdownEditor
              initialValue={text}
              onChange={scheduleSave}
              onReady={({ read, focus }) => {
                readEditor.current = read;
                focusEditor.current = focus;
                // Not cleared here: a development build mounts the editor
                // twice, and the second one is the one that stays.
                if (focusPageOnOpen === file.path) focus();
              }}
            />
          )}

          {editing && (
            <Textarea
              value={draft}
              onChange={(event) => setDraft(event.target.value)}
              spellCheck={false}
              autoFocus
              aria-label={t("edit")}
              className="h-full min-h-full resize-none rounded-none border-0 font-mono text-caption focus-visible:ring-0"
            />
          )}

          {!loading && error && (
            <div className="flex h-full items-center justify-center text-body text-status-danger">
              {error}
            </div>
          )}

          {!loading && !error && url && kind === "image" && (
            <div className="flex h-full items-center justify-center p-4">
              <MediaPreview
                kind="image"
                url={url}
                name={fileName}
                className="max-h-full max-w-full"
              />
            </div>
          )}

          {!loading && !error && url && kind === "pdf" && (
            <iframe
              src={url}
              title={fileName}
              className="h-full w-full border-0"
            />
          )}

          {!loading && !error && url && kind === "video" && (
            <div className="flex h-full items-center justify-center p-4">
              <MediaPreview
                kind="video"
                url={url}
                name={fileName}
                className="max-h-full max-w-full"
              />
            </div>
          )}

          {!loading && !error && url && kind === "audio" && (
            <div className="flex h-full items-center justify-center p-8">
              <MediaPreview
                kind="audio"
                url={url}
                name={fileName}
                className="w-full"
              />
            </div>
          )}

          {!loading &&
            !error &&
            !editing &&
            !live &&
            kind === "text" &&
            text !== null &&
            (isPage && !showSource ? (
              <HtmlPreview key={text} html={text} title={fileName} />
            ) : (
              <TextPreview path={file.path} text={text} />
            ))}

          {!loading && !error && kind === "docx" && content.bytes && (
            <DocxPreview bytes={content.bytes} />
          )}

          {!loading && !error && kind === "xlsx" && content.zip && (
            <SheetPreview zip={content.zip} />
          )}

          {!loading && !error && kind === "pptx" && content.zip && (
            <SlidesPreview zip={content.zip} />
          )}

          {!loading && !error && kind === "archive" && content.zip && (
            <ArchivePreview zip={content.zip} />
          )}

          {!loading && !error && kind === "binary" && (
            <div className="flex h-full flex-col items-center justify-center gap-3 text-body text-muted-foreground">
              <span>{t("noPreview")}</span>
              <Button size="sm" variant="outline" onClick={handleDownload}>
                <Download className="mr-1.5" />
                {t("download")}
              </Button>
            </div>
          )}
        </div>
        {historyOpen && fetchHistory && (
          <HistoryPanel
            key={restores}
            file={file}
            fetchHistory={fetchHistory}
            onRestore={onRestore && !editing ? restoreVersion : undefined}
            onClose={() => setHistoryOpen(false)}
          />
        )}
      </div>
    </div>
  );
}

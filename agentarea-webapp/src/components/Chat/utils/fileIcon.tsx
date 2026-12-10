import React from "react";
import { cn } from "@/lib/utils";

export type FileIconType = React.ComponentType<{ className?: string }>;

export interface FileMeta {
  Icon: FileIconType;
  /** Kept for compatibility; vendored SVGs own their colors. */
  className: string;
  type: string;
}

const ASSET_ROOT = "/file-icons/material-icon-theme";

function assetIcon(asset: string): FileIconType {
  const FileAssetIcon: React.FC<{ className?: string }> = ({ className }) => (
    // Local pinned assets; LICENSE and SOURCE.md live beside the SVGs.
    // eslint-disable-next-line @next/next/no-img-element
    <img
      src={`${ASSET_ROOT}/${asset}.svg`}
      alt=""
      aria-hidden
      width={20}
      height={20}
      className={cn("object-contain", className)}
    />
  );
  FileAssetIcon.displayName = `${asset}FileIcon`;
  return FileAssetIcon;
}

/** A sheet with the file's type written across its foot, as Finder and
 * Dropbox draw a document no app icon stands for. */
function LabeledFileIcon({
  label,
  color,
  className,
}: {
  label: string;
  color: string;
  className?: string;
}) {
  const text = label.slice(0, 4).toUpperCase();
  const width = Math.min(21, 5 * text.length + 5);
  return (
    <svg
      viewBox="0 0 24 24"
      width={20}
      height={20}
      aria-hidden
      className={className}
    >
      <path
        d="M6 2.5h8.5L19 7v13.5a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1v-17a1 1 0 0 1 1-1z"
        fill="hsl(var(--background))"
        stroke="hsl(var(--muted-foreground))"
        strokeWidth="1.2"
        strokeLinejoin="round"
      />
      <path
        d="M14.5 2.5V7H19"
        fill="none"
        stroke="hsl(var(--muted-foreground))"
        strokeWidth="1.2"
        strokeLinejoin="round"
      />
      <rect x="1.5" y="11.5" width={width} height="9" rx="1.5" fill={color} />
      <text
        x={1.5 + width / 2}
        y="18.4"
        textAnchor="middle"
        fontSize={text.length > 2 ? 6.2 : 7.4}
        fontWeight="700"
        fontFamily="ui-sans-serif, system-ui, sans-serif"
        fill="#fff"
      >
        {text}
      </text>
    </svg>
  );
}

function labeledIcon(label: string, color: string): FileIconType {
  const Icon: React.FC<{ className?: string }> = ({ className }) => (
    <LabeledFileIcon label={label} color={color} className={className} />
  );
  Icon.displayName = `${label}FileIcon`;
  return Icon;
}

const UNKNOWN_TYPE_COLOR = "#64748b";

const ICONS = {
  python: assetIcon("python"),
  typescript: assetIcon("typescript"),
  javascript: assetIcon("javascript"),
  json: assetIcon("json"),
  markdown: labeledIcon("md", "#2563eb"),
  table: assetIcon("table"),
  pdf: assetIcon("pdf"),
  word: assetIcon("word"),
  powerpoint: assetIcon("powerpoint"),
  html: assetIcon("html"),
  css: assetIcon("css"),
  yaml: assetIcon("yaml"),
  toml: assetIcon("toml"),
  zip: assetIcon("zip"),
  image: assetIcon("image"),
  audio: assetIcon("audio"),
  video: assetIcon("video"),
  document: assetIcon("document"),
} as const;

const EXT_META: Record<string, FileMeta> = {};
const register = (exts: string[], Icon: FileIconType, type: string) => {
  for (const ext of exts) EXT_META[ext] = { Icon, className: "", type };
};

register(["py", "pyw", "pyi"], ICONS.python, "Python");
register(["ts", "tsx", "d.ts"], ICONS.typescript, "TypeScript");
register(["js", "jsx", "mjs", "cjs"], ICONS.javascript, "JavaScript");
register(["json", "jsonl", "geojson"], ICONS.json, "JSON");
register(["md", "mdx", "markdown"], ICONS.markdown, "Markdown");
register(
  ["csv", "tsv", "xls", "xlsx", "ods", "numbers"],
  ICONS.table,
  "Spreadsheet"
);
register(["pdf"], ICONS.pdf, "PDF");
register(["doc", "docx", "rtf", "odt", "pages"], ICONS.word, "Document");
register(["ppt", "pptx", "odp", "key"], ICONS.powerpoint, "Presentation");
register(["html", "htm"], ICONS.html, "HTML");
register(["css", "scss", "sass", "less"], ICONS.css, "Stylesheet");
register(["yaml", "yml"], ICONS.yaml, "YAML");
register(["toml", "ini", "env", "properties"], ICONS.toml, "Configuration");
register(
  ["zip", "tar", "gz", "tgz", "rar", "7z", "bz2", "xz"],
  ICONS.zip,
  "Archive"
);
register(
  ["png", "jpg", "jpeg", "gif", "svg", "webp", "bmp", "ico", "avif", "heic"],
  ICONS.image,
  "Image"
);
register(
  ["mp3", "wav", "flac", "aac", "ogg", "m4a", "opus"],
  ICONS.audio,
  "Audio"
);
register(
  ["mp4", "avi", "mov", "wmv", "flv", "webm", "mkv", "m4v"],
  ICONS.video,
  "Video"
);

const MIME_META: Array<[RegExp, FileMeta]> = [
  [/^image\//, { Icon: ICONS.image, className: "", type: "Image" }],
  [/^audio\//, { Icon: ICONS.audio, className: "", type: "Audio" }],
  [/^video\//, { Icon: ICONS.video, className: "", type: "Video" }],
  [/pdf/i, { Icon: ICONS.pdf, className: "", type: "PDF" }],
  [
    /(spreadsheet|excel|csv)/i,
    { Icon: ICONS.table, className: "", type: "Spreadsheet" },
  ],
  [/(word|document)/i, { Icon: ICONS.word, className: "", type: "Document" }],
  [
    /(presentation|powerpoint)/i,
    { Icon: ICONS.powerpoint, className: "", type: "Presentation" },
  ],
  [
    /(zip|tar|compressed|archive)/i,
    { Icon: ICONS.zip, className: "", type: "Archive" },
  ],
];

const FALLBACK_META: FileMeta = {
  Icon: ICONS.document,
  className: "opacity-75 grayscale",
  type: "File",
};

const KNOWN_EXTS = new Set(Object.keys(EXT_META));

export function fileExtension(name: string): string | null {
  const clean = name.trim().split(/[?#]/)[0];
  const base = clean.split(/[\\/]/).pop() || clean;
  const compound = base.toLowerCase().match(/\.(d\.ts)$/);
  if (compound) return compound[1];
  const match = base.match(/\.([a-z0-9]{1,10})$/i);
  return match ? match[1].toLowerCase() : null;
}

/** Conservative filename/path recognition for inline-code rendering. */
export function isFileLike(name?: string | null): boolean {
  if (!name) return false;
  const value = name.trim();
  const pathToken = value.split(/[?#]/)[0];
  if (
    !pathToken ||
    pathToken.length > 260 ||
    /[\r\n<>()[\]{}=`;|]/.test(pathToken) ||
    /\s[+*]\s|::/.test(pathToken)
  ) {
    return false;
  }
  const ext = fileExtension(value);
  return !!ext && KNOWN_EXTS.has(ext);
}

export function getFileMeta(name: string, mimeType?: string | null): FileMeta {
  const ext = fileExtension(name);
  if (ext && EXT_META[ext]) return EXT_META[ext];
  if (mimeType) {
    const match = MIME_META.find(([pattern]) => pattern.test(mimeType));
    if (match) return match[1];
  }
  return FALLBACK_META;
}

export function fileTypeLabel(name: string, mimeType?: string | null): string {
  const meta = getFileMeta(name, mimeType);
  if (meta !== FALLBACK_META) return meta.type;
  return fileExtension(name)?.toUpperCase() || meta.type;
}

export function fileBasename(name: string): string {
  const clean = name.trim().split(/[?#]/)[0];
  return clean.split(/[\\/]/).pop() || clean;
}

export const FileTypeIcon: React.FC<{
  name: string;
  mimeType?: string | null;
  className?: string;
}> = ({ name, mimeType, className }) => {
  const meta = getFileMeta(name, mimeType);
  const ext = fileExtension(name);
  if (meta === FALLBACK_META && ext && ext.length <= 4) {
    return (
      <LabeledFileIcon
        label={ext}
        color={UNKNOWN_TYPE_COLOR}
        className={cn("h-4 w-4 shrink-0", className)}
      />
    );
  }
  return (
    <meta.Icon className={cn("h-4 w-4 shrink-0", meta.className, className)} />
  );
};

export const FileChip: React.FC<{
  /** Human-friendly label; preserved exactly apart from path basename. */
  name: string;
  href?: string;
  className?: string;
  /** Real filename/path used for icon detection when name is a friendly label. */
  iconName?: string;
  mimeType?: string | null;
  /** Off for links inside the app, which open in place. */
  newTab?: boolean;
  /** A plain click opens the file here instead of following `href`; a
   * modified click (new tab, new window) still follows it. */
  onOpen?: () => void;
}> = ({ name, href, className, iconName, mimeType, newTab = true, onOpen }) => {
  const label = iconName ? name : fileBasename(name);
  const inner = (
    <>
      <FileTypeIcon name={iconName ?? name} mimeType={mimeType} />
      <span className="truncate">{label}</span>
    </>
  );

  if (href) {
    return (
      <a
        href={href}
        {...(newTab ? { target: "_blank", rel: "noopener noreferrer" } : {})}
        onClick={(event) => {
          if (
            !onOpen ||
            event.button !== 0 ||
            event.metaKey ||
            event.ctrlKey ||
            event.shiftKey ||
            event.altKey
          ) {
            return;
          }
          event.preventDefault();
          onOpen();
        }}
        className={cn(
          "inline-flex max-w-full items-center gap-1.5 align-middle text-sky-700 underline decoration-sky-700/35 underline-offset-2 hover:decoration-sky-700 dark:text-sky-400 dark:decoration-sky-400/40",
          className
        )}
      >
        {inner}
      </a>
    );
  }

  return (
    <span
      className={cn(
        "inline-flex max-w-full items-center gap-1.5 align-middle text-foreground",
        className
      )}
    >
      {inner}
    </span>
  );
};

export default FileChip;

"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import type JSZip from "jszip";
import { Loader2 } from "lucide-react";
import { FileTypeIcon } from "@/components/Chat/utils/fileIcon";
import FormError from "@/components/FormError";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { formatApiError } from "@/lib/api-errors";
import { slideParts, slideText } from "./file-kind";
import {
  parseDateStyles,
  parseSharedStrings,
  parseSheet,
  parseWorkbook,
  type SheetRef,
} from "./sheet-reader";
import { GridPreview } from "./text-preview";

/** Loading and failure look the same for every package; only the body differs. */
function usePackageLoad<T>(load: () => Promise<T>, deps: unknown[]) {
  const [state, setState] = useState<
    | { status: "loading" }
    | { status: "ready"; value: T }
    | { status: "failed"; error: string }
  >({ status: "loading" });
  useEffect(() => {
    let cancelled = false;
    setState({ status: "loading" });
    load().then(
      (value) => !cancelled && setState({ status: "ready", value }),
      (error: unknown) => {
        console.error("Failed to read the file", error);
        if (!cancelled)
          setState({ status: "failed", error: formatApiError(error) });
      }
    );
    return () => {
      cancelled = true;
    };
    // The caller names what the load depends on.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps);
  return state;
}

function Pending() {
  return (
    <div className="flex h-full items-center justify-center">
      <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
    </div>
  );
}

function Failed({ error }: { error: string }) {
  const t = useTranslations("FilesPage");
  return (
    <div className="p-4">
      <FormError>{`${t("readFileFailed")}: ${error}`}</FormError>
    </div>
  );
}

/** A Word document laid out as pages, as Word would show it. */
export function DocxPreview({ bytes }: { bytes: Uint8Array }) {
  const container = useRef<HTMLDivElement>(null);
  const state = usePackageLoad(async () => {
    const { renderAsync } = await import("docx-preview");
    const target = container.current;
    if (!target) return null;
    target.replaceChildren();
    await renderAsync(bytes, target, undefined, {
      className: "docx",
      inWrapper: true,
      ignoreLastRenderedPageBreak: true,
      experimental: true,
    });
    return null;
  }, [bytes]);
  return (
    <>
      {state.status === "loading" && <Pending />}
      {state.status === "failed" && <Failed error={state.error} />}
      {/* docx-preview draws white pages on its own grey wrapper; the wrapper
          takes the viewer's background instead. */}
      <div
        ref={container}
        className="[&_.docx-wrapper]:bg-transparent [&_.docx-wrapper]:p-4 [&_.docx-wrapper>section.docx]:mb-4 [&_.docx-wrapper>section.docx]:shadow-md"
      />
    </>
  );
}

type Workbook = { sheets: SheetRef[]; rows: Map<string, string[][]> };

async function readWorkbook(zip: JSZip): Promise<Workbook> {
  const part = (name: string) => zip.file(name)?.async("string") ?? "";
  const [workbook, rels, shared, styles] = await Promise.all([
    part("xl/workbook.xml"),
    part("xl/_rels/workbook.xml.rels"),
    part("xl/sharedStrings.xml"),
    part("xl/styles.xml"),
  ]);
  const strings = parseSharedStrings(shared);
  const dates = parseDateStyles(styles);
  const sheets = parseWorkbook(workbook, rels);
  const rows = new Map<string, string[][]>();
  for (const sheet of sheets) {
    rows.set(sheet.name, parseSheet(await part(sheet.part), strings, dates));
  }
  return { sheets, rows };
}

/** A workbook, one sheet at a time, as a table: the cells' values as Excel
 * last computed them, without formatting. */
export function SheetPreview({ zip }: { zip: JSZip }) {
  const [sheet, setSheet] = useState<string | null>(null);
  const state = usePackageLoad(() => readWorkbook(zip), [zip]);

  if (state.status === "loading") return <Pending />;
  if (state.status === "failed") return <Failed error={state.error} />;
  const book = state.value;
  const names = book.sheets.map((ref) => ref.name);
  const current = sheet && names.includes(sheet) ? sheet : names[0];
  return (
    <div className="flex min-h-full flex-col">
      {book.sheets.length > 1 && (
        <Tabs value={current} onValueChange={setSheet} className="px-4 pt-3">
          <TabsList className="max-w-full justify-start overflow-x-auto">
            {names.map((name) => (
              <TabsTrigger key={name} value={name}>
                {name}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>
      )}
      {current && <GridPreview rows={book.rows.get(current) ?? []} />}
    </div>
  );
}

/** A presentation's text, slide by slide. The layout is not drawn: a slide is
 * read here for what it says; the file itself is a download away. */
export function SlidesPreview({ zip }: { zip: JSZip }) {
  const t = useTranslations("FilesPage");
  const state = usePackageLoad(
    () =>
      Promise.all(
        slideParts(Object.keys(zip.files)).map(async (part) =>
          slideText((await zip.file(part)?.async("string")) ?? "")
        )
      ),
    [zip]
  );
  if (state.status === "loading") return <Pending />;
  if (state.status === "failed") return <Failed error={state.error} />;
  return (
    <div className="space-y-3 p-4">
      <p className="text-caption text-muted-foreground">
        {t("slidesTextOnly", { count: state.value.length })}
      </p>
      {state.value.map((paragraphs, index) => (
        <section
          key={index}
          className="rounded-md border border-border bg-background p-4"
        >
          <h3 className="mb-2 text-caption font-medium text-muted-foreground">
            {t("slide", { number: index + 1 })}
          </h3>
          {paragraphs.length ? (
            <div className="space-y-1 text-body">
              {paragraphs.map((text, line) => (
                <p
                  key={line}
                  className={line === 0 ? "font-medium" : undefined}
                >
                  {text}
                </p>
              ))}
            </div>
          ) : (
            <p className="text-body text-muted-foreground">{t("slideNoText")}</p>
          )}
        </section>
      ))}
    </div>
  );
}

/** What an archive holds. Nothing in it is opened. */
export function ArchivePreview({ zip }: { zip: JSZip }) {
  const t = useTranslations("FilesPage");
  const entries = Object.values(zip.files)
    .filter((entry) => !entry.dir)
    .map((entry) => entry.name)
    .sort((a, b) => a.localeCompare(b));
  return (
    <div className="space-y-2 p-4">
      <p className="text-caption text-muted-foreground">
        {t("archiveEntries", { count: entries.length })}
      </p>
      <ul className="divide-y divide-border rounded-md border border-border bg-background">
        {entries.map((name) => {
          const slash = name.lastIndexOf("/");
          return (
            <li
              key={name}
              className="flex min-w-0 items-center gap-2 px-3 py-1.5 text-body"
            >
              <FileTypeIcon name={name} />
              <span className="min-w-0 truncate" title={name}>
                {slash >= 0 && (
                  <span className="text-muted-foreground">
                    {name.slice(0, slash + 1)}
                  </span>
                )}
                {name.slice(slash + 1)}
              </span>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

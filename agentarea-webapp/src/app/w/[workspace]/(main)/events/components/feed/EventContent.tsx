"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { InfoPanelSection } from "@/components/InfoPanel";
import type { ReadableField } from "@/lib/readableBody";

/** A field's key as a label: `published_at` reads "Published at". */
function label(key: string): string {
  const words = key.replace(/[_-]+/g, " ").replace(/([a-z])([A-Z])/g, "$1 $2");
  return words.charAt(0).toUpperCase() + words.slice(1).toLowerCase();
}

/** A link as a person reads it: the host and the path, not the scheme. */
function shortUrl(url: string): string {
  return url.replace(/^https?:\/\/(www\.)?/i, "").replace(/\/$/, "");
}

function LongText({ text }: { text: string }) {
  const t = useTranslations("EventsPage.detail");
  const [open, setOpen] = useState(false);
  const long = text.length > 1200 || text.split("\n").length > 14;
  return (
    <div className="space-y-1">
      <p
        className={
          open || !long
            ? "whitespace-pre-line text-compact leading-relaxed"
            : "line-clamp-[12] whitespace-pre-line text-compact leading-relaxed"
        }
      >
        {text}
      </p>
      {long && (
        <button
          type="button"
          onClick={() => setOpen((v) => !v)}
          className="text-caption text-link hover:underline"
        >
          {open ? t("showLess") : t("showMore")}
        </button>
      )}
    </div>
  );
}

const LABEL =
  "text-meta font-medium uppercase tracking-wide text-muted-foreground";

/** What the event says, read off its body: values, links, then its text. */
export default function EventContent({ fields }: { fields: ReadableField[] }) {
  const t = useTranslations("EventsPage.detail");
  const values = fields.filter((f) => f.kind === "value");
  const links = fields.filter((f) => f.kind === "link");
  const texts = fields.filter((f) => f.kind === "text");
  return (
    <InfoPanelSection title={t("content")} contentClassName="space-y-3 text-caption">
      {[...values, ...links].length > 0 && (
        <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1.5">
          {[...values, ...links].map((field) => (
            <div key={field.key} className="contents">
              <dt className={LABEL}>{label(field.key)}</dt>
              <dd className="min-w-0 break-words text-foreground">
                {field.kind === "link" ? (
                  <a
                    href={field.url}
                    target="_blank"
                    rel="noopener noreferrer"
                    title={field.url}
                    className="block truncate text-primary hover:underline"
                  >
                    {shortUrl(field.url)}
                  </a>
                ) : field.kind === "value" ? (
                  field.text
                ) : null}
              </dd>
            </div>
          ))}
        </dl>
      )}
      {texts.map(
        (field) =>
          field.kind === "text" && (
            <div key={field.key} className="space-y-1">
              {(texts.length > 1 || values.length + links.length > 0) && (
                <h5 className={LABEL}>{label(field.key)}</h5>
              )}
              <LongText text={field.text} />
            </div>
          )
      )}
    </InfoPanelSection>
  );
}

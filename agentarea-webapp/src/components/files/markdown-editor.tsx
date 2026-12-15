"use client";

import { useEffect, useRef } from "react";
import { useTranslations } from "next-intl";
import { Crepe } from "@milkdown/crepe";
import { editorViewCtx, remarkStringifyOptionsCtx } from "@milkdown/kit/core";
import { remarkPreserveEmptyLinePlugin } from "@milkdown/kit/preset/commonmark";
import "@milkdown/crepe/theme/common/style.css";
import "./markdown-editor.css";
import { cn } from "@/lib/utils";
import {
  joinFrontmatter,
  relaxEscapes,
  splitFrontmatter,
} from "./markdown-source";

/**
 * A markdown file edited as a page: headings, lists, tables and code as they
 * read, `/` for a new block. Blocks left alone are written back exactly as
 * they were, so saving a file an agent wrote changes only what was typed.
 */
export default function MarkdownEditor({
  initialValue,
  onReady,
  onChange,
  className,
}: {
  /** Read once, when the editor opens. */
  initialValue: string;
  /** Hands over how to read the file as it stands now, front matter included,
   * and how to put the cursor in it. */
  onReady: (editor: { read: () => string; focus: () => void }) => void;
  /** Told after each change, once typing pauses for a moment. */
  onChange?: () => void;
  className?: string;
}) {
  const t = useTranslations("MarkdownEditor");
  const rootRef = useRef<HTMLDivElement>(null);
  const opened = useRef({ initialValue, onReady, onChange, t });

  useEffect(() => {
    const root = rootRef.current;
    if (!root) return;
    const { initialValue, onReady, onChange, t } = opened.current;
    const { frontmatter, body } = splitFrontmatter(initialValue);
    const crepe = new Crepe({
      root,
      defaultValue: body,
      preserveSource: true,
      features: {
        // `$10 and $20` is money in these files, not a formula.
        [Crepe.Feature.Latex]: false,
        // Its upload would inline pictures into the file as data URLs.
        [Crepe.Feature.ImageBlock]: false,
      },
      featureConfigs: {
        [Crepe.Feature.Placeholder]: { text: t("placeholder"), mode: "block" },
        [Crepe.Feature.BlockEdit]: {
          textGroup: {
            label: t("textGroup"),
            text: { label: t("text") },
            h1: { label: t("h1") },
            h2: { label: t("h2") },
            h3: { label: t("h3") },
            h4: { label: t("h4") },
            h5: { label: t("h5") },
            h6: { label: t("h6") },
            quote: { label: t("quote") },
            divider: { label: t("divider") },
          },
          listGroup: {
            label: t("listGroup"),
            bulletList: { label: t("bulletList") },
            orderedList: { label: t("orderedList") },
            taskList: { label: t("taskList") },
          },
          advancedGroup: {
            label: t("advancedGroup"),
            codeBlock: { label: t("codeBlock") },
            table: { label: t("table") },
          },
        },
        [Crepe.Feature.CodeMirror]: {
          searchPlaceholder: t("searchLanguage"),
          copyText: t("copy"),
          noResultText: t("noLanguage"),
        },
        [Crepe.Feature.LinkTooltip]: { inputPlaceholder: t("linkPlaceholder") },
      },
    });
    crepe.editor.config((ctx) => {
      ctx.update(remarkStringifyOptionsCtx, (options) => ({
        ...options,
        handlers: {
          ...options.handlers,
          text: (node, _parent, state, info) =>
            relaxEscapes(state.safe(node.value, info)),
        },
      }));
    });
    if (onChange) {
      crepe.on((listener) => listener.markdownUpdated(() => onChange()));
    }
    // An empty paragraph would otherwise be written as a `<br />` line.
    const created = crepe.editor
      .remove(remarkPreserveEmptyLinePlugin)
      .then(() => crepe.create())
      .then(() => {
        onReady({
          read: () => {
            const markdown = crepe.getMarkdown();
            if (markdown === body) return initialValue;
            // Empty paragraphs left at the end leave blank lines behind.
            const trimmed = markdown.replace(/\n{2,}$/, "\n");
            return joinFrontmatter({ frontmatter, body: trimmed });
          },
          focus: () =>
            crepe.editor.action((ctx) => ctx.get(editorViewCtx).focus()),
        });
      });
    return () => {
      void created.then(() => crepe.destroy());
    };
  }, []);

  return (
    <div ref={rootRef} className={cn("markdown-file-editor", className)} />
  );
}

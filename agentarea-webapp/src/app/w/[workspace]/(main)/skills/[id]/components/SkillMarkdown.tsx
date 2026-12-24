"use client";

import { Streamdown, type Components } from "streamdown";

// The page title is the document's only h1, so SKILL.md headings render one
// level below it.
const COMPONENTS: Components = {
  h1: "h2",
  h2: "h3",
  h3: "h4",
  h4: "h5",
  h5: "h6",
};

/** A skill's instructions as they read, not as Markdown source. */
export function SkillMarkdown({ children }: { children: string }) {
  return (
    <div className="prose prose-sm dark:prose-invert max-w-none prose-headings:font-semibold prose-headings:tracking-tight prose-h2:text-page-title prose-h2:mt-6 prose-h2:mb-2 prose-h3:text-section-title prose-h3:mt-5 prose-h3:mb-2 prose-h4:text-section-title prose-h4:mt-4 prose-h4:mb-1.5 prose-p:leading-relaxed prose-ul:my-3 prose-ol:my-3 prose-li:my-1 prose-pre:bg-muted prose-pre:border prose-pre:border-border/70 prose-pre:rounded-md prose-pre:p-4 prose-code:bg-muted prose-code:px-1 prose-code:py-0.5 prose-code:rounded">
      <Streamdown components={COMPONENTS}>{children}</Streamdown>
    </div>
  );
}

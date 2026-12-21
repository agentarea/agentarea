import type { ReactNode } from "react";

/** A column header as every table and its loading skeleton draw it: one line. */
export function ColumnHeading({ header }: { header: ReactNode }) {
  return <span className="whitespace-nowrap">{header}</span>;
}

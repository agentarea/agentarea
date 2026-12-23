import { useTranslations } from "next-intl";
import Panel from "@/components/Panel";
import { cn } from "@/lib/utils";
import type { DiffLine, VersionChange, VersionItem } from "../versionDiff";

const SIGN = { same: " ", added: "+", removed: "−", changed: "~" } as const;

const TINT = {
  same: "",
  added: "bg-status-success/10",
  removed: "bg-status-danger/10",
  changed: "bg-accent-subtle",
} as const;

function Row({
  type,
  children,
  mono,
}: {
  type: keyof typeof SIGN;
  children: React.ReactNode;
  mono?: boolean;
}) {
  const t = useTranslations("AgentsPage.versionsPage");
  return (
    <div className={cn("flex gap-3 px-4 py-1", TINT[type])}>
      <span
        aria-hidden
        className="w-3 shrink-0 select-none text-center font-mono text-muted-foreground"
      >
        {SIGN[type]}
      </span>
      {type !== "same" && <span className="sr-only">{t(`marks.${type}`)}</span>}
      <span
        className={cn(
          "min-w-0 whitespace-pre-wrap break-words",
          mono && "font-mono text-caption leading-5"
        )}
      >
        {children}
      </span>
    </div>
  );
}

function TextDiff({ lines }: { lines: DiffLine[] }) {
  const t = useTranslations("AgentsPage.versionsPage");
  return lines.map((line, index) =>
    line.type === "gap" ? (
      <p
        key={index}
        className="bg-muted/40 px-4 py-1 text-caption text-muted-foreground"
      >
        {t("sameLines", { count: line.count })}
      </p>
    ) : (
      <Row key={index} type={line.type} mono>
        {line.text || " "}
      </Row>
    )
  );
}

/** What differs, one panel per part of the agent. */
export default function VersionChanges({
  changes,
  label,
  empty,
}: {
  /** null when there is nothing to compare with. */
  changes: VersionChange[] | null;
  label: (item: VersionItem) => string;
  /** Said when there is nothing to compare with. */
  empty: string;
}) {
  const t = useTranslations("AgentsPage.versionsPage");
  if (!changes || changes.length === 0) {
    return (
      <p className="text-compact text-muted-foreground">
        {changes ? t("noDifference") : empty}
      </p>
    );
  }
  return (
    <div>
      {changes.map((change) => (
        <Panel key={change.field} title={t(`fields.${change.field}`)}>
          <div className="py-2 text-compact">
            {change.field === "instruction" ? (
              <TextDiff lines={change.lines} />
            ) : (
              (["removed", "added", "changed"] as const).flatMap((type) =>
                change[type].map((item) => (
                  <Row key={`${type}-${item.kind}-${item.id}`} type={type}>
                    {label(item)}
                  </Row>
                ))
              )
            )}
          </div>
        </Panel>
      ))}
    </div>
  );
}

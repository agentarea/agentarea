import { TableDateDisplay } from "@/components/Table/TableDateDisplay";

/**
 * What the stream last received: the event's one line and how long ago, or
 * that nothing has arrived yet.
 */
export default function StreamLastEvent({
  at,
  summary,
  none,
}: {
  at: string | null | undefined;
  summary: string | null | undefined;
  /** Said when the stream has received nothing. */
  none: string;
}) {
  if (!at) return <span className="text-muted-foreground">{none}</span>;
  return (
    <span className="flex min-w-0 items-center gap-2">
      {summary && (
        <span className="min-w-0 truncate text-compact text-foreground/80">
          {summary}
        </span>
      )}
      <span className="shrink-0">
        <TableDateDisplay dateString={at} relative relativeDays={5} />
      </span>
    </span>
  );
}

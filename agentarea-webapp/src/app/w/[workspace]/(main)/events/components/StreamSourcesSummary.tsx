import { useTranslations } from "next-intl";
import SourceMark from "@/components/SourceMark";
import type { SourceDisplay } from "@/lib/sourceDisplay";

/**
 * What a stream is fed by, in one line: the marks of its first sources and
 * their names, the rest as a count. The platform's stream is fed by the
 * agents' tasks.
 */
export default function StreamSourcesSummary({
  sources,
  platform,
}: {
  sources: SourceDisplay[];
  platform: boolean;
}) {
  const t = useTranslations("EventsPage.streams");
  if (platform) return <span>{t("platformSources")}</span>;
  if (sources.length === 0) return <span>{t("noSources")}</span>;
  // Alike sources (three plain webhooks) read as one name with a count.
  const alike = new Map<string, { source: SourceDisplay; count: number }>();
  for (const source of sources) {
    const seen = alike.get(source.name);
    if (seen) seen.count += 1;
    else alike.set(source.name, { source, count: 1 });
  }
  const groups = [...alike.values()];
  const shown = groups.slice(0, 2);
  const rest = groups.length - shown.length;
  return (
    <span
      className="flex min-w-0 items-center gap-2"
      title={sources.map((s) => s.name).join("\n")}
    >
      <span className="flex shrink-0 items-center -space-x-1">
        {groups.slice(0, 3).map(({ source }, i) => (
          <span
            key={i}
            className="grid h-[18px] w-[18px] place-items-center rounded-[5px] bg-background ring-1 ring-border"
          >
            <SourceMark
              identity={source.identity}
              hueKey={source.name}
              inline
              className="h-3 w-3"
            />
          </span>
        ))}
      </span>
      <span className="min-w-0 truncate">
        {shown
          .map(({ source, count }) =>
            count > 1 ? `${source.name} ×${count}` : source.name
          )
          .join(", ")}
      </span>
      {rest > 0 && (
        <span className="shrink-0">{t("moreSources", { count: rest })}</span>
      )}
    </span>
  );
}

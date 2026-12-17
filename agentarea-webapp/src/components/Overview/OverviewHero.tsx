import type { ReactNode } from "react";
import { HeroDescription } from "./HeroDescription";

/**
 * The band at the top of a detail page's overview: the entity's mark, its name
 * with an optional status, a one-line description and a dot-separated meta row
 * of `HeroMeta` items. Shared by the agent, trigger and project overviews.
 */
export function OverviewHero({
  mark,
  title,
  status,
  description,
  showMoreLabel,
  showLessLabel,
  meta,
}: {
  /** 34px identity tile; it brings its own `mt-0.5` to sit on the title line. */
  mark: ReactNode;
  title: ReactNode;
  status?: ReactNode;
  description?: string | null;
  showMoreLabel: string;
  showLessLabel: string;
  meta?: ReactNode;
}) {
  return (
    <header className="border-b border-border bg-background md:shrink-0">
      <div className="w-full px-4 py-3">
        <div className="flex items-start gap-3">
          {mark}

          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2.5">
              <h2 className="m-0 text-section-title font-semibold tracking-[-0.022em]">
                {title}
              </h2>
              {status}
            </div>

            {description && (
              <HeroDescription
                text={description}
                showMoreLabel={showMoreLabel}
                showLessLabel={showLessLabel}
              />
            )}

            {meta && (
              <div className="mt-1 flex flex-wrap items-center gap-y-1 text-caption text-muted-foreground">
                {meta}
              </div>
            )}
          </div>
        </div>
      </div>
    </header>
  );
}

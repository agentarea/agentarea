import { Package } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Hint } from "@/components/ui/hint";
import { cn } from "@/lib/utils";

/** The bundle install a skill or an agent came from. */
export function BundleBadge({
  label,
  title,
  className,
  wrapperClassName,
}: {
  /** Translated, the bundle's name in it. */
  label: string;
  title?: string;
  className?: string;
  /** Classes of the hover anchor around the badge, to place it in a row. */
  wrapperClassName?: string;
}) {
  const badge = (
    <Badge
      variant="secondary"
      size="sm"
      className={cn(
        "max-w-[200px] gap-1 whitespace-nowrap font-normal",
        className
      )}
    >
      <Package aria-hidden className="h-3 w-3 shrink-0" />
      <span className="truncate">{label}</span>
    </Badge>
  );
  // The badge is no ref-forwarding element, so the hint anchors on a span.
  return title ? (
    <Hint label={title}>
      <span className={cn("inline-flex min-w-0", wrapperClassName)}>
        {badge}
      </span>
    </Hint>
  ) : (
    badge
  );
}

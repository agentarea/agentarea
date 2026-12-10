import SourceMark from "@/components/SourceMark";
import { sourceTypeIdentity } from "@/lib/entity-identity";
import type { SourceType } from "@/lib/sourceTypes";

/**
 * A kind of source, drawn from its catalog entry: its artwork, else the
 * stream glyph. A source of its own is drawn by `SourceMark` over its
 * `sourceDisplay` identity.
 */
export default function SourceTypeMark({
  type,
  slug,
  size = 28,
  inline = false,
  className = "h-4 w-4",
}: {
  type: SourceType | null | undefined;
  /** The source's slug, when its entry may be missing from the catalog. */
  slug?: string | null;
  size?: number;
  inline?: boolean;
  className?: string;
}) {
  return (
    <SourceMark
      identity={sourceTypeIdentity(type)}
      hueKey={type?.slug ?? slug ?? "stream"}
      size={size}
      inline={inline}
      className={className}
    />
  );
}

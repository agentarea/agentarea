import EntityMark from "@/components/EntityMark";
import { EntityAvatar } from "@/components/ui/entity-avatar";
import { deterministicHue } from "@/lib/avatar-hue";
import type { EntityIdentity } from "@/lib/entity-identity";

/**
 * Where events come from: a logo, else initials, else the stream glyph.
 * `inline` is the bare mark for a feed row, a select row or a chip; the
 * default is the graphite tile hued by `hueKey`, for list rows.
 */
export default function SourceMark({
  identity,
  hueKey,
  size = 28,
  inline = false,
  className = "h-4 w-4",
}: {
  identity: EntityIdentity;
  hueKey: string;
  size?: number;
  inline?: boolean;
  className?: string;
}) {
  const mark = (
    <EntityMark
      identity={identity}
      className={inline ? className : "h-full w-full"}
      glyphClassName="text-muted-foreground"
    />
  );
  if (inline) return mark;
  return (
    <EntityAvatar
      size={size}
      hue={deterministicHue(hueKey)}
      icon={mark}
      iconScale={identity.sources.length ? 0.68 : 0.5}
      aria-hidden
    />
  );
}

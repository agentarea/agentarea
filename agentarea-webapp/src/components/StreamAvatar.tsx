import type { StreamResponse } from "@/api/client/types.gen";
import { EntityAvatar } from "@/components/ui/entity-avatar";
import { deterministicHue } from "@/lib/avatar-hue";
import { EntityIcon } from "@/lib/entity-icons";
import { isPlatformStream } from "@/lib/platformStream";

/** The stream's tile in the house style: graphite, hued by its id. */
export function StreamAvatar({
  stream,
  size,
}: {
  stream: Pick<StreamResponse, "id" | "kind">;
  size: number;
}) {
  return (
    <EntityAvatar
      size={size}
      hue={deterministicHue(stream.id)}
      icon={
        <EntityIcon
          kind={isPlatformStream(stream) ? "platformStream" : "stream"}
        />
      }
      aria-hidden
    />
  );
}

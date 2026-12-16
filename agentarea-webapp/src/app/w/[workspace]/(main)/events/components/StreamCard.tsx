import type { ReactNode } from "react";
import type { StreamResponse } from "@/api/client/types.gen";
import LinkedCard from "@/components/LinkedCard/LinkedCard";
import { EntityAvatar } from "@/components/ui/entity-avatar";
import { deterministicHue } from "@/lib/avatar-hue";
import { EntityIcon } from "@/lib/entity-icons";
import { isPlatformStream } from "@/lib/platformStream";

/** The stream's tile in the house style: graphite, hued by its id. */
export function StreamAvatar({
  stream,
  size,
}: {
  stream: StreamResponse;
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

/** A stream in the grid: a LinkedCard like a project's, opening its feed. */
export default function StreamCard({
  stream,
  sources,
  lastEvent,
}: {
  stream: StreamResponse;
  /** What feeds it, as the table's Sources column shows it. */
  sources: ReactNode;
  /** What it last received, as the table's Last event column shows it. */
  lastEvent: ReactNode;
}) {
  return (
    <LinkedCard
      href={`/events/${stream.id}`}
      title={stream.name}
      bareIcon
      icon={<StreamAvatar stream={stream} size={40} />}
      subtitle={
        stream.description ? (
          <span className="line-clamp-2 basis-full">{stream.description}</span>
        ) : undefined
      }
    >
      <div className="flex min-w-0 flex-col gap-1.5 text-caption text-muted-foreground">
        <span className="min-w-0">{sources}</span>
        <span className="min-w-0">{lastEvent}</span>
      </div>
    </LinkedCard>
  );
}

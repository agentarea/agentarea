import { EntityAvatar } from "@/components/ui/entity-avatar";
import {
  StatusIndicator,
  type StatusKind,
} from "@/components/ui/status-indicator";
import {
  resolveAgentIdentity,
  type AgentIdentityInput,
} from "@/lib/agent-identity";
import { agentSprite, SPRITE_CELLS, spriteCell } from "@/lib/agent-sprite";
import { avatarHueStyle } from "@/lib/avatar-hue";
import { cn } from "@/lib/utils";

export type AgentAvatarAgent = AgentIdentityInput;

type AgentAvatarProps = {
  agent: AgentAvatarAgent;
  /** A named size, or the tile's side in px for a one-off like a page hero. */
  size?: "xs" | "sm" | "md" | "lg" | number;
  className?: string;
  status?: "idle" | "running" | "hitl" | "error" | "paused" | null;
};

const SIZE_PX: Record<NonNullable<AgentAvatarProps["size"]>, number> = {
  xs: 20,
  sm: 24,
  md: 36,
  lg: 48,
};

type Activity = NonNullable<AgentAvatarProps["status"]>;

const STATUS_KIND: Record<Activity, StatusKind> = {
  idle: "active",
  running: "running",
  hitl: "attention",
  error: "failed",
  paused: "paused",
};

/**
 * An agent, wherever one is listed: a pixel robot drawn from its id, white on
 * a tile of its hue. People wear initials on the same kind of tile, so the
 * face, not the colour, is what tells an agent from a person.
 */
export function AgentAvatar({
  agent,
  size = "sm",
  className,
  status,
}: AgentAvatarProps) {
  const { hue } = resolveAgentIdentity(agent);
  const px = typeof size === "number" ? size : SIZE_PX[size];
  const side = spriteCell(px) * SPRITE_CELLS;

  return (
    <span className={cn("relative inline-flex shrink-0", className)}>
      <EntityAvatar
        size={px}
        hue={hue}
        variant="pigment"
        iconScale={side / px}
        icon={<AgentSprite seed={agent.id || agent.name || "agent"} />}
        aria-hidden
      />
      {status && (
        <span className="absolute -right-1 -bottom-1 rounded-full bg-background p-0.5">
          <StatusIndicator
            kind={STATUS_KIND[status]}
            size="sm"
            aria-label={status}
            title={status}
            className="leading-none"
          />
        </span>
      )}
    </span>
  );
}

/** The sprite as one path of whole cells; the tile sizes it to whole pixels. */
function AgentSprite({ seed }: { seed: string }) {
  let d = "";
  agentSprite(seed).forEach((row, y) =>
    row.forEach((lit, x) => {
      if (lit) d += `M${x} ${y}h1v1h-1z`;
    })
  );
  return (
    <svg
      viewBox={`0 0 ${SPRITE_CELLS} ${SPRITE_CELLS}`}
      fill="currentColor"
      shapeRendering="crispEdges"
      aria-hidden="true"
    >
      <path d={d} />
    </svg>
  );
}

export function AgentColorStripe({
  agent,
  className,
}: {
  agent: AgentAvatarAgent;
  className?: string;
}) {
  const { hue } = resolveAgentIdentity(agent);
  return (
    <span
      className={cn(
        "avatar-hue-fill inline-block w-1 self-stretch rounded-full",
        className
      )}
      style={avatarHueStyle(hue)}
      aria-hidden="true"
    />
  );
}

// Agent visual identity: which hue tints an agent. Colour is derived from the
// agent's id and nothing else; see `@/lib/avatar-hue` for the ramp. The face
// the hue tints is drawn from the same id by `@/lib/agent-sprite`.

import {
  deterministicHue,
  isAvatarHue,
  type AvatarHue,
} from "@/lib/avatar-hue";

export interface AgentIdentityInput {
  id: string;
  name?: string | null;
  /** A name from the avatar ramp, once the agent has been given one. */
  hue?: string | null;
}

export function resolveAgentIdentity(agent: AgentIdentityInput): {
  hue: AvatarHue;
} {
  return {
    hue: isAvatarHue(agent.hue)
      ? agent.hue
      : deterministicHue(agent.id || agent.name || "agent"),
  };
}

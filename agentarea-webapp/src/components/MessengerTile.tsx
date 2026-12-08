import type { ComponentType, SVGProps } from "react";
import { SlackIcon, TelegramIcon } from "@/components/brand-icons";
import { EntityAvatar } from "@/components/ui/entity-avatar";
import { deterministicHue } from "@/lib/avatar-hue";
import type { Messenger } from "@/lib/messenger-account";

const glyphs: Record<Messenger, ComponentType<SVGProps<SVGSVGElement>>> = {
  telegram: TelegramIcon,
  slack: SlackIcon,
};

/** A messenger account's mark: the messenger's glyph on a graphite tile. */
export function MessengerTile({
  provider,
  size = 32,
}: {
  provider: Messenger;
  size?: number;
}) {
  const Glyph = glyphs[provider];
  return (
    <EntityAvatar
      size={size}
      hue={deterministicHue(provider)}
      iconScale={0.56}
      icon={<Glyph className="text-foreground" />}
      aria-hidden
    />
  );
}

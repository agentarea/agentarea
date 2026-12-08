import { EntityAvatar, nameInitials } from "@/components/ui/entity-avatar";
import { deterministicHue } from "@/lib/avatar-hue";

interface PersonAvatarProps {
  /** The person's user id: their colour, the same on every surface. */
  id: string | null | undefined;
  /** Display name or email; initials come from it. */
  name?: string | null;
  /** The provider's picture, when there is one. */
  src?: string | null;
  size?: number;
  className?: string;
}

/**
 * A person, as every surface draws them. One component so that a person keeps
 * one colour and one set of initials wherever they appear; a person nobody
 * could resolve is a neutral "?".
 */
export function PersonAvatar({
  id,
  name,
  src,
  size = 24,
  className,
}: PersonAvatarProps) {
  const label = name?.includes("@") ? name.slice(0, name.indexOf("@")) : name;
  const text = label?.trim() ? nameInitials(label) : "?";
  if (!id) {
    return (
      <EntityAvatar
        size={size}
        variant="soft"
        text={text}
        className={className}
        aria-hidden
      />
    );
  }
  return (
    <EntityAvatar
      size={size}
      variant="pigment"
      hue={deterministicHue(id)}
      text={text}
      src={src || undefined}
      className={className}
      aria-hidden
    />
  );
}

export default PersonAvatar;

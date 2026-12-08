/** The messengers a bot links accounts from, by the provider the API names. */
export const MESSENGERS = {
  telegram: "Telegram",
  slack: "Slack",
} as const;

export type Messenger = keyof typeof MESSENGERS;

export function isMessenger(provider: string): provider is Messenger {
  return Object.hasOwn(MESSENGERS, provider);
}

/** A messenger account as the API names it: the id, and what the messenger showed when it was linked. */
export interface MessengerAccountNames {
  external_id: string;
  username?: string | null;
  display_name?: string | null;
}

/** `@username · First Last`, either part alone, or the account id when the messenger named nothing. */
export function messengerAccountLabel(account: MessengerAccountNames): string {
  const parts = [
    account.username ? `@${account.username}` : null,
    account.display_name?.trim() || null,
  ].filter((part): part is string => Boolean(part));
  return parts.length > 0 ? parts.join(" · ") : account.external_id;
}

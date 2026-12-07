import { getFormatter, getTranslations } from "next-intl/server";
import { MessengerTile } from "@/components/MessengerTile";
import { Button } from "@/components/ui/button";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { listExternalIdentities } from "@/lib/api";
import { isMessenger, messengerAccountLabel } from "@/lib/messenger-account";
import {
  linkTelegramAction,
  unlinkMessengerAction,
} from "../messenger-actions";
import SettingsRow from "./SettingsRow";
import { SettingsSection } from "./SettingsSection";

const telegramTile = <MessengerTile provider="telegram" />;

/**
 * Messenger accounts the platform recognises as the caller. A bot answers only
 * linked people it is allowed to; linking starts from the bot itself, whose
 * reply links the account in one confirmation.
 */
export default async function MessengersSection({
  linkBot,
}: {
  /** The bot an older reply sent the caller here from; linking goes through it. */
  linkBot?: string;
}) {
  const t = await getTranslations("SettingsPage.messengers");
  const format = await getFormatter();
  const result = await listExternalIdentities();
  const links = (result.data ?? []).flatMap((link) =>
    isMessenger(link.provider) ? [{ ...link, provider: link.provider }] : []
  );

  return (
    <div id="messengers">
      <SettingsSection
        title={t("title")}
        description={
          links.length > 0
            ? `${t("description")} ${t("linkAnotherHint")}`
            : t("description")
        }
      >
        {links.map((link) => {
          const named = Boolean(link.username || link.display_name);
          const date = format.dateTime(new Date(link.linked_at), {
            dateStyle: "medium",
          });
          return (
            <SettingsRow
              key={link.id}
              tile={<MessengerTile provider={link.provider} />}
              title={messengerAccountLabel(link)}
              description={
                <StatusIndicator kind="active" size="sm" className="mt-0.5">
                  {named
                    ? t("linkedAs", { id: link.external_id, date })
                    : t("linkedOn", { date })}
                </StatusIndicator>
              }
            >
              <form action={unlinkMessengerAction}>
                <input type="hidden" name="id" value={link.id} />
                <Button type="submit" variant="outline" size="xs">
                  {t("unlink")}
                </Button>
              </form>
            </SettingsRow>
          );
        })}
        {(linkBot || links.length === 0) && (
          <SettingsRow
            tile={telegramTile}
            title="Telegram"
            description={
              linkBot ? t("linkThrough", { bot: `@${linkBot}` }) : t("howTo")
            }
          >
            {linkBot && (
              <form action={linkTelegramAction}>
                <input type="hidden" name="bot" value={linkBot} />
                <Button type="submit" size="xs">
                  {t("link")}
                </Button>
              </form>
            )}
          </SettingsRow>
        )}
      </SettingsSection>
    </div>
  );
}

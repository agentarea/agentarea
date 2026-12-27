import { getTranslations } from "next-intl/server";
import ContentBlock from "@/components/ContentBlock";
import FeedSkeleton, {
  EventsRailSkeleton,
} from "./components/feed/FeedSkeleton";
import FeedToolbar from "./components/feed/FeedToolbar";

export default async function Loading() {
  const t = await getTranslations("EventsPage");
  return (
    <ContentBlock
      className="flex overflow-hidden p-0"
      header={{
        breadcrumb: [{ label: t("title") }],
        description: t("description"),
      }}
      subheader={<FeedToolbar streams={[]} sources={{}} />}
    >
      <EventsRailSkeleton />
      <div className="min-w-0 flex-1 overflow-hidden px-4 py-5">
        <FeedSkeleton />
      </div>
    </ContentBlock>
  );
}

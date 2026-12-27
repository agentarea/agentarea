import { getTranslations } from "next-intl/server";
import ContentBlock from "@/components/ContentBlock";
import EmptyState from "@/components/EmptyState";
import ProcessorsScene from "@/components/illustrations/ProcessorsScene";
import { listStreams, listStreamSubscriptions } from "@/lib/api";
import { streamFeedHref } from "@/lib/eventFeed";
import { isPlatformStream } from "@/lib/platformStream";
import { requireApiData } from "@/lib/server-resource";
import ProcessorsTable from "../components/ProcessorsTable";

export default async function StreamProcessorsPage({
  params,
}: {
  params: Promise<{ streamId: string }>;
}) {
  const { streamId } = await params;
  const [t, subscriptionsResult, streamsResult] = await Promise.all([
    getTranslations("EventsPage"),
    listStreamSubscriptions(streamId),
    listStreams(),
  ]);
  const processors = requireApiData(
    subscriptionsResult,
    "stream subscriptions"
  ).filter((sub) => sub.kind === "processor");
  const streamNames = Object.fromEntries(
    requireApiData(streamsResult, "streams").map((s) => [
      s.id,
      isPlatformStream(s) ? t("streams.platformName") : s.name,
    ])
  );

  return (
    <ContentBlock
      header={{
        breadcrumb: [
          { label: t("title"), href: "/events" },
          {
            label: streamNames[streamId] ?? t("list.unknownStream"),
            href: streamFeedHref(streamId),
          },
          { label: t("streamPage.processors") },
        ],
      }}
    >
      {processors.length === 0 ? (
        <EmptyState
          title={t("streamPage.noProcessors")}
          description={t("streamPage.noProcessorsDescription")}
          // A tab inside the stream, not a page of its own: a smaller picture.
          visual={<ProcessorsScene />}
          visualSize="md"
        />
      ) : (
        <ProcessorsTable processors={processors} streamNames={streamNames} />
      )}
    </ContentBlock>
  );
}

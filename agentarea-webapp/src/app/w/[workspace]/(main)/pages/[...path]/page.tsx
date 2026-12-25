import { getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";
import { Pencil } from "lucide-react";
import ContentBlock from "@/components/ContentBlock";
import EmptyState from "@/components/EmptyState/EmptyState";
import { HtmlPreview } from "@/components/files/html-preview";
import { ChangePageButton } from "@/components/files/page-actions";
import { PinButton } from "@/components/SidebarPins/PinButton";
import { Button } from "@/components/ui/button";
import WorkspaceLink from "@/components/WorkspaceLink";
import { readWorkspaceFileText } from "@/lib/api";
import { requireApiData } from "@/lib/server-resource";
import { isPagePath, pagePin, pageTitle } from "@/lib/sidebarPins";

interface Props {
  params: Promise<{ path: string[] }>;
}

/** An HTML file of the workspace as a page of its own. */
export default async function WorkspacePage({ params }: Props) {
  const path = (await params).path.map(decodeURIComponent).join("/");
  if (!isPagePath(path)) notFound();
  const t = await getTranslations("FilesPage");
  const result = await readWorkspaceFileText(path);
  const gone = result.status === 404;
  const html = gone ? null : requireApiData(result, "page");

  return (
    <ContentBlock
      className="overflow-hidden p-0"
      header={{
        breadcrumb: [
          { label: t("title"), href: "/files" },
          { label: pageTitle(path) },
        ],
        controls: (
          <div className="flex shrink-0 items-center gap-2">
            {!gone && (
              <>
                <ChangePageButton path={path} />
                <Button asChild variant="outline" size="xs">
                  <WorkspaceLink
                    href={`/files?file=${encodeURIComponent(path)}`}
                  >
                    <Pencil />
                    {t("editCode")}
                  </WorkspaceLink>
                </Button>
              </>
            )}
            <PinButton pin={pagePin(path)} />
          </div>
        ),
      }}
    >
      {html === null ? (
        <EmptyState title={t("pageGone")} description={path} />
      ) : (
        <HtmlPreview key={html} html={html} title={pageTitle(path)} />
      )}
    </ContentBlock>
  );
}

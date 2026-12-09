"use client";

import { useFormatter, useNow, useTranslations } from "next-intl";
import { History } from "lucide-react";
import type { ProjectFileInfo } from "@/api/client";
import { FileTypeIcon } from "@/components/Chat/utils/fileIcon";
import FormError from "@/components/FormError";
import {
  EmptyRow,
  FactRow,
  SectionCard,
  SectionCardHead,
  SoftTile,
} from "@/components/Overview/OverviewCard";
import WorkspaceLink from "@/components/WorkspaceLink";
import { useMarkdownTitles } from "./ProjectKeyDocsCard";

/** How many of the newest files the overview lists; the rest are a tab away. */
const MAX_FILES = 5;

/** The newest files of the project, with the way to all of them. */
export default function ProjectFilesCard({
  projectId,
  files,
  error,
  canUpload,
}: {
  projectId: string;
  files: ProjectFileInfo[];
  error: string | null;
  canUpload: boolean;
}) {
  const t = useTranslations("ProjectOverviewPage");
  const format = useFormatter();
  const now = useNow({ updateInterval: 60_000 });
  const filesHref = `/projects/${projectId}/files`;
  const newest = [...files]
    .sort((a, b) =>
      (b.last_modified ?? "").localeCompare(a.last_modified ?? "")
    )
    .slice(0, MAX_FILES);
  const titles = useMarkdownTitles(
    projectId,
    newest.map((file) => file.path)
  );

  return (
    <SectionCard>
      <SectionCardHead
        icon={<History />}
        title={t("recentChanges")}
        link={{ label: t("allFiles"), href: filesHref }}
      />
      {error ? (
        <div className="px-[15px] py-3">
          <FormError>{error}</FormError>
        </div>
      ) : newest.length > 0 ? (
        newest.map((file) => {
          const slash = file.path.lastIndexOf("/");
          const name = file.path.slice(slash + 1);
          return (
            <WorkspaceLink
              key={file.path}
              href={`${filesHref}?file=${encodeURIComponent(file.path)}`}
              className="block border-b border-border/60 transition-colors last:border-b-0 hover:bg-muted/40"
            >
              <FactRow
                tile={<SoftTile icon={<FileTypeIcon name={name} />} />}
                title={titles[file.path] ?? name}
                sub={file.path}
                trailing={
                  file.last_modified
                    ? format.relativeTime(new Date(file.last_modified), now)
                    : undefined
                }
              />
            </WorkspaceLink>
          );
        })
      ) : (
        <EmptyRow
          text={t("noFiles")}
          action={
            canUpload ? { label: t("uploadFiles"), href: filesHref } : undefined
          }
        />
      )}
    </SectionCard>
  );
}

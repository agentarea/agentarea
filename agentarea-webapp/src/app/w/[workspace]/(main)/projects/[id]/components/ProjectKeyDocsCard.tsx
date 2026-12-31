"use client";

import { useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import { BookOpen } from "lucide-react";
import { FileTypeIcon } from "@/components/Chat/utils/fileIcon";
import {
  FactRow,
  SectionCard,
  SectionCardHead,
  SoftTile,
} from "@/components/Overview/OverviewCard";
import WorkspaceLink from "@/components/WorkspaceLink";
import { apiProxyUrl } from "@/lib/api-proxy-url";
import { downloadProjectFileAction } from "@/lib/server-actions";
import { AGENTS_FILE } from "../../shared/projectContract";
import { keyDocuments, markdownTitle } from "./key-documents";

async function readTitle(projectId: string, path: string) {
  const result = await downloadProjectFileAction(projectId, path);
  const url = (result.data as { url?: string } | undefined)?.url;
  if (!url) return null;
  const response = await fetch(apiProxyUrl(url));
  return response.ok ? markdownTitle(await response.text()) : null;
}

/** The titles markdown files give themselves, read once per set of paths. */
export function useMarkdownTitles(
  projectId: string,
  paths: string[]
): Record<string, string> {
  const [titles, setTitles] = useState<Record<string, string>>({});
  const key = paths.filter((path) => /\.md$/i.test(path)).join("\n");

  useEffect(() => {
    let live = true;
    const wanted = key ? key.split("\n") : [];
    Promise.all(
      wanted.map((path) =>
        readTitle(projectId, path).then(
          (title) => [path, title] as const,
          (error: unknown) => {
            console.warn("Reading the title of", path, "failed", error);
            return [path, null] as const;
          }
        )
      )
    ).then((pairs) => {
      if (!live) return;
      setTitles(
        Object.fromEntries(
          pairs.filter((pair): pair is [string, string] => Boolean(pair[1]))
        )
      );
    });
    return () => {
      live = false;
    };
  }, [projectId, key]);

  return titles;
}

/** The pages to read first, by the titles they give themselves. */
export default function ProjectKeyDocsCard({
  projectId,
  paths,
  instructions,
}: {
  projectId: string;
  paths: string[];
  /** What the project tells its agents, shown as the file it stands for. */
  instructions: string | null;
}) {
  const t = useTranslations("ProjectOverviewPage");
  const docs = keyDocuments(paths);
  const titles = useMarkdownTitles(projectId, docs);

  if (docs.length === 0 && !instructions) return null;
  const filesHref = `/projects/${projectId}/files`;

  return (
    <SectionCard>
      <SectionCardHead icon={<BookOpen />} title={t("keyDocs")} />
      {docs.map((path) => {
        const name = path.split("/").pop() || path;
        return (
          <WorkspaceLink
            key={path}
            href={`${filesHref}?file=${encodeURIComponent(path)}`}
            className="block border-b border-border/60 transition-colors last:border-b-0 hover:bg-muted/40"
          >
            <FactRow
              tile={<SoftTile icon={<FileTypeIcon name={name} />} />}
              title={titles[path] ?? name.replace(/\.md$/i, "")}
              sub={path}
            />
          </WorkspaceLink>
        );
      })}
      {instructions && (
        <WorkspaceLink
          href={`/projects/${projectId}/settings`}
          className="block transition-colors hover:bg-muted/40"
        >
          <FactRow
            tile={<SoftTile icon={<FileTypeIcon name={AGENTS_FILE} />} />}
            title={AGENTS_FILE}
            sub={t("agentsFile")}
          />
        </WorkspaceLink>
      )}
    </SectionCard>
  );
}

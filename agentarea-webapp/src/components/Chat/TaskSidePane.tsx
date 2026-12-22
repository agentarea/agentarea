"use client";

import { useTranslations } from "next-intl";
import { Globe, X } from "lucide-react";
import { FileTabStrip } from "@/components/files/file-tabs";
import type { TabState } from "@/components/files/tab-state";
import { Button } from "@/components/ui/button";
import { Tabs, TabsContent } from "@/components/ui/tabs";
import { readSideTab, type SideTab } from "@/lib/task-side";
import { FileTypeIcon } from "./utils/fileIcon";

/** What is open beside a task's conversation, a tab each: browsers and files. */
export function TaskSidePane({
  tabs,
  browserName,
  onShow,
  onClose,
  onHide,
  children,
}: {
  tabs: TabState;
  browserName: (connectionId: string) => string;
  onShow: (id: string) => void;
  onClose: (id: string) => void;
  onHide: () => void;
  children: (tab: SideTab) => React.ReactNode;
}) {
  const t = useTranslations("TaskSide");
  const shown = tabs.active === null ? null : readSideTab(tabs.active);
  if (tabs.active === null || !shown) return null;
  const describe = (id: string) => {
    const tab = readSideTab(id);
    if (tab?.kind === "browser") {
      const name = browserName(tab.connectionId);
      return { name, title: name, icon: <Globe className="h-3.5 w-3.5" /> };
    }
    const path = tab?.path ?? id;
    const name = path.split("/").pop() || path;
    return {
      name,
      title: path,
      icon: <FileTypeIcon name={name} className="h-3.5 w-3.5" />,
    };
  };
  return (
    <aside
      aria-label={t("title")}
      className="h-full w-[min(960px,55vw)] shrink-0 border-l bg-background max-md:fixed max-md:inset-0 max-md:z-40 max-md:w-full"
    >
      <Tabs
        value={tabs.active}
        onValueChange={onShow}
        className="flex h-full flex-col"
      >
        <div className="flex shrink-0 items-center border-b pr-1.5">
          <FileTabStrip
            open={tabs.open}
            active={tabs.active}
            onClose={onClose}
            describe={describe}
          />
          <Button
            size="icon"
            variant="ghost"
            className="h-6 w-6 text-muted-foreground"
            aria-label={t("close")}
            onClick={onHide}
          >
            <X className="h-3.5 w-3.5" />
          </Button>
        </div>
        <TabsContent
          key={tabs.active}
          value={tabs.active}
          className="mt-0 flex min-h-0 flex-1 flex-col"
        >
          {children(shown)}
        </TabsContent>
      </Tabs>
    </aside>
  );
}

"use client";

import { CountSegmentedControl } from "@/components/ui/count-segmented-control";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";

/** The screens of one app; each has an address of its own. */
export function AppViews({
  views,
  current,
}: {
  views: { value: string; label: string; href: string }[];
  current: string;
}) {
  const router = useWorkspaceRouter();
  return (
    <CountSegmentedControl
      items={views}
      value={current}
      onChange={(value) => {
        const view = views.find((each) => each.value === value);
        if (view) router.push(view.href);
      }}
      layoutId="app-views"
    />
  );
}

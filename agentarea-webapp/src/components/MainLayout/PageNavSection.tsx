"use client";

import {
  createContext,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import type { LucideIcon } from "lucide-react";

export type PageNavItem = {
  title: string;
  url: string;
  icon: LucideIcon;
  /** Shown but not yet there: a greyed row with this note instead of a link. */
  soon?: string;
};

export type PageNavSection = {
  /** Already translated: it names the thing the page is about. */
  label: string;
  /** Its picture (an agent's avatar), drawn beside the label. */
  mark?: ReactNode;
  /** The pages, grouped; a group without a label heads the list. */
  groups: { label?: string; items: PageNavItem[] }[];
};

type PageNavSectionState = {
  section: PageNavSection | null;
  setSection: (section: PageNavSection | null) => void;
};

const PageNavSectionContext = createContext<PageNavSectionState | null>(null);

/**
 * The sections of the page open now (an agent's overview, tasks, settings),
 * which the sidebar shows under its main rows while that page is open.
 */
export function PageNavSectionProvider({ children }: { children: ReactNode }) {
  const [section, setSection] = useState<PageNavSection | null>(null);
  const value = useMemo(() => ({ section, setSection }), [section]);
  return (
    <PageNavSectionContext.Provider value={value}>
      {children}
    </PageNavSectionContext.Provider>
  );
}

export function usePageNavSection(): PageNavSection | null {
  return useContext(PageNavSectionContext)?.section ?? null;
}

/**
 * Puts `section` in the sidebar for as long as the page that renders it is
 * open. Pass a memoized section: a new object each render is a new update.
 */
export function PageNavSectionSlot({ section }: { section: PageNavSection }) {
  const ctx = useContext(PageNavSectionContext);
  if (!ctx) {
    throw new Error("PageNavSectionSlot must be inside PageNavSectionProvider");
  }
  const { setSection } = ctx;
  useEffect(() => {
    setSection(section);
    return () => setSection(null);
  }, [section, setSection]);
  return null;
}

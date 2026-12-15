"use client";

import {
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { useTranslations } from "next-intl";
import { ChevronRight, type LucideIcon } from "lucide-react";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  SidebarGroup,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
  useSidebar,
} from "@/components/ui/sidebar";
import Link from "@/components/WorkspaceLink";
import { useWorkspacePathname } from "@/hooks/useWorkspaceNavigation";
import { activeNavUrl } from "@/lib/nav-active";
import { cn } from "@/lib/utils";

// useLayoutEffect has no meaning during SSR and React warns when it is called
// there, so the server falls back to the passive one it can actually run.
const useIsomorphicLayoutEffect =
  typeof window === "undefined" ? useEffect : useLayoutEffect;

type NavItem = {
  title: string;
  titleKey?: string;
  url: string;
  icon?: LucideIcon;
  isActive?: boolean;
  items?: {
    title: string;
    titleKey?: string;
    url: string;
  }[];
};

type NavSection = {
  label?: string;
  labelKey?: string;
  icon?: LucideIcon;
  collapsible?: boolean;
  items: NavItem[];
};

// Rest/hover/active look of a sidebar link. Shared with the header shortcuts
// (New task, Inbox) so every clickable row in the sidebar reacts the same way.
export const navItemClassName = cn(
  // Smoothly animate color/background changes when the active item switches
  "transition-colors duration-200 [&>svg]:transition-colors [&>svg]:duration-200",
  // One scale for every row: 13px label, 16px icon drawn at 1.75 so it weighs
  // what the text weighs; the icon a step lighter than the label
  "text-[13px] [&>svg]:[stroke-width:1.75]",
  "[&>svg]:text-zinc-500 dark:[&>svg]:text-zinc-400",
  // Active: neutral gray bg (darker than hover, not bluish), distinct from hover
  "data-[active=true]:bg-zinc-200/80 dark:data-[active=true]:bg-zinc-700/50",
  // Active: no bold, normal text color
  "data-[active=true]:font-normal data-[active=true]:text-foreground",
  // Active: icon turns slightly blue
  "[&[data-active=true]>svg]:text-primary dark:[&[data-active=true]>svg]:text-primary"
);

const getSectionId = (section: NavSection, index: number) =>
  section.labelKey ?? section.label ?? `section-${index}`;

const sectionHasActivePath = (section: NavSection, activeUrl: string | null) =>
  section.items.some(
    (item) =>
      item.url === activeUrl || item.items?.some((sub) => sub.url === activeUrl)
  );

const navUrls = (sections: NavSection[]) =>
  sections.flatMap((section) =>
    section.items.flatMap((item) => [
      item.url,
      ...(item.items?.map((sub) => sub.url) ?? []),
    ])
  );

function NavSectionGroup({
  section,
  activeUrl,
  isIconSidebar,
  open,
  onOpenChange,
  children,
}: {
  section: NavSection;
  activeUrl: string | null;
  isIconSidebar: boolean;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  children: ReactNode;
}) {
  const t = useTranslations("Sidebar");
  const label = section.labelKey ? t(section.labelKey) : section.label;
  const collapsible = section.collapsible ?? Boolean(label);
  const Icon = section.icon;

  // On the icon rail a section is one icon; its pages open beside it.
  if (collapsible && isIconSidebar && Icon) {
    return (
      <SidebarGroup className="py-0">
        <SidebarMenu>
          <SidebarMenuItem>
            <DropdownMenu modal={false}>
              <DropdownMenuTrigger asChild>
                <SidebarMenuButton
                  aria-label={label}
                  isActive={sectionHasActivePath(section, activeUrl)}
                  className={cn(
                    navItemClassName,
                    "data-[state=open]:bg-sidebar-accent"
                  )}
                >
                  <Icon />
                </SidebarMenuButton>
              </DropdownMenuTrigger>
              <DropdownMenuContent
                side="right"
                align="start"
                sideOffset={8}
                className="min-w-44"
                onCloseAutoFocus={(e) => e.preventDefault()}
              >
                <DropdownMenuLabel className="text-xs font-normal text-muted-foreground">
                  {label}
                </DropdownMenuLabel>
                {section.items.map((item) => (
                  <DropdownMenuItem
                    key={item.url}
                    asChild
                    className={cn(
                      "gap-2 text-[13px]",
                      item.url === activeUrl &&
                        "bg-zinc-200/80 dark:bg-zinc-700/50"
                    )}
                  >
                    <Link href={item.url}>
                      {item.icon && (
                        <item.icon
                          className="size-4 text-zinc-500 dark:text-zinc-400"
                          strokeWidth={1.75}
                        />
                      )}
                      {item.titleKey ? t(item.titleKey) : item.title}
                    </Link>
                  </DropdownMenuItem>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarGroup>
    );
  }

  if (!collapsible || isIconSidebar) {
    return (
      <SidebarGroup>
        {label && !isIconSidebar && (
          <SidebarGroupLabel>{label}</SidebarGroupLabel>
        )}
        {children}
      </SidebarGroup>
    );
  }

  // A collapsible section is a row like any other, its pages hang under it on
  // a guide line.
  return (
    <Collapsible open={open} onOpenChange={onOpenChange} asChild>
      <SidebarGroup className="py-0">
        <SidebarMenu>
          <SidebarMenuItem>
            <CollapsibleTrigger asChild>
              <SidebarMenuButton
                className={cn(navItemClassName, "group/section-trigger")}
              >
                {Icon && <Icon />}
                <span>{label}</span>
                <ChevronRight
                  aria-hidden="true"
                  className="ml-auto !size-3.5 transition-transform duration-200 group-data-[state=open]/section-trigger:rotate-90 motion-reduce:transition-none"
                />
              </SidebarMenuButton>
            </CollapsibleTrigger>
          </SidebarMenuItem>
        </SidebarMenu>
        <CollapsibleContent className="aa-collapsible">
          <div className="ml-[15px] border-l border-sidebar-border pb-1 pl-2">
            {children}
          </div>
        </CollapsibleContent>
      </SidebarGroup>
    </Collapsible>
  );
}

export function NavMain({
  sections,
  counts,
}: {
  sections: NavSection[];
  /** A count shown at the end of a row, keyed by the row's url. */
  counts?: Record<string, number>;
}) {
  const items = sections.flatMap((s) => s.items);
  const pathname = useWorkspacePathname();
  const activeUrl = useMemo(
    () => activeNavUrl(pathname, navUrls(sections)),
    [sections, pathname]
  );
  const activeSectionIds = useMemo(
    () =>
      sections
        .map((section, index) => getSectionId(section, index))
        .filter((_, index) => sectionHasActivePath(sections[index], activeUrl)),
    [sections, activeUrl]
  );
  const [openSections, setOpenSections] = useState<Set<string>>(
    () => new Set(activeSectionIds)
  );
  const [openCollapsibles, setOpenCollapsibles] = useState<Set<string>>(
    new Set()
  );
  const [hoveredDropdownId, setHoveredDropdownId] = useState<string | null>(
    null
  );
  const hoverCloseTimeoutRef = useRef<number | null>(null);
  const openOnHover = (id: string) => {
    if (hoverCloseTimeoutRef.current) {
      window.clearTimeout(hoverCloseTimeoutRef.current);
      hoverCloseTimeoutRef.current = null;
    }
    setHoveredDropdownId(id);
  };
  const closeOnHoverLeave = (id: string) => {
    hoverCloseTimeoutRef.current = window.setTimeout(() => {
      setHoveredDropdownId((prev) => (prev === id ? null : prev));
    }, 220);
  };
  const closeDropdownImmediately = () => {
    if (hoverCloseTimeoutRef.current) {
      window.clearTimeout(hoverCloseTimeoutRef.current);
      hoverCloseTimeoutRef.current = null;
    }
    setHoveredDropdownId(null);
  };
  const t = useTranslations("Sidebar");
  // cleanup hover close timeout on unmount
  useEffect(() => {
    return () => {
      if (hoverCloseTimeoutRef.current) {
        window.clearTimeout(hoverCloseTimeoutRef.current);
      }
    };
  }, []);
  // Sections open closed on every load, except the one holding the current
  // page; what the user opens stays open while the sidebar is mounted.
  useEffect(() => {
    setOpenSections((prev) =>
      activeSectionIds.every((id) => prev.has(id))
        ? prev
        : new Set([...prev, ...activeSectionIds])
    );
  }, [activeSectionIds]);

  // Восстанавливаем только открытые коллапсы из localStorage при инициализации
  useIsomorphicLayoutEffect(() => {
    const savedOpenCollapsibles = localStorage.getItem("navOpenCollapsibles");
    if (savedOpenCollapsibles) {
      try {
        const parsed: string[] = JSON.parse(savedOpenCollapsibles);
        setOpenCollapsibles(new Set(parsed));
      } catch (e) {
        console.warn("Failed to parse saved open collapsibles:", e);
      }
    }
  }, []);

  // Открываем соответствующий коллапс при изменении pathname (если активный пункт внутри него)
  useEffect(() => {
    // Если активный пункт верхнего уровня и он сам является коллапсом
    const currentActiveItem = items.find((item) => item.url === pathname);
    if (currentActiveItem?.items) {
      setOpenCollapsibles((prev: Set<string>) => {
        const next = new Set(prev);
        next.add(currentActiveItem.url);
        return next;
      });
      return;
    }

    // Иначе ищем родителя для активного подпункта
    const parentWithActiveSub = items.find((item) =>
      item.items?.some((sub) => sub.url === pathname)
    );
    if (parentWithActiveSub) {
      setOpenCollapsibles((prev: Set<string>) => {
        const next = new Set(prev);
        next.add(parentWithActiveSub.url);
        return next;
      });
    }
  }, [pathname, items]);

  // Сохраняем открытые коллапсы в localStorage при изменении
  useEffect(() => {
    localStorage.setItem(
      "navOpenCollapsibles",
      JSON.stringify(Array.from(openCollapsibles))
    );
  }, [openCollapsibles]);

  // Активность ссылки для точного совпадения и вложенных путей
  const isItemActive = (url: string) => url === activeUrl;

  // Проверяем, открыт ли коллапс
  const isCollapsibleOpen = (id: string) => openCollapsibles.has(id);

  const { state, isMobile } = useSidebar();

  return (
    <>
      {sections.map((section, sectionIndex) => {
        const sectionId = getSectionId(section, sectionIndex);
        const isIconSidebar = state === "collapsed" && !isMobile;
        const nested =
          !isIconSidebar &&
          (section.collapsible ?? Boolean(section.labelKey ?? section.label));
        return (
          <NavSectionGroup
            key={sectionId}
            section={section}
            activeUrl={activeUrl}
            isIconSidebar={isIconSidebar}
            open={openSections.has(sectionId)}
            onOpenChange={(next) =>
              setOpenSections((prev) => {
                const updated = new Set(prev);
                if (next) {
                  updated.add(sectionId);
                } else {
                  updated.delete(sectionId);
                }
                return updated;
              })
            }
          >
            <SidebarMenu>
              {section.items.map((item) => {
                if (item.items) {
                  // When collapsed, show a popout dropdown like TeamSwitcher/NavUser
                  if (state === "collapsed" && !isMobile) {
                    const isHovered = hoveredDropdownId === item.url;
                    return (
                      <SidebarMenuItem key={item.title}>
                        <DropdownMenu open={isHovered} modal={false}>
                          <DropdownMenuTrigger asChild>
                            <SidebarMenuButton
                              className="group/btn relative overflow-hidden transition-colors duration-200 hover:bg-zinc-100 dark:hover:bg-zinc-800 data-[state=open]:bg-zinc-100 dark:data-[state=open]:bg-zinc-800"
                              onMouseEnter={() => openOnHover(item.url)}
                              onMouseLeave={() => closeOnHoverLeave(item.url)}
                            >
                              {item.icon && (
                                <item.icon className="transition-colors group-hover/btn:text-primary" />
                              )}
                              {state === "collapsed" ? null : (
                                <span className="font-medium">
                                  {item.titleKey
                                    ? t(item.titleKey)
                                    : item.title}
                                </span>
                              )}
                              <div className="absolute left-0 top-1/2 -translate-y-1/2 w-[3px] h-0 bg-primary transition-[height] duration-300 group-hover/btn:h-6 rounded-r-full" />
                            </SidebarMenuButton>
                          </DropdownMenuTrigger>
                          <DropdownMenuContent
                            align="start"
                            side="right"
                            sideOffset={0}
                            className="animate-none data-[state=closed]:animate-none data-[state=open]:animate-none"
                            onMouseEnter={() => openOnHover(item.url)}
                            onMouseLeave={() => closeOnHoverLeave(item.url)}
                            onCloseAutoFocus={(e) => e.preventDefault()}
                          >
                            <DropdownMenuLabel className="text-xs text-muted-foreground">
                              {item.titleKey ? t(item.titleKey) : item.title}
                            </DropdownMenuLabel>
                            {item.items?.map((subItem) => (
                              <DropdownMenuItem
                                key={subItem.title}
                                className="cursor-pointer gap-2 p-2"
                                onSelect={closeDropdownImmediately}
                                asChild
                              >
                                <Link
                                  href={subItem.url}
                                  onClick={closeDropdownImmediately}
                                  className="flex cursor-pointer items-center gap-2"
                                >
                                  <ChevronRight className="size-3.5 shrink-0" />
                                  {subItem.titleKey
                                    ? t(subItem.titleKey)
                                    : subItem.title}
                                </Link>
                              </DropdownMenuItem>
                            ))}
                          </DropdownMenuContent>
                        </DropdownMenu>
                      </SidebarMenuItem>
                    );
                  }
                  // Expanded: keep collapsible behavior
                  return (
                    <Collapsible
                      key={item.title}
                      asChild
                      defaultOpen={isCollapsibleOpen(item.url)}
                      open={isCollapsibleOpen(item.url)}
                      onOpenChange={(open) => {
                        setOpenCollapsibles((prev) => {
                          const next = new Set(prev);
                          if (open) {
                            next.add(item.url);
                          } else {
                            next.delete(item.url);
                          }
                          return next;
                        });
                      }}
                      className="group/collapsible"
                    >
                      <SidebarMenuItem>
                        <CollapsibleTrigger asChild>
                          <SidebarMenuButton
                            tooltip={
                              item.titleKey ? t(item.titleKey) : item.title
                            }
                            className={cn(
                              "group/btn relative overflow-hidden transition-colors duration-200",
                              isItemActive(item.url)
                                ? "bg-zinc-100 dark:bg-zinc-800 font-medium text-primary"
                                : "hover:bg-zinc-50 dark:hover:bg-zinc-800/50"
                            )}
                          >
                            {item.icon && (
                              <item.icon
                                className={cn(
                                  "transition-colors duration-200",
                                  isItemActive(item.url)
                                    ? "text-primary"
                                    : "text-zinc-500 group-hover/btn:text-zinc-900 dark:text-zinc-400 dark:group-hover/btn:text-zinc-100"
                                )}
                              />
                            )}
                            <span
                              className={cn(
                                "transition-colors",
                                isItemActive(item.url) ? "text-primary" : ""
                              )}
                            >
                              {item.titleKey ? t(item.titleKey) : item.title}
                            </span>

                            {/* Active indicator strip */}
                            {isItemActive(item.url) && (
                              <div className="absolute left-0 top-1/2 -translate-y-1/2 w-[3px] h-6 bg-primary rounded-r-full" />
                            )}

                            <ChevronRight className="ml-auto transition-transform duration-200 group-data-[state=open]/collapsible:rotate-90 text-zinc-400 group-hover/btn:text-zinc-600 dark:group-hover/btn:text-zinc-300" />
                          </SidebarMenuButton>
                        </CollapsibleTrigger>
                        <CollapsibleContent>
                          <SidebarMenuSub>
                            {item.items?.map((subItem) => (
                              <SidebarMenuSubItem key={subItem.title}>
                                <SidebarMenuSubButton
                                  asChild
                                  isActive={isItemActive(subItem.url)}
                                  className={cn(
                                    "transition-colors duration-200 relative overflow-hidden",
                                    isItemActive(subItem.url)
                                      ? "bg-primary/5 text-primary font-medium"
                                      : "hover:bg-zinc-50 dark:hover:bg-zinc-800/50 text-zinc-500 dark:text-zinc-400 hover:text-zinc-900 dark:hover:text-zinc-100"
                                  )}
                                >
                                  <Link href={subItem.url}>
                                    {/* Dot indicator removed as requested */}
                                    <span>
                                      {subItem.titleKey
                                        ? t(subItem.titleKey)
                                        : subItem.title}
                                    </span>
                                  </Link>
                                </SidebarMenuSubButton>
                              </SidebarMenuSubItem>
                            ))}
                          </SidebarMenuSub>
                        </CollapsibleContent>
                      </SidebarMenuItem>
                    </Collapsible>
                  );
                }
                const count = counts?.[item.url] ?? 0;
                return (
                  <SidebarMenuItem key={item.url}>
                    <SidebarMenuButton
                      asChild
                      isActive={isItemActive(item.url)}
                      tooltip={item.titleKey ? t(item.titleKey) : item.title}
                      className={cn(navItemClassName, nested && "h-7")}
                    >
                      <Link href={item.url}>
                        {item.icon && !nested && <item.icon />}
                        <span>
                          {item.titleKey ? t(item.titleKey) : item.title}
                        </span>
                        {count > 0 && (
                          <span className="ml-auto rounded-full bg-[color:var(--status-attention)] px-1.5 text-[11px] font-semibold leading-4 text-white tabular-nums">
                            {count > 99 ? "99+" : count}
                          </span>
                        )}
                      </Link>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                );
              })}
            </SidebarMenu>
          </NavSectionGroup>
        );
      })}
    </>
  );
}

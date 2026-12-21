import React from "react";
import { ArrowLeft } from "lucide-react";
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@/components/ui/breadcrumb";
import { SidebarTrigger } from "@/components/ui/sidebar";
import Link from "@/components/WorkspaceLink";
import { cn } from "@/lib/utils";

/**
 * The subheader band under a page header. ContentBlock draws it from its
 * `subheader` prop; a page nested in another page's ContentBlock (an agent's
 * tab) draws it itself, so both look the same.
 */
export function ContentSubheader({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex h-[42px] shrink-0 items-center justify-between gap-3 border-b border-zinc-200 bg-white px-4 dark:border-zinc-700 dark:bg-zinc-800 md:gap-10 touch-targets">
      {children}
    </div>
  );
}

type ContentBlockProps = {
  children: React.ReactNode;
  subheader?: React.ReactNode;
  className?: string;
  showSidebarTrigger?: boolean;
  header?:
    | {
        title: string;
        description?: string;
        backLink?: {
          label?: string;
          href: string;
        };
        controls?: React.ReactNode;
      }
    | {
        /**
         * `onClick` makes a crumb a button, for a "page" that is URL state on
         * the same route (an item open over a list) rather than a link.
         */
        breadcrumb: { label: string; href?: string; onClick?: () => void }[];
        controls?: React.ReactNode;
        description?: string;
      };
};

export default function ContentBlock({
  children,
  header,
  className,
  subheader,
  showSidebarTrigger = true,
}: ContentBlockProps) {
  return (
    <div className="flex h-full flex-col overflow-hidden">
      {header && (
        <div className="flex shrink-0 min-h-[40px] flex-row items-center justify-between border-b border-zinc-200 bg-white px-2 sm:px-4 dark:border-zinc-700 dark:bg-zinc-800 touch-targets">
          {"title" in header ? (
            <>
              <div className="flex flex-col gap-1">
                <h1>{header.title}</h1>
                {header.description && (
                  <p className="note">{header.description}</p>
                )}

                {header.backLink && (
                  <Link
                    href={header.backLink.href}
                    className="note flex items-center gap-2 transition-colors duration-300 hover:text-accent"
                  >
                    <ArrowLeft className="h-4 w-4" />
                    {header.backLink.label || "Back"}
                  </Link>
                )}
              </div>
              {header.controls}
            </>
          ) : (
            <>
              {/* One line sits on the header's centre line with the
                controls; with a description under the breadcrumb the toggle
                stays level with the breadcrumb's first line instead. */}
              <div
                className={cn(
                  "flex min-w-0 gap-1.5 md:gap-2",
                  header.description ? "items-start" : "items-center"
                )}
              >
                {showSidebarTrigger && (
                  <>
                    <SidebarTrigger className="h-5 w-5" />
                    <div className="h-5 w-px bg-zinc-200 dark:bg-zinc-700" />
                  </>
                )}
                <div className="flex min-w-0 flex-col gap-1">
                  <Breadcrumb>
                    <BreadcrumbList className="min-w-0 gap-1 sm:gap-2.5 max-sm:text-xs max-sm:leading-[22px]">
                      {header.breadcrumb.map((item, index) => (
                        <React.Fragment key={`breadcrumb-${index}`}>
                          <BreadcrumbItem
                            className={cn(
                              "min-w-0",
                              index === header.breadcrumb.length - 1 && "flex-1"
                            )}
                          >
                            {index === header.breadcrumb.length - 1 ? (
                              <h1
                                aria-current="page"
                                className="block min-w-0 truncate text-[length:inherit] font-semibold leading-[inherit] text-foreground"
                              >
                                {item.label}
                              </h1>
                            ) : item.onClick ? (
                              <BreadcrumbLink asChild>
                                <button
                                  type="button"
                                  onClick={item.onClick}
                                  className="block min-w-0 max-w-[30vw] truncate"
                                >
                                  {item.label}
                                </button>
                              </BreadcrumbLink>
                            ) : item.href ? (
                              <BreadcrumbLink asChild>
                                <Link
                                  href={item.href || ""}
                                  className="block min-w-0 max-w-[30vw] truncate"
                                >
                                  {item.label}
                                </Link>
                              </BreadcrumbLink>
                            ) : (
                              <BreadcrumbPage className="block min-w-0 max-w-[30vw] truncate text-muted-foreground">
                                {item.label}
                              </BreadcrumbPage>
                            )}
                          </BreadcrumbItem>
                          {index < header.breadcrumb.length - 1 && (
                            <BreadcrumbSeparator />
                          )}
                        </React.Fragment>
                      ))}
                    </BreadcrumbList>
                  </Breadcrumb>
                </div>
              </div>
              {header.controls && (
                <div className="ml-2 flex shrink-0 items-center max-[767px]:gap-1">
                  {header.controls}
                </div>
              )}
            </>
          )}
        </div>
      )}
      {subheader && <ContentSubheader>{subheader}</ContentSubheader>}

      <div className={cn("h-full overflow-auto px-4 py-5", className)}>
        {children}
      </div>
    </div>
  );
}

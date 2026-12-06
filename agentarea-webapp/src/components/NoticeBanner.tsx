import { CircleAlert, Info } from "lucide-react";
import { cn } from "@/lib/utils";

const TONES = {
  /** A fact about the page: read-only, archived, managed elsewhere. */
  info: { Icon: Info, icon: "text-muted-foreground" },
  /** Something waits on the reader: the same mark as a status needing action. */
  attention: {
    Icon: CircleAlert,
    icon: "text-[color:var(--status-attention)]",
  },
} as const;

/** The one in-page banner (Design.md, "Status / banners"); at most one per page. */
export default function NoticeBanner({
  title,
  children,
  action,
  tone = "info",
  className,
}: {
  title: React.ReactNode;
  children?: React.ReactNode;
  action?: React.ReactNode;
  tone?: keyof typeof TONES;
  className?: string;
}) {
  const { Icon, icon } = TONES[tone];
  return (
    <div
      className={cn(
        "flex items-start gap-2.5 rounded-md border border-border bg-muted/40 px-3 py-2.5 text-sm text-foreground",
        className
      )}
    >
      <Icon
        aria-hidden
        strokeWidth={2}
        className={cn("mt-0.5 h-4 w-4 shrink-0", icon)}
      />
      <div className="min-w-0 flex-1">
        <div className="font-medium">{title}</div>
        {children && (
          <div className="mt-0.5 text-xs text-muted-foreground">{children}</div>
        )}
      </div>
      {action && <div className="shrink-0 self-center">{action}</div>}
    </div>
  );
}

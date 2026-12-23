import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

const brand = "border-transparent bg-accent-subtle text-accent-subtle-foreground";
const quiet = "border-transparent bg-muted text-foreground";
const danger = "border-transparent bg-status-danger/10 text-status-danger";
const success = "border-transparent bg-status-success/10 text-status-success";

const badgeVariants = cva(
  "inline-flex w-max items-center gap-1 rounded-full border transition-colors",
  {
    variants: {
      variant: {
        default: brand,
        secondary:
          "border-transparent bg-secondary text-secondary-foreground hover:bg-secondary/80",
        disabled: "border-transparent bg-muted text-muted-foreground",
        destructive: danger,
        outline: "text-foreground",
        light: "border-transparent bg-transparent text-muted-foreground",
        success,
        blue: brand,
        sky: brand,
        orange: quiet,
        yellow: quiet,
        gray: quiet,
        teal: brand,
        slate: quiet,
        emerald: success,
        zinc: quiet,
        rose: danger,
        neutral: quiet,
        amber: quiet,
        dark: "border-transparent bg-foreground text-background",
      },
      size: {
        default: "text-caption px-2.5 py-0.5",
        sm: "text-meta px-1.5 py-0.5",
      },
      // Opt-in hover/cursor affordance for clickable badges (links, filters…).
      interactive: {
        true: "cursor-pointer hover:border-link hover:bg-accent-subtle hover:text-accent-subtle-foreground",
        false: "",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
      interactive: false,
    },
  }
);

export interface BadgeProps
  extends React.HTMLAttributes<HTMLDivElement>,
    VariantProps<typeof badgeVariants> {
  size?: "default" | "sm";
}

function Badge({
  className,
  variant,
  size = "default",
  interactive,
  ...props
}: BadgeProps) {
  return (
    <div
      className={cn(badgeVariants({ variant, size, interactive }), className)}
      {...props}
    />
  );
}

export { Badge, badgeVariants };

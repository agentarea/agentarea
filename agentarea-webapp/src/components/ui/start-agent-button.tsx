"use client";

import * as React from "react";
import Image from "next/image";
import { Slot, Slottable } from "@radix-ui/react-slot";
import { ArrowRight } from "lucide-react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

/** Branded start action with the existing mark and animated arrow. */
const startAgentVariants = cva(
  "group relative flex w-full cursor-pointer items-center justify-center overflow-hidden uppercase tracking-[0.04em] transition-[transform,background-color,box-shadow] duration-150 ease-out hover:-translate-y-[1.5px] active:translate-y-0 active:scale-[0.992] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-foreground focus-visible:ring-offset-2 focus-visible:ring-offset-background disabled:cursor-not-allowed disabled:bg-muted disabled:text-muted-foreground disabled:shadow-none disabled:hover:translate-y-0",
  {
    variants: {
      light: {
        false: "border border-transparent bg-brand-action text-brand-action-foreground shadow-sm hover:bg-brand-action-hover dark:border-input",
        true: "border border-input bg-card text-card-foreground shadow-sm hover:bg-muted",
      },
      size: {
        // For a button sitting inside a row of text rather than leading a card.
        "2xs": "h-7 gap-2 rounded-[7px] px-3 text-meta",
        xs: "h-8 gap-3 rounded-[8px] px-4 text-meta",
        sm: "h-9 gap-3.5 rounded-[9px] px-4 text-caption",
        md: "h-11 gap-2 rounded-[11px] px-5 text-control",
        lg: "h-[52px] gap-2.5 rounded-[13px] px-6 text-control",
      },
    },
    defaultVariants: { size: "md", light: false },
  }
);

const ICON: Record<
  NonNullable<VariantProps<typeof startAgentVariants>["size"]>,
  number
> = {
  "2xs": 12,
  xs: 13,
  sm: 14,
  md: 16,
  lg: 18,
};

export interface StartAgentButtonProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof startAgentVariants> {
  asChild?: boolean;
  isLoading?: boolean;
  /** Drop the AgentArea mark where the button sits in a row of text. */
  showLogo?: boolean;
}

export const StartAgentButton = React.forwardRef<
  HTMLButtonElement,
  StartAgentButtonProps
>(({ asChild = false, size = "md", light = false, className, children, disabled, isLoading = false, showLogo = true, ...props }, ref) => {
  const Comp = asChild ? Slot : "button";
  const isDisabled = disabled || isLoading;
  const icon = ICON[size ?? "md"];

  return (
    <Comp
      ref={ref}
      className={cn(startAgentVariants({ size, light }), className)}
      disabled={asChild ? undefined : isDisabled}
      aria-disabled={asChild && isDisabled ? true : undefined}
      tabIndex={asChild && isDisabled ? -1 : undefined}
      {...props}
    >
      {showLogo ? (
        <Image
          src="/simple-logo.svg"
          alt=""
          aria-hidden="true"
          width={icon}
          height={icon}
          className={cn(
            "h-auto shrink-0 group-disabled:opacity-50",
            light && "invert dark:invert-0"
          )}
        />
      ) : null}
      <Slottable>
        {asChild ? children : <span>{children ?? "Start agent"}</span>}
      </Slottable>
      <ArrowRight
        aria-hidden="true"
        size={icon}
        className="go-next shrink-0 group-disabled:!translate-x-0"
      />
      <span
        aria-hidden="true"
        className={cn(
          "pointer-events-none absolute inset-y-0 left-[-45%] w-[38%] -skew-x-[18deg] opacity-0 group-hover:animate-ba-shine group-disabled:hidden",
          light
            ? "bg-[linear-gradient(100deg,transparent,hsl(var(--foreground)/0.08),transparent)]"
            : "bg-[linear-gradient(100deg,transparent,hsl(var(--brand-action-foreground)/0.22),transparent)]"
        )}
      />
    </Comp>
  );
});

StartAgentButton.displayName = "StartAgentButton";

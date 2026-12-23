import * as React from "react";
import { cn } from "@/lib/utils";

const Textarea = React.forwardRef<
  HTMLTextAreaElement,
  React.ComponentProps<"textarea"> & { variant?: "default" | "document" }
>(({ className, variant = "default", ...props }, ref) => {
  return (
    <textarea
      className={cn(
        variant === "document"
          ? "flex min-h-40 w-full resize-y rounded-sm border-0 bg-transparent px-0 py-2 text-body text-foreground outline-none placeholder:text-muted-foreground focus-visible:ring-1 focus-visible:ring-ring focus-visible:ring-offset-4 focus-visible:ring-offset-background disabled:cursor-not-allowed disabled:opacity-50"
          : "flex min-h-[60px] w-full rounded-md border border-input bg-card px-3 py-2 text-compact outline-none transition-colors duration-300 placeholder:text-muted-foreground focus:border-ring disabled:cursor-not-allowed disabled:opacity-50",
        className
      )}
      ref={ref}
      {...props}
    />
  );
});
Textarea.displayName = "Textarea";

export { Textarea };

"use client";

import Image from "next/image";
import { Hint } from "@/components/ui/hint";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

interface ModelBadgeProps {
  providerName?: string;
  /** Provider icon URL resolved by the backend (single source of truth). */
  iconUrl?: string | null;
  modelDisplayName?: string;
  configName?: string;
  className?: string;
  isLoading?: boolean;
  size?: "default" | "sm";
}

export default function ModelBadge({
  providerName,
  iconUrl,
  modelDisplayName,
  configName,
  className,
  isLoading = false,
  size = "default",
}: ModelBadgeProps) {
  const getModelName = () => {
    if (isLoading) return "Loading...";
    return modelDisplayName || configName || providerName || "Unknown model";
  };

  const isSm = size === "sm";
  const iconSize = isSm ? 14 : 16;

  // While loading show a neutral skeleton; once loaded render the real icon, or
  // nothing at all if the provider has none. No default/placeholder icons.
  const renderIcon = () => {
    if (isLoading) {
      return (
        <Skeleton
          className="rounded-sm"
          style={{ width: iconSize, height: iconSize }}
        />
      );
    }
    if (!iconUrl) return null;
    return (
      <Image
        src={iconUrl}
        alt={providerName || "Model"}
        width={iconSize}
        height={iconSize}
        className="shrink-0 rounded-sm"
        onError={(e) => {
          e.currentTarget.style.display = "none";
        }}
      />
    );
  };

  return (
    <Hint
      label={
        isLoading
          ? undefined
          : `${getModelName()}${providerName ? ` (${providerName})` : ""}`
      }
    >
      <div
        className={cn(
          "flex min-w-0 max-w-max items-center gap-1 rounded-md bg-muted",
          isSm ? "px-1.5 py-0.5" : "px-2 py-1",
          className
        )}
      >
        {renderIcon()}
        {isLoading ? (
          <Skeleton
            className={cn("rounded", isSm ? "h-2.5 w-12" : "h-3 w-16")}
          />
        ) : (
          // The provider name is the icon's job and the tooltip's; spelling it
          // out again turned every badge into "claude-sonnet-4 (openrouter)",
          // where the half that identifies the model got the least room.
          <span
            className={cn(
              "truncate whitespace-nowrap font-medium text-foreground",
              isSm ? "text-meta" : "text-caption"
            )}
          >
            {getModelName()}
          </span>
        )}
      </div>
    </Hint>
  );
}

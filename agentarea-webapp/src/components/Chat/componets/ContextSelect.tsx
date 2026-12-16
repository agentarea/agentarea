"use client";

import React from "react";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
} from "@/components/ui/select";
import { cn } from "@/lib/utils";

export interface ContextSelectOption {
  id: string;
  name: string;
  description?: string | null;
}

interface ContextSelectProps {
  icon: React.ComponentType<{ className?: string }>;
  label: string;
  value: string;
  disabled?: boolean;
  options: ContextSelectOption[];
  onValueChange: (value: string) => void;
  renderTriggerIcon?: (option: ContextSelectOption) => React.ReactNode;
  renderOptionIcon?: (option: ContextSelectOption) => React.ReactNode;
  className?: string;
}

export function ContextSelect({
  icon: Icon,
  label,
  value,
  disabled,
  options,
  onValueChange,
  renderTriggerIcon,
  renderOptionIcon,
  className,
}: ContextSelectProps) {
  const selectedOption = options.find((option) => option.id === value);

  return (
    <Select value={value} onValueChange={onValueChange} disabled={disabled}>
      <SelectTrigger
        aria-label={label}
        className={cn(
          "group h-7 w-fit min-w-0 max-w-full rounded-md border border-transparent bg-transparent pl-1.5 pr-1.5 text-left text-caption text-muted-foreground shadow-none sm:max-w-[14rem]",
          "transition-[background-color,color,border-radius] duration-150 ease-out hover:bg-popover/70 hover:text-muted-foreground",
          "hover:rounded-md focus:border-transparent focus:ring-0 focus-visible:ring-0 data-[state=open]:rounded-md data-[state=open]:bg-popover/80 data-[state=open]:text-muted-foreground",
          "[&>svg]:ml-2 [&>svg]:h-3.5 [&>svg]:w-3.5 [&>svg]:shrink-0 [&>svg]:text-muted-foreground [&>svg]:opacity-100 group-hover:[&>svg]:text-muted-foreground data-[state=open]:[&>svg]:text-muted-foreground",
          "dark:bg-transparent dark:text-muted-foreground dark:hover:bg-popover/80 dark:hover:text-muted-foreground dark:data-[state=open]:bg-popover/80 dark:data-[state=open]:text-muted-foreground dark:[&>svg]:text-muted-foreground dark:group-hover:[&>svg]:text-muted-foreground dark:data-[state=open]:[&>svg]:text-muted-foreground",
          className
        )}
      >
        <div className="flex min-w-0 flex-1 flex-nowrap items-center gap-1 overflow-hidden whitespace-nowrap">
          {selectedOption && renderTriggerIcon ? (
            renderTriggerIcon(selectedOption)
          ) : (
            <Icon className="inline-block h-3.5 w-3.5 shrink-0 text-muted-foreground transition-colors duration-150 group-hover:text-muted-foreground" />
          )}
          <span className="block min-w-0 flex-1 truncate whitespace-nowrap pb-px text-compact font-normal text-muted-foreground">
            {selectedOption?.name ?? label}
          </span>
        </div>
      </SelectTrigger>
      <SelectContent
        position="popper"
        sideOffset={8}
        className={cn(
          "w-[min(13rem,calc(100vw-2rem))] max-w-[calc(100vw-2rem)] overflow-hidden rounded-md border border-border/90 bg-popover p-1 text-foreground sm:w-auto sm:min-w-[14rem] lg:min-w-[15rem]",
          "shadow-[0_12px_32px_hsl(var(--palette-neutral-975)/0.1),0_2px_6px_hsl(var(--palette-neutral-975)/0.04)]",
          "dark:border-border dark:bg-popover/95 dark:text-foreground"
        )}
      >
        {options.map((option) => (
          <SelectItem
            key={option.id}
            value={option.id}
            className={cn(
              "min-h-8 rounded-sm py-1.5 pl-2 pr-8 text-compact font-normal text-foreground",
              "focus:bg-foreground/90 dark:text-background"
            )}
          >
            <span className="grid w-full min-w-0 grid-cols-[auto,minmax(0,1fr)] items-start gap-x-2">
              {renderOptionIcon ? (
                renderOptionIcon(option)
              ) : (
                <Icon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-muted-foreground" />
              )}
              <span className="flex min-w-0 max-w-full flex-col overflow-hidden">
                <span className="block w-full min-w-0 truncate leading-4">
                  {option.name}
                </span>
                {option.description ? (
                  <span className="block w-full min-w-0 truncate pt-0.5 text-meta font-normal text-muted-foreground">
                    {option.description}
                  </span>
                ) : null}
              </span>
            </span>
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

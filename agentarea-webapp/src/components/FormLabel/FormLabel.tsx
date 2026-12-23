"use client";

import { LucideIcon } from "lucide-react";
import { useTranslations } from "next-intl";
import { Label } from "@/components/ui/label";
import { cn } from "@/lib/utils";

type FormLabelProps = {
  icon?: LucideIcon;
  children: React.ReactNode;
  className?: string;
  required?: boolean;
  optional?: boolean;
  htmlFor?: string;
};

export default function FormLabel({
  htmlFor,
  children,
  className,
  icon: IconComponent,
  required,
  optional,
}: FormLabelProps) {
  const t = useTranslations("Common");

  return (
    <Label htmlFor={htmlFor} className={cn("label", className)}>
      {IconComponent && (
        <div className="rounded-sm bg-primary/10 p-[3px]">
          <IconComponent className="label-icon" style={{ strokeWidth: 1.5 }} />
        </div>
      )}
      {children}
      {required && <span className="text-body text-status-danger">*</span>}
      {optional && (
        <span className="text-caption text-muted-foreground">
          ({t("optional")})
        </span>
      )}
    </Label>
  );
}

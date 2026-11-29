"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { Loader2, type LucideIcon } from "lucide-react";
import FormError from "@/components/FormError";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { ModalFeaturedIcon } from "./ModalFeaturedIcon";

interface BaseModalProps {
  title: string | React.ReactNode;
  description: string | React.ReactNode;
  /** Shown under the description, e.g. a choice the confirmation depends on. */
  body?: React.ReactNode;
  /** Trigger element. Omit when the dialog is driven by `open`/`onOpenChange`. */
  children?: React.ReactNode;
  /** Return `false` to keep the dialog open, e.g. when the action failed. */
  onConfirm: () => void | boolean | Promise<void | boolean>;
  type: "delete" | "confirm";
  /** A glyph for the round icon that says what is confirmed, e.g. leaving. */
  icon?: LucideIcon;
  /** Overrides the default "Delete"/"Confirm" label on the confirm button. */
  confirmLabel?: React.ReactNode;
  /** Keeps the confirm button disabled, e.g. when the action would be refused. */
  confirmDisabled?: boolean;
  /** Shown inside the dialog, e.g. why the confirmed action failed. */
  error?: React.ReactNode;
  /**
   * Controlled mode — open the dialog from somewhere that can't host a
   * trigger (a dropdown-menu item, a keyboard shortcut…). Both must be passed.
   * `onOpenChange` alone is notified of open/close in uncontrolled mode.
   */
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
}

export default function BaseModal({
  title,
  description,
  body,
  children,
  onConfirm,
  type,
  icon,
  confirmLabel,
  confirmDisabled,
  error,
  open,
  onOpenChange,
}: BaseModalProps) {
  const [isLoading, setIsLoading] = useState(false);
  const [internalOpen, setInternalOpen] = useState(false);
  const tCommon = useTranslations("Common");

  const controlled = open !== undefined && onOpenChange !== undefined;
  const isOpen = controlled ? open : internalOpen;
  const setIsOpen = (next: boolean) => {
    if (!controlled) setInternalOpen(next);
    onOpenChange?.(next);
  };

  const handleConfirm = async () => {
    setIsLoading(true);
    let keepOpen = false;
    try {
      keepOpen = (await onConfirm()) === false;
    } finally {
      setIsLoading(false);
    }
    if (!keepOpen) setIsOpen(false);
  };

  return (
    <Dialog open={isOpen} onOpenChange={setIsOpen}>
      {children ? <DialogTrigger asChild>{children}</DialogTrigger> : null}
      <DialogContent className="max-w-[400px] overflow-hidden">
        <ModalFeaturedIcon
          type={type === "delete" ? "delete" : "success"}
          icon={icon}
        />
        <DialogHeader className="relative z-10 mt-3">
          <DialogTitle className="pb-2">{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        {body ? <div className="relative z-10">{body}</div> : null}
        {error ? (
          <FormError className="relative z-10">{error}</FormError>
        ) : null}
        <DialogFooter>
          <Button
            variant="outline"
            size="sm"
            onClick={() => setIsOpen(false)}
            disabled={isLoading}
          >
            {tCommon("cancel")}
          </Button>
          <Button
            size="sm"
            onClick={handleConfirm}
            disabled={isLoading || confirmDisabled}
            variant={type === "delete" ? "destructive" : "default"}
          >
            {confirmLabel ??
              (type === "delete" ? tCommon("delete") : tCommon("confirm"))}
            {isLoading && <Loader2 className="animate-spin" />}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

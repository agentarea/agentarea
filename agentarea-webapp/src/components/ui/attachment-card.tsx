import React, { useState } from "react";
import Image from "next/image";
import { Download, X } from "lucide-react";
import { FileTypeIcon } from "@/components/Chat/utils/fileIcon";
import { getFileTypeInfo, isImageFile } from "@/utils/fileUtils";
import { Button } from "./button";

interface AttachmentCardProps {
  file: File;
  onAction: () => void;
  actionType: "remove" | "download";
  className?: string;
}

export const AttachmentCard: React.FC<AttachmentCardProps> = ({
  file,
  onAction,
  actionType,
  className = "",
}) => {
  const [imagePreview, setImagePreview] = useState<string | null>(null);
  const [imageError, setImageError] = useState(false);
  const [imageLoading, setImageLoading] = useState(false);
  const fileInfo = getFileTypeInfo(file);
  const isImage = isImageFile(file);

  // Prepare action button visuals
  const actionSizeClass = actionType === "remove" ? "h-4 w-4" : "h-5 w-5";
  const actionLabel = `${actionType === "remove" ? "Remove" : "Download"} ${file.name}`;

  React.useEffect(() => {
    if (isImage && !imageError) {
      setImageLoading(true);
      const reader = new FileReader();
      reader.onload = (e) => {
        setImagePreview(e.target?.result as string);
        setImageLoading(false);
      };
      reader.onerror = () => {
        setImageError(true);
        setImageLoading(false);
      };
      reader.readAsDataURL(file);
    }
  }, [file, isImage, imageError]);

  if (isImage) {
    return (
      <div className={`relative inline-block ${className}`}>
        <div
          className={`relative flex h-12 w-12 flex-shrink-0 items-center justify-center rounded-lg border bg-muted`}
        >
          {imageLoading ? (
            <div className="h-6 w-6 animate-spin rounded-full border-2 border-border border-t-input" />
          ) : imagePreview && !imageError ? (
            <Image
              src={imagePreview}
              alt={file.name}
              width={48}
              height={48}
              className="h-full w-full rounded-lg object-cover"
              onError={() => setImageError(true)}
            />
          ) : (
            <FileTypeIcon
              name={file.name}
              mimeType={file.type}
              className="h-5 w-5"
            />
          )}

          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={onAction}
            aria-label={actionLabel}
            className={`${actionSizeClass} absolute -right-1 -top-1 flex-shrink-0 rounded-full bg-foreground p-0 text-background hover:bg-foreground`}
          >
            {actionType === "remove" ? <X /> : <Download />}
          </Button>
        </div>
      </div>
    );
  }

  return (
    <div
      className={`relative inline-flex h-12 items-center gap-2 rounded-lg border bg-card pl-1 pr-4 ${className}`}
    >
      <div
        className={`flex h-9 w-9 flex-shrink-0 items-center justify-center overflow-hidden rounded-lg bg-muted`}
      >
        <FileTypeIcon
          name={file.name}
          mimeType={file.type}
          className="h-5 w-5"
        />
      </div>

      <div className="min-w-0 flex-1">
        <div className="max-w-[160px] truncate text-caption font-medium text-foreground">
          {file.name}
        </div>
        <div className="text-caption text-muted-foreground">
          {fileInfo.type}
        </div>
      </div>

      <Button
        type="button"
        variant="ghost"
        size="sm"
        onClick={onAction}
        aria-label={actionLabel}
        className={`${actionSizeClass} absolute -right-1 -top-1 flex-shrink-0 rounded-full bg-foreground p-0 text-background hover:bg-foreground`}
      >
        {actionType === "remove" ? <X /> : <Download />}
      </Button>
    </div>
  );
};

export default AttachmentCard;

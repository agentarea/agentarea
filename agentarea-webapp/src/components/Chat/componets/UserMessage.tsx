import React from "react";
import { AttachmentCard } from "@/components/ui/attachment-card";
import Link from "@/components/WorkspaceLink";
import { useAuth } from "@/hooks/useAuth";
import { renderTextWithMentions } from "@/utils/mentions";
import { useFormatTimestamp } from "../../../utils/dateUtils";
import { AuthorAvatar, usePrincipalName } from "./MessageAuthor";
import MessageWrapper from "./MessageWrapper";

interface UserMessageProps {
  id: string;
  content: string;
  timestamp: string;
  files?: File[];
  /** The person who wrote it; their avatar and name head the message. */
  authorId: string | null;
}

export const UserMessage: React.FC<UserMessageProps> = ({
  id: _id,
  content,
  timestamp,
  files,
  authorId,
}) => {
  const formatTimestamp = useFormatTimestamp();
  const authorName = usePrincipalName(authorId);
  const { user } = useAuth();
  // Like a group chat: a name heads other people's messages, never your own.
  const showName = Boolean(authorName && authorId !== user?.id);
  const handleFileDownload = (file: File) => {
    const url = URL.createObjectURL(
      new Blob([file], { type: "application/octet-stream" })
    );
    const a = document.createElement("a");
    a.href = url;
    a.download = file.name;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    URL.revokeObjectURL(url);
  };

  return (
    <MessageWrapper
      type="user"
      avatar={
        authorId ? <AuthorAvatar id={authorId} name={authorName} /> : undefined
      }
    >
      <div className="min-w-0 max-w-[calc(100%-2.125rem)] sm:max-w-[76%]">
        <div className="rounded-2xl bg-accent-subtle px-4 py-2.5 text-body text-accent-subtle-foreground">
          {showName && (
            <div className="mb-0.5 text-caption font-medium text-muted-foreground">
              {authorName}
            </div>
          )}
          {content && (
            <div className="whitespace-pre-wrap break-words">
              {renderTextWithMentions(content).map((part, index) => {
                if (part.isMention && part.agentId) {
                  return (
                    <Link
                      key={index}
                      href={`/agents/${part.agentId}`}
                      target="_blank"
                      rel="noopener noreferrer"
                      onClick={(e) => e.stopPropagation()}
                      className="inline-block rounded bg-card/10 px-1 leading-[17px] text-muted-foreground underline decoration-input/30 underline-offset-2 hover:bg-card/20"
                    >
                      {part.text}
                    </Link>
                  );
                }
                return <span key={index}>{part.text}</span>;
              })}
            </div>
          )}
          {files && files.length > 0 && (
            <div className="flex flex-wrap gap-2 pt-3">
              {files.map((file, index) => (
                <AttachmentCard
                  key={index}
                  file={file}
                  onAction={() => handleFileDownload(file)}
                  actionType="download"
                />
              ))}
            </div>
          )}
        </div>
        {timestamp && (
          <div className="mt-1 px-1 text-right text-meta text-muted-foreground">
            {formatTimestamp(timestamp)}
          </div>
        )}
      </div>
    </MessageWrapper>
  );
};

export default UserMessage;

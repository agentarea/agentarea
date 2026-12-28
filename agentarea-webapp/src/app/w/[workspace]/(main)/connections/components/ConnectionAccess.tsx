import type { ReactNode } from "react";
import type { ApiResultLike } from "@/lib/api-errors";
import { ConnectionSharingSection, type ConnectionPerson } from "./ConnectionSharing";

/** A connection's Access tab: who may call through it, and through whose account. */
export default function ConnectionAccess({
  personal,
  isOwner,
  people,
  onShare,
  onLend,
  children,
}: {
  personal: boolean;
  isOwner: boolean;
  people: ConnectionPerson[];
  onShare: (shared: boolean) => Promise<ApiResultLike>;
  onLend: (userId: string, lent: boolean) => Promise<ApiResultLike>;
  children?: ReactNode;
}) {
  return (
    <div className="h-full overflow-y-auto bg-muted/20 px-4 py-5 font-sans">
      <div className="mx-auto flex w-full max-w-[1120px] flex-col gap-4">
        <ConnectionSharingSection
          personal={personal}
          isOwner={isOwner}
          people={people}
          onShare={onShare}
          onLend={onLend}
        />
        {children}
      </div>
    </div>
  );
}

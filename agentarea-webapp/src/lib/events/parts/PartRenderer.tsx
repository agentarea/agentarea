import React, { lazy, Suspense } from "react";
import type {
  A2UIActionHandler,
  HumanInputSecretValue,
} from "@/components/Chat/types";
import type { Part } from "../contract";
import { A2uiPart } from "./A2uiPart";
import { ArtifactPart } from "./ArtifactPart";
import { DelegationPart } from "./DelegationPart";
import { FormPart } from "./FormPart";
import { MessagePart } from "./MessagePart";
import { NoticePart } from "./NoticePart";
import { TextPart } from "./TextPart";
import { ToolPart } from "./ToolPart";

// The MCP Apps host (AppBridge, server actions) loads only for a transcript that opens an app.
const McpAppPart = lazy(() => import("./McpAppPart"));

interface PartRendererProps {
  part: Part;
  onToolInspect?: () => void;
  suppressUnavailableDetails?: boolean;
  interactionClosed?: boolean;
  onFormSubmit?: (
    inputRequestId: string,
    answers: Record<string, unknown>,
    secrets: Record<string, HumanInputSecretValue>
  ) => void;
  onA2UIAction?: A2UIActionHandler;
  /** An app part starts folded to one line: a later app of the same work is the one open. */
  appFolded?: boolean;
}

/** Dispatch a Part to its kind-specific renderer. */
export const PartRenderer: React.FC<PartRendererProps> = ({
  part,
  onToolInspect,
  suppressUnavailableDetails,
  interactionClosed,
  onFormSubmit,
  onA2UIAction,
  appFolded,
}) => {
  switch (part.kind) {
    case "llm":
      return <TextPart part={part} />;
    case "tool":
      return (
        <ToolPart
          part={part}
          onInspect={onToolInspect}
          suppressUnavailableDetails={suppressUnavailableDetails}
        />
      );
    case "form":
      return (
        <FormPart
          part={part}
          onSubmit={onFormSubmit}
          disabled={interactionClosed}
        />
      );
    case "artifact":
      return <ArtifactPart part={part} />;
    case "notice":
      return <NoticePart part={part} />;
    case "message":
      return <MessagePart part={part} />;
    case "delegation":
      return <DelegationPart part={part} />;
    case "app":
      return (
        <Suspense fallback={null}>
          <McpAppPart part={part} folded={appFolded} />
        </Suspense>
      );
    case "a2ui":
      return (
        <A2uiPart
          part={part}
          onAction={onA2UIAction}
          disabled={interactionClosed}
        />
      );
    default:
      return null;
  }
};

export default PartRenderer;

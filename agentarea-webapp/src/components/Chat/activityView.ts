import { chatMcpApp } from "@/lib/apps/mcp/chat";
import { stripA2UIFromStreamingContent } from "@/lib/events/a2ui";
import type { Part } from "@/lib/events/contract";
import type { CompletedRun } from "@/lib/events/reducer";
import { isUnavailableToolValue } from "./utils/toolDetails";

export interface ActivityRun {
  id: string;
  parts: Part[];
  completed: boolean;
  terminalType?: string;
  actionCount: number;
}

export type ActivitySegment =
  | { kind: "work"; run: ActivityRun }
  | { kind: "visible" | "answer"; part: Part }
  /** An MCP App a call opened; `folded` when a later app of the same stretch of work replaces it on screen. */
  | { kind: "app"; part: Part; folded: boolean };

function llmContent(part: Part): string {
  if (part.kind !== "llm") return "";
  const content = part.data.content ?? part.data.chunk;
  return typeof content === "string"
    ? stripA2UIFromStreamingContent(content).trim()
    : "";
}

function hasLlmContent(part: Part): boolean {
  return llmContent(part).length > 0;
}

/** Whether the rendered transcript already owns assistant-facing prose. */
export function hasVisibleAssistantContent(
  segments: ActivitySegment[]
): boolean {
  return segments.some((segment) =>
    segment.kind === "work"
      ? segment.run.parts.some(hasLlmContent)
      : hasLlmContent(segment.part)
  );
}

export function lastVisibleAssistantContent(
  segments: ActivitySegment[]
): string | null {
  for (const segment of [...segments].reverse()) {
    const parts =
      segment.kind === "work"
        ? [...segment.run.parts].reverse()
        : [segment.part];
    const part = parts.find(hasLlmContent);
    if (part) return llmContent(part);
  }
  return null;
}

function llmFailure(part: Part): string | null {
  if (part.kind !== "llm" || part.eventType !== "llm.call.failed") return null;
  return typeof part.data.error === "string" ? part.data.error.trim() : null;
}

/**
 * Whether the transcript already shows the run's terminal line on screen: as
 * the last assistant reply, or as a failed model call outside a work group
 * (which collapses once the run ends).
 */
export function transcriptShowsTerminalMessage(
  segments: ActivitySegment[],
  message: string
): boolean {
  const text = message.trim();
  if (text === (lastVisibleAssistantContent(segments) ?? "")) return true;
  return segments.some(
    (segment) => segment.kind !== "work" && llmFailure(segment.part) === text
  );
}

export function shouldRenderConversationFallback(
  eventsLoading: boolean,
  segments: ActivitySegment[]
): boolean {
  return !eventsLoading && !hasVisibleAssistantContent(segments);
}

function hasText(part: Part): boolean {
  return (
    part.kind === "llm" &&
    part.eventType === "llm.call.completed" &&
    llmContent(part).length > 0
  );
}

/**
 * Whether opening the part shows anything. A reply that only finished the task
 * has no text of its own: its answer comes with the task's end.
 */
function hasSomethingToRead(part: Part): boolean {
  if (part.kind !== "llm" || part.eventType === "llm.call.failed") return true;
  const { thinking } = part.data;
  return (
    hasLlmContent(part) ||
    (typeof thinking === "string" &&
      thinking.trim().length > 0 &&
      !isUnavailableToolValue(thinking))
  );
}

/**
 * The parts without the task's first message: that one is the run's input,
 * which the transcript already shows as the task's description.
 */
export function withoutRunInput(parts: Part[]): Part[] {
  const index = parts.findIndex((part) => part.kind === "message");
  return index === -1 ? parts : parts.filter((_, at) => at !== index);
}

/** Terminal snapshots close runs; an LLM response alone never closes work. */
export function buildActivitySegments(
  parts: Part[],
  completedRuns: CompletedRun[]
): ActivitySegment[] {
  const byId = new Map(parts.map((part) => [part.partId, part]));
  const consumed = new Set(completedRuns.flatMap((run) => run.partIds));
  const runs = completedRuns
    .map((run) => ({
      ...run,
      parts: run.partIds
        .map((id) => byId.get(id))
        .filter((part): part is Part => !!part),
      completed: true,
    }))
    .filter(
      (run) =>
        run.parts.length > 0 ||
        run.partIds.length === 0 ||
        Boolean(run.terminalAnswer?.trim())
    );
  const active = parts.filter((part) => !consumed.has(part.partId));
  if (active.length > 0) {
    runs.push({
      id: `run-${completedRuns.length + 1}`,
      partIds: active.map((part) => part.partId),
      parts: active,
      completed: false,
      terminalType: "",
      terminalMessage: null,
      terminalAnswer: null,
      endedAt: null,
    });
  }

  const segments: ActivitySegment[] = [];
  for (const run of runs) {
    let answer: Part | undefined;
    if (run.completed) {
      const text = run.terminalAnswer?.trim();
      answer = [...run.parts]
        .reverse()
        .find((part) => hasText(part) && (!text || llmContent(part) === text));
      if (text && !answer) {
        answer = [...run.parts]
          .reverse()
          .find(
            (part) =>
              part.kind === "llm" &&
              part.eventType === "llm.call.chunk" &&
              llmContent(part) === text
          );
      }
      if (text && !answer) {
        answer = {
          partId: `${run.id}-answer`,
          kind: "llm",
          eventType: "llm.call.completed",
          data: { content: run.terminalAnswer },
        };
      }
    }
    const answerPart =
      answer && answer.eventType === "llm.call.chunk"
        ? {
            ...answer,
            eventType: "llm.call.completed",
            data: {
              ...answer.data,
              content: run.terminalAnswer ?? llmContent(answer),
            },
          }
        : answer;
    let work: Part[] = [];
    let apps: Part[] = [];
    const flush = () => {
      const tools = work.filter((part) => part.kind === "tool");
      // What the model wrote on the way to an answer is its thinking even
      // without a tool call: it folds with the work instead of reading as a reply.
      const folds = tools.length > 0 || (run.completed && Boolean(answerPart));
      if (folds && !work.some(hasSomethingToRead)) {
        work = [];
      } else if (work.length > 0 && folds) {
        const first = tools[0] ?? work[0];
        segments.push({
          kind: "work",
          run: {
            // The first tool is stable when the final answer leaves the trace.
            id: `${run.id}-work-${first.partId}`,
            parts: work,
            completed: run.completed,
            terminalType: run.terminalType,
            actionCount: tools.length,
          },
        });
      } else {
        segments.push(
          ...work.map((part): ActivitySegment => ({ kind: "visible", part }))
        );
      }
      work = [];
      // The apps the work opened stay on screen after it folds away; only the
      // last one is open, so a call per item does not stack a frame per item.
      segments.push(
        ...apps.map(
          (part, index): ActivitySegment => ({
            kind: "app",
            part: { ...part, partId: `${part.partId}-app`, kind: "app" },
            folded: index < apps.length - 1,
          })
        )
      );
      apps = [];
    };
    for (const part of run.parts) {
      if (part === answer) continue;
      if (
        part.kind === "form" ||
        part.kind === "artifact" ||
        part.kind === "a2ui" ||
        part.kind === "notice" ||
        part.kind === "message" ||
        part.kind === "delegation"
      ) {
        flush();
        segments.push({ kind: "visible", part });
      } else if (chatMcpApp(part)) {
        work.push(part);
        apps.push(part);
      } else {
        work.push(part);
      }
    }
    flush();
    if (answerPart) segments.push({ kind: "answer", part: answerPart });
  }
  return segments;
}

/** How long a stretch of work took, from its parts' timestamps; null without two. */
export function workDuration(parts: Part[]): number | null {
  const times = parts
    .map((part) =>
      typeof part.data.timestamp === "string"
        ? Date.parse(part.data.timestamp)
        : NaN
    )
    .filter((time) => !Number.isNaN(time));
  if (times.length < 2) return null;
  return Math.max(...times) - Math.min(...times);
}

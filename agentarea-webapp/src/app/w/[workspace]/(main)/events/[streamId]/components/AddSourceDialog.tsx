"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import {
  Braces,
  KeyRound,
  Link2,
  ListChecks,
  Loader2,
  Plus,
  Settings2,
} from "lucide-react";
import type { SourceCreate, SourceCreated } from "@/api/client/types.gen";
import FormLabel from "@/components/FormLabel/FormLabel";
import { SecretSelect } from "@/components/SecretSelect";
import SourceTypeMark from "@/components/SourceTypeMark";
import {
  OneTimeSecretField,
  SuccessModalContent,
  SuccessModalDetail,
} from "@/components/SuccessModal";
import {
  BlueprintDialogContent,
  BlueprintFields,
} from "@/components/ui/blueprint-sheet";
import { Button } from "@/components/ui/button";
import { CopyableText } from "@/components/ui/copyable-text";
import { Dialog, DialogTrigger } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { useAttachableResources } from "@/hooks/use-attachable-resources";
import { sourceDisplay } from "@/lib/sourceDisplay";
import {
  MCP_EVENTS,
  sourceTypeBySlug,
  type SourceType,
} from "@/lib/sourceTypes";
import { createStreamSourceAction } from "../actions";
import {
  mcpEventsReady,
  mcpEventsServers,
  selectedMcpEvent,
  toMcpEventsRequest,
} from "../mcpEventsSource";
import { DEFAULT_SENDERS } from "../senders";
import {
  missingSourceFields,
  sourceKinds,
  takesEventTemplates,
  TEMPLATE_FIELDS,
  toSourceRequest,
  type SourceFormValues,
  type SourceKind,
} from "../sourceRequest";
import McpEventsSourceFields from "./McpEventsSourceFields";
import SendersField from "./SendersField";

const EMPTY: SourceFormValues = { secrets: {}, settings: {}, templates: {} };

/**
 * Add a source to a stream: pick its type from the catalog, point each
 * credential at a workspace secret, then — in the same dialog — the URL to give
 * the sender and any secret issued for it, shown once. Without a stream it
 * makes one, named after the service, for the source to feed.
 */
export default function AddSourceDialog({
  streamId,
  types,
  initialType = "",
  open: openProp,
  onOpenChange: onOpenChangeProp,
  onCreated,
  createStream,
}: {
  /** The stream to add to; without it, `createStream` makes one. */
  streamId?: string;
  types: SourceType[];
  /** The service to start with, when it was already picked elsewhere. */
  initialType?: string;
  /** Opened from elsewhere (a menu): then it draws no trigger of its own. */
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  /** Told the stream the new source feeds, once the dialog is closed. */
  onCreated?: (streamId: string) => void;
  /** A new stream, named after the service, with the source feeding it. */
  createStream?: (
    name: string,
    request: SourceCreate
  ) => Promise<
    { error: string } | { error: null; source: SourceCreated; streamId: string }
  >;
}) {
  const t = useTranslations("EventsPage.sources");
  const controlled = openProp !== undefined;
  const [ownOpen, setOwnOpen] = useState(false);
  const open = controlled ? openProp : ownOpen;
  const setOpen = (next: boolean) =>
    controlled ? onOpenChangeProp?.(next) : setOwnOpen(next);
  const [typeId, setTypeId] = useState(initialType);
  const [values, setValues] = useState<SourceFormValues>(EMPTY);
  const [error, setError] = useState<string | null>(null);
  const [created, setCreated] = useState<SourceCreated | null>(null);
  const [createdStream, setCreatedStream] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();
  const resources = useAttachableResources({ withSecrets: true });

  const type = sourceTypeBySlug(types, typeId);
  const kinds = type ? sourceKinds(type) : [];
  const missing = type ? missingSourceFields(type, values) : [];
  const mcpEvents = type?.slug === MCP_EVENTS;
  const mcpServers = mcpEvents ? mcpEventsServers(resources.mcpInstances) : [];
  const ready =
    type !== undefined &&
    (mcpEvents ? mcpEventsReady(mcpServers, values) : missing.length === 0);

  const reset = () => {
    setTypeId(initialType);
    setValues(EMPTY);
    setError(null);
    setCreated(null);
    setCreatedStream(null);
  };

  const onOpenChange = (next: boolean) => {
    if (pending) return;
    if (!next) {
      if (createdStream) onCreated?.(createdStream);
      reset();
    }
    setOpen(next);
  };

  const submit = () => {
    if (!type) return;
    const picked = mcpEvents ? selectedMcpEvent(mcpServers, values) : undefined;
    const request =
      picked?.event !== undefined
        ? toMcpEventsRequest(type, picked.server.id, picked.event, values)
        : toSourceRequest(type, values);
    setError(null);
    startTransition(async () => {
      if (streamId) {
        const result = await createStreamSourceAction(streamId, request);
        if (result.error !== null) {
          setError(result.error);
          return;
        }
        setCreated(result.source);
        setCreatedStream(streamId);
        return;
      }
      if (!createStream) return;
      // The stream is named after what the source watches: the site, the
      // MCP server, else the service.
      const name =
        picked?.server.name ??
        sourceDisplay(
          { ...request, kind: request.kind ?? "", config: request.config },
          type,
          new Map()
        ).name;
      const result = await createStream(name, request);
      if (result.error !== null) {
        setError(result.error);
        return;
      }
      setCreated(result.source);
      setCreatedStream(result.streamId);
    });
  };

  const setField = (
    group: "secrets" | "settings" | "templates",
    key: string,
    value: string
  ) =>
    setValues((previous) => ({
      ...previous,
      [group]: { ...previous[group], [key]: value },
    }));

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      {!controlled && (
        <DialogTrigger asChild>
          <Button className="shrink-0" size="xs">
            <Plus />
            {t("add")}
          </Button>
        </DialogTrigger>
      )}
      {created ? (
        <SuccessModalContent
          title={t("created.title")}
          description={
            mcpEvents
              ? t(
                  created.kind === "poll"
                    ? "created.mcpPoll"
                    : "created.mcpWebhook"
                )
              : created.kind === "poll"
                ? t("created.poll")
                : t("created.description")
          }
          doneLabel={t("created.done")}
          onDone={() => onOpenChange(false)}
        >
          {!mcpEvents && created.webhook_url && (
            <div className="min-w-0 space-y-2">
              <FormLabel icon={Link2}>{t("created.urlLabel")}</FormLabel>
              <CopyableText text={created.webhook_url} />
            </div>
          )}
          {!mcpEvents &&
            Object.entries(created.issued ?? {}).map(([key, value]) => (
              <OneTimeSecretField
                key={key}
                label={
                  type?.credentials.find((field) => field.key === key)?.label ??
                  key
                }
                icon={KeyRound}
                value={value}
                warning={t("created.secretWarning")}
              />
            ))}
          {!mcpEvents && type?.verification_header && (
            <SuccessModalDetail label={t("signedWith")}>
              <code className="font-mono text-caption text-foreground">
                {type.verification_header}
              </code>
            </SuccessModalDetail>
          )}
        </SuccessModalContent>
      ) : (
        <BlueprintDialogContent
          title={t("dialog.title")}
          description={
            streamId
              ? t("dialog.description")
              : t("dialog.newStreamDescription")
          }
          note={t("dialog.note")}
          actions={
            <Button size="sm" onClick={submit} disabled={pending || !ready}>
              {pending && <Loader2 className="animate-spin" />}
              {t("dialog.submit")}
            </Button>
          }
        >
          <BlueprintFields>
            <div className="space-y-2">
              <FormLabel htmlFor="source-type" required>
                {t("dialog.type")}
              </FormLabel>
              <Select
                value={typeId}
                onValueChange={(value) => {
                  setTypeId(value);
                  setError(null);
                }}
              >
                <SelectTrigger id="source-type" aria-label={t("dialog.type")}>
                  <SelectValue placeholder={t("dialog.typePlaceholder")} />
                </SelectTrigger>
                <SelectContent>
                  {types.map((entry) => (
                    <SelectItem key={entry.slug} value={entry.slug}>
                      <span className="flex items-center gap-2">
                        <span className="flex h-4 w-4 shrink-0 items-center justify-center">
                          <SourceTypeMark type={entry} inline />
                        </span>
                        {entry.name}
                      </span>
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              {type && <p className="note">{type.description}</p>}
            </div>

            {mcpEvents && (
              <McpEventsSourceFields
                servers={mcpServers}
                resources={resources}
                values={values}
                onChange={(next) => {
                  setValues(next);
                  setError(null);
                }}
              />
            )}

            {!mcpEvents && kinds.length > 1 && (
              <div className="space-y-2">
                <FormLabel htmlFor="source-kind" required>
                  {t("dialog.kind")}
                </FormLabel>
                <Select
                  value={values.kind ?? kinds[0]}
                  onValueChange={(value) =>
                    setValues((previous) => ({
                      ...previous,
                      kind: kinds.find((kind) => kind === value),
                    }))
                  }
                >
                  <SelectTrigger id="source-kind" aria-label={t("dialog.kind")}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {kinds.map((kind: SourceKind) => (
                      <SelectItem key={kind} value={kind}>
                        {t(`dialog.kinds.${kind}`)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            )}

            {!mcpEvents &&
              type?.credentials.map((field) => (
                <div key={`${type.slug}:${field.key}`} className="space-y-2">
                  <FormLabel
                    htmlFor={`source-secret-${field.key}`}
                    icon={KeyRound}
                    required={field.required && !field.issued}
                    optional={!field.required || field.issued}
                  >
                    {field.label}
                  </FormLabel>
                  <SecretSelect
                    id={`source-secret-${field.key}`}
                    secrets={resources.secrets}
                    value={values.secrets[field.key] ?? ""}
                    onChange={(secretId) =>
                      setField("secrets", field.key, secretId)
                    }
                    disabled={
                      resources.loading || resources.failed.includes("secrets")
                    }
                    required={field.required && !field.issued}
                    placeholder={
                      resources.loading
                        ? t("dialog.loadingSecrets")
                        : t("dialog.selectSecret")
                    }
                    searchPlaceholder={t("dialog.selectSecret")}
                    emptyMessage={t("dialog.noSecrets")}
                    createLabel={t("dialog.newSecret")}
                    onCreated={resources.refresh}
                  />
                  {field.issued ? (
                    <p className="note">{t("dialog.issuedHint")}</p>
                  ) : (
                    field.placeholder && (
                      <p className="note">{field.placeholder}</p>
                    )
                  )}
                </div>
              ))}
            {type && !mcpEvents && resources.failed.includes("secrets") && (
              <p role="alert" className="text-caption text-status-danger">
                {t("dialog.secretsLoadFailed")}
              </p>
            )}

            {!mcpEvents &&
              type?.config.map((field) => (
                <div key={`${type.slug}:${field.key}`} className="space-y-2">
                  <FormLabel
                    htmlFor={`source-setting-${field.key}`}
                    icon={Settings2}
                    required={field.required && !field.issued}
                    optional={!field.required || field.issued}
                  >
                    {field.label}
                  </FormLabel>
                  <Input
                    id={`source-setting-${field.key}`}
                    value={values.settings[field.key] ?? ""}
                    placeholder={field.placeholder}
                    autoComplete="off"
                    onChange={(event) =>
                      setField("settings", field.key, event.target.value)
                    }
                  />
                </div>
              ))}

            {!mcpEvents && type?.admits_senders && (
              <SendersField
                id="source"
                messenger={type.name}
                value={values.senders ?? DEFAULT_SENDERS}
                onChange={(senders) =>
                  setValues((previous) => ({ ...previous, senders }))
                }
              />
            )}

            {type && takesEventTemplates(type) && (
              <div className="space-y-3">
                {TEMPLATE_FIELDS.map((field) => (
                  <div key={field} className="space-y-2">
                    <FormLabel
                      htmlFor={`source-template-${field}`}
                      icon={Braces}
                      optional
                    >
                      {t(`dialog.templates.${field}`)}
                    </FormLabel>
                    <Input
                      id={`source-template-${field}`}
                      value={values.templates[field] ?? ""}
                      placeholder={t(`dialog.templates.${field}Placeholder`)}
                      autoComplete="off"
                      className="font-mono"
                      onChange={(event) =>
                        setField("templates", field, event.target.value)
                      }
                    />
                  </div>
                ))}
                <p className="note">{t("dialog.templates.hint")}</p>
                <p className="note">{t("dialog.templates.noKeyHint")}</p>
              </div>
            )}

            {type && type.events.length > 0 && (
              <div className="space-y-2">
                <FormLabel icon={ListChecks}>{t("dialog.events")}</FormLabel>
                <p className="note">{t("dialog.eventsHint")}</p>
                <div className="flex flex-wrap gap-1.5">
                  {type.events.map((event) => (
                    <code
                      key={event}
                      className="rounded-md bg-muted px-2 py-0.5 font-mono text-caption text-muted-foreground"
                    >
                      {event}
                    </code>
                  ))}
                </div>
              </div>
            )}

            {error && (
              <p className="form-error" role="alert">
                {error}
              </p>
            )}
          </BlueprintFields>
        </BlueprintDialogContent>
      )}
    </Dialog>
  );
}

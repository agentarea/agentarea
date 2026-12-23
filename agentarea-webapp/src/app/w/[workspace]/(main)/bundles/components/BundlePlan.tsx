"use client";

// One bundle, shown the same way before and while it is configured: what the
// bundle creates, section by section, on the same overview cards the agent page
// uses. "Use this bundle" does not swap in a different screen — the same
// sections gain their switches, the model pickers and the setup fields, and a
// footer that installs exactly what is on screen.
import React, { useEffect, useMemo, useReducer, useRef, useState } from "react";
import { useFormatter, useTranslations } from "next-intl";
import {
  ListChecks,
  Puzzle,
  Send,
  ShieldCheck,
  SlidersHorizontal,
} from "lucide-react";
import type {
  BundleAgent,
  ImportPreview,
  ModelInstanceResponse,
  SetupField,
} from "@/api/client/types.gen";
import { EFFECT_STYLES } from "@/app/w/[workspace]/(main)/policies/components/policy-effects";
import { policyToRule } from "@/app/w/[workspace]/(main)/policies/components/policy-rules";
import { describeCronExpression } from "@/app/w/[workspace]/(main)/triggers/components/triggerDisplay";
import { AdminOnlyHint } from "@/components/AdminOnlyState";
import { AgentAvatar } from "@/components/AgentAvatar";
import ConfigSheet from "@/components/ConfigSheet";
import FormError from "@/components/FormError";
import NoticeBanner from "@/components/NoticeBanner";
import {
  FactRow,
  GlanceRow,
  SectionCard,
  SectionCardHead,
  SoftTile,
} from "@/components/Overview/OverviewCard";
import ProviderConfigForm from "@/components/ProviderConfigForm/ProviderConfigForm";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ProviderModelSelector } from "@/components/ui/provider-model-selector";
import { StartAgentButton } from "@/components/ui/start-agent-button";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { Switch } from "@/components/ui/switch";
import { useViewerCapabilities } from "@/components/ViewerCapabilities";
import Link from "@/components/WorkspaceLink";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { apiErrorMessage, formatApiError } from "@/lib/api-errors";
import { ENTITY_ICONS } from "@/lib/entity-icons";
import { cn } from "@/lib/utils";
import {
  analyzeBundleAction,
  installBundleAction,
  listActiveModelInstancesAction,
  runCatalogTaskAction,
} from "./actions";
import {
  agentsWithoutModel,
  analyzeRequestFor,
  automationAgent,
  boundSetupKeys,
  buildInstallRequest,
  bundleEditReducer,
  bundleMcps,
  bundlePolicyAsPolicy,
  existingInstall,
  initialEdit,
  installedMcpKeys,
  installRequestFor,
  isAgentMcpOn,
  isPlanChanged,
  launchPlan,
  missingRequiredSetup,
  openIssues,
  planKey,
  setupFieldPlacement,
  suggestedModel,
  type BundleEdit,
  type BundleEditAction,
  type InstallDraft,
  type LaunchPlan,
} from "./bundle-plan";
import { installedTaskId } from "./catalog-tasks";
import { BUNDLE_KIND_ICONS, DeployPlan } from "./DeployPlan";

type Load =
  | { kind: "loading" }
  | { kind: "error"; message: string }
  | { kind: "ready"; preview: ImportPreview };

// The plan analyze made of one draft; `key` is the draft's planKey.
type Planned = { key: string; preview: ImportPreview };

// Install sends the digest of the plan on screen, so a plan is shown first.
// `changed` marks one made again after install found the workspace had moved on.
type Install =
  | { kind: "idle" }
  | { kind: "planning" }
  | { kind: "planned"; planned: Planned; changed: boolean }
  | { kind: "installing"; planned: Planned }
  | { kind: "error"; message: string }
  | { kind: "done"; name: string; plan: LaunchPlan; runError?: string };

/**
 * The bundle is read from `source` (its text) or `sourceUrl` (fetched by the
 * server). `onLoaded` hands the analyzed bundle to a page that titles it.
 * `runTask`, a key of one of the bundle's saved tasks, starts that task once
 * the install is done and opens its run.
 */
export function BundlePlan({
  source,
  sourceUrl,
  configuring,
  onCancel,
  onLoaded,
  runTask,
}: {
  source?: string;
  sourceUrl?: string;
  configuring: boolean;
  onCancel: () => void;
  onLoaded?: (preview: ImportPreview) => void;
  runTask?: string;
}) {
  const { canAdminister } = useViewerCapabilities();
  const router = useWorkspaceRouter();
  const t = useTranslations("BundleInstall");
  const tCommon = useTranslations("Common");
  const format = useFormatter();
  const [load, setLoad] = useState<Load>({ kind: "loading" });
  const [models, setModels] = useState<ModelInstanceResponse[]>([]);
  const [modelsError, setModelsError] = useState<string | null>(null);
  const [install, setInstall] = useState<Install>({ kind: "idle" });
  const [providerSheetOpen, setProviderSheetOpen] = useState(false);
  const [edit, dispatch] = useReducer(bundleEditReducer, null, () => ({
    setupValues: {},
    agentModels: {},
    agentOff: new Set<string>(),
    mcpOff: new Set<string>(),
    agentMcpOff: {},
    channelEnabled: {},
    autoEnabled: {},
    policyOff: new Set<string>(),
    policyEnabled: {},
    into: null,
  }));
  // A callback prop must not re-run the analysis when the parent re-renders.
  const onLoadedRef = useRef(onLoaded);
  onLoadedRef.current = onLoaded;

  useEffect(() => {
    let active = true;
    setLoad({ kind: "loading" });
    setInstall({ kind: "idle" });
    Promise.all([
      analyzeBundleAction(
        sourceUrl ? { source_url: sourceUrl } : { source: source ?? "" }
      ),
      listActiveModelInstancesAction().then(
        (result) => ({
          ms: result.data ?? [],
          error: result.error
            ? apiErrorMessage(result, t("modelsLoadFailed"))
            : null,
        }),
        (error: unknown) => {
          console.error("Failed to load workspace models", error);
          return {
            ms: [] as ModelInstanceResponse[],
            error: `${t("modelsLoadFailed")}: ${formatApiError(error)}`,
          };
        }
      ),
    ])
      .then(([analyzed, { ms, error }]) => {
        if (!active) return;
        if (analyzed.error || !analyzed.data) {
          setLoad({
            kind: "error",
            message: apiErrorMessage(analyzed, t("analyzeFailed")),
          });
          return;
        }
        setModels(ms);
        setModelsError(error);
        dispatch({ type: "reset", edit: initialEdit(analyzed.data, ms) });
        setLoad({ kind: "ready", preview: analyzed.data });
        onLoadedRef.current?.(analyzed.data);
      })
      .catch((e: unknown) => {
        if (!active) return;
        console.error("Failed to analyze bundle", e);
        setLoad({
          kind: "error",
          message: `${t("analyzeFailed")}: ${formatApiError(e)}`,
        });
      });
    return () => {
      active = false;
    };
  }, [source, sourceUrl, t]);

  // Re-pull workspace models after the quick provider sheet creates one, so it
  // is pickable without leaving the page.
  async function refreshModels() {
    try {
      const result = await listActiveModelInstancesAction();
      if (result.error || !result.data) {
        setModelsError(apiErrorMessage(result, t("modelsLoadFailed")));
        return;
      }
      setModels(result.data);
      setModelsError(null);
    } catch (error) {
      console.error("Failed to reload workspace models", error);
      setModelsError(`${t("modelsLoadFailed")}: ${formatApiError(error)}`);
    }
  }

  if (load.kind === "loading") {
    return (
      <StatusIndicator kind="running" size="sm" className="py-8 text-body">
        Reading bundle…
      </StatusIndicator>
    );
  }
  if (load.kind === "error") {
    return <FormError>{load.message}</FormError>;
  }

  const preview = load.preview;

  async function plan(draft: InstallDraft, changed: boolean) {
    setInstall({ kind: "planning" });
    try {
      const planned = await analyzeBundleAction(analyzeRequestFor(draft));
      if (planned.error || !planned.data) {
        setInstall({
          kind: "error",
          message: apiErrorMessage(planned, t("analyzeFailed")),
        });
        return;
      }
      setInstall({
        kind: "planned",
        planned: { key: planKey(draft), preview: planned.data },
        changed,
      });
    } catch (e) {
      console.error("Failed to plan the bundle install", e);
      setInstall({
        kind: "error",
        message: `${t("analyzeFailed")}: ${formatApiError(e)}`,
      });
    }
  }

  async function runInstall(draft: InstallDraft, planned: Planned) {
    const body = installRequestFor(draft, planned.preview);
    if (!body) return;
    setInstall({ kind: "installing", planned });
    try {
      const installed = await installBundleAction(body);
      if (isPlanChanged(installed)) {
        await plan(draft, true);
        return;
      }
      if (installed.error || !installed.data) {
        setInstall({
          kind: "error",
          message: apiErrorMessage(installed, t("installFailed")),
        });
        return;
      }
      const launch = launchPlan(draft, installed.data);
      const name =
        preview.bundle.display_name ||
        installed.data.bundle_name ||
        preview.bundle.name;
      // The task the person came to run starts now; the button keeps
      // spinning until its run opens. The bundle is installed either way, so
      // a run that does not start lands on the launch screen, not on retry.
      const taskId = runTask ? installedTaskId(installed.data, runTask) : null;
      if (taskId) {
        const started = await runCatalogTaskAction(taskId);
        if (started.data) {
          router.push(`/tasks/${started.data}`);
          return;
        }
        setInstall({
          kind: "done",
          name,
          plan: launch,
          runError: apiErrorMessage(started, t("taskRunFailed")),
        });
        return;
      }
      // A lone agent with nothing left to finish is started right away; an
      // organisation lands on its launch screen. The button keeps spinning
      // until the route changes.
      if (launch.openNow) {
        router.push(launch.openNow);
        router.refresh();
        return;
      }
      setInstall({
        kind: "done",
        name,
        plan: launch,
      });
    } catch (e) {
      console.error("Failed to install bundle", e);
      setInstall({
        kind: "error",
        message: `${t("installFailed")}: ${formatApiError(e)}`,
      });
    }
  }

  if (install.kind === "done") {
    return (
      <>
        {install.runError && <FormError>{install.runError}</FormError>}
        <BundleLaunch
          name={install.name}
          plan={install.plan}
          onDone={() => {
            setInstall({ kind: "idle" });
            onCancel();
          }}
        />
      </>
    );
  }

  const issues = openIssues(preview, edit);
  const blocking = issues.filter((i) => i.severity === "block");
  const warnings = issues.filter((i) => i.severity === "warn");
  const missing = missingRequiredSetup(preview, edit);
  const modelless = agentsWithoutModel(preview, edit);
  const agentsKept = (preview.bundle.agents ?? []).some(
    (a) => !edit.agentOff.has(a.key)
  );
  const draft = buildInstallRequest(preview, edit, canAdminister);
  const draftKey = planKey(draft);
  // A plan made of another draft no longer says what install would do.
  const shown =
    install.kind === "planned" || install.kind === "installing"
      ? install.planned
      : null;
  const planned = shown?.key === draftKey ? shown : null;
  const planBlocking = (planned?.preview.issues ?? []).filter(
    (i) => i.severity === "block"
  );
  const ready = planned !== null && planBlocking.length === 0 ? planned : null;
  // The bundle's name belongs to an install already: offer to update it.
  const existing =
    existingInstall(preview, edit) ??
    (planned ? existingInstall(planned.preview, edit) : null);
  const shownBlocking = blocking.filter(
    (i) => !existing || i.code !== "bundle_exists"
  );
  const shownPlanBlocking = planBlocking.filter(
    (i) => !existing || i.code !== "bundle_exists"
  );

  return (
    <div className="space-y-4">
      {existing && (
        <NoticeBanner
          title={t("existing.title", { name: existing.name })}
          action={
            <Button
              size="xs"
              className="shrink-0"
              onClick={() => dispatch({ type: "deployInto", id: existing.id })}
            >
              {t("existing.update")}
            </Button>
          }
        >
          {t("existing.detail", {
            who: existing.updated_by || existing.created_by,
            when: format.dateTime(new Date(existing.updated_at), {
              dateStyle: "medium",
              timeStyle: "short",
            }),
          })}
        </NoticeBanner>
      )}
      {shownBlocking.length > 0 && (
        <FormError>
          {shownBlocking.map((i) => (
            <span key={i.message} className="block">
              {i.message}
            </span>
          ))}
        </FormError>
      )}
      {warnings.map((i) => (
        <StatusIndicator
          key={i.message}
          kind="attention"
          size="sm"
          className="text-caption"
        >
          {i.message}
        </StatusIndicator>
      ))}

      <BundleSections
        preview={preview}
        models={models}
        modelsError={modelsError}
        edit={edit}
        dispatch={configuring ? dispatch : undefined}
        canAdminister={canAdminister}
        onAddProvider={() => setProviderSheetOpen(true)}
        onRetryModels={refreshModels}
      />

      {configuring && (
        <div className="flex flex-col gap-2 border-t border-border/60 pt-5">
          {planned && <DeployPlan plan={planned.preview} />}
          {install.kind === "planned" && install.changed && planned && (
            <StatusIndicator kind="attention" size="sm" className="text-caption">
              {t("planChanged")}
            </StatusIndicator>
          )}
          {shown && !planned && (
            <StatusIndicator kind="attention" size="sm" className="text-caption">
              {t("planStale")}
            </StatusIndicator>
          )}
          {shownPlanBlocking.length > 0 && (
            <FormError>
              {shownPlanBlocking.map((i) => (
                <span key={i.message} className="block">
                  {i.message}
                </span>
              ))}
            </FormError>
          )}
          {install.kind === "error" && <FormError>{install.message}</FormError>}
          {modelless.length > 0 && (
            <StatusIndicator kind="attention" size="sm" className="text-caption">
              Pick a model for: {modelless.map((a) => a.name).join(", ")}
            </StatusIndicator>
          )}
          {missing.length > 0 && (
            <StatusIndicator kind="attention" size="sm" className="text-caption">
              Fill required fields: {missing.map((f) => f.label).join(", ")}
            </StatusIndicator>
          )}
          <div className="flex items-center gap-2">
            <StartAgentButton
              size="xs"
              // Sized to its label, as the plan's other start button is.
              className="w-auto"
              onClick={() =>
                ready ? runInstall(draft, ready) : plan(draft, false)
              }
              isLoading={
                install.kind === "planning" || install.kind === "installing"
              }
              disabled={
                blocking.length > 0 ||
                missing.length > 0 ||
                modelless.length > 0 ||
                (ready !== null && !ready.preview.plan_digest)
              }
            >
              {!ready
                ? t("reviewPlan")
                : agentsKept
                  ? t("start")
                  : t("installBundle")}
            </StartAgentButton>
            <Button variant="ghost" size="sm" onClick={onCancel}>
              {tCommon("cancel")}
            </Button>
          </div>
        </div>
      )}

      <ConfigSheet
        title="Add a model provider"
        description="Connect an LLM provider to use its models in this bundle."
        triggerClassName="hidden"
        open={providerSheetOpen}
        onOpenChange={setProviderSheetOpen}
      >
        <ProviderConfigForm
          className="overflow-y-auto pb-6"
          onAfterSubmit={async () => {
            await refreshModels();
            setProviderSheetOpen(false);
          }}
          onCancel={() => setProviderSheetOpen(false)}
          isClear
          autoRedirect={false}
        />
      </ConfigSheet>
    </div>
  );
}

// ── Sections ────────────────────────────────────────────────────────────────

function BundleSections({
  preview,
  models,
  modelsError,
  edit,
  dispatch,
  canAdminister,
  onAddProvider,
  onRetryModels,
}: {
  preview: ImportPreview;
  models: ModelInstanceResponse[];
  modelsError: string | null;
  edit: BundleEdit;
  dispatch?: (action: BundleEditAction) => void;
  canAdminister: boolean;
  onAddProvider: () => void;
  onRetryModels: () => void;
}) {
  const tCommon = useTranslations("Common");
  const {
    agents,
    connections,
    mcps,
    skills,
    automations,
    policies,
    channels,
    setup,
  } = useMemo(
    () => ({
      agents: preview.bundle.agents ?? [],
      connections: preview.bundle.connections ?? [],
      mcps: bundleMcps(preview.bundle.connections),
      skills: preview.bundle.skills ?? [],
      automations: preview.bundle.automations ?? [],
      policies: preview.bundle.policies ?? [],
      channels: preview.bundle.channels ?? [],
      setup: preview.setup ?? [],
    }),
    [preview]
  );
  const editing = dispatch !== undefined;

  const { byOwner, unbound } = useMemo(
    () => setupFieldPlacement(setup, mcps, channels, agents),
    [setup, mcps, channels, agents]
  );
  const installed = useMemo(
    () => installedMcpKeys(agents, edit),
    [agents, edit]
  );
  const nameOf = (items: { key: string; name: string }[], key: string) =>
    items.find((i) => i.key === key)?.name ?? key;
  const setupLabel = (key: string) =>
    setup.find((f) => f.key === key)?.label ?? key;

  const setupFields = (fields: SetupField[] | undefined) =>
    editing && fields && fields.length > 0 ? (
      <div className="grid gap-4 border-b border-border/60 px-[15px] py-[11px] md:grid-cols-2">
        {fields.map((f) => (
          <SetupFieldInput
            key={f.key}
            field={f}
            value={edit.setupValues[f.key]}
            onChange={(value) =>
              dispatch({ type: "setSetup", key: f.key, value })
            }
          />
        ))}
      </div>
    ) : null;

  return (
    <div className="space-y-4">
      {agents.length > 0 && (
        <SectionCard>
          <SectionCardHead
            icon={<ENTITY_ICONS.agent />}
            title={`Agents · ${agents.length}`}
          />
          {modelsError && (
            <div className="flex items-start gap-2 border-b border-border/60 px-[15px] py-[11px]">
              <FormError className="flex-1">{modelsError}</FormError>
              <Button size="xs" variant="outline" onClick={onRetryModels}>
                {tCommon("retry")}
              </Button>
            </div>
          )}
          {agents.map((agent) => (
            <AgentRow
              key={agent.key}
              agent={agent}
              preview={preview}
              models={models}
              edit={edit}
              dispatch={dispatch}
              canAdminister={canAdminister}
              mcpName={(key) => nameOf(connections, key)}
              skillName={(key) => nameOf(skills, key)}
              onAddProvider={onAddProvider}
            />
          ))}
        </SectionCard>
      )}

      <div className="grid items-start gap-4 lg:grid-cols-2">
        {mcps.length > 0 && (
          <SectionCard>
            <SectionCardHead
              icon={<ENTITY_ICONS.mcp />}
              title={`Connections · ${mcps.length}`}
            />
            {mcps.map((m) => {
              const kept = !edit.mcpOff.has(m.key);
              const source =
                m.catalog ??
                (typeof m.json_spec?.type === "string"
                  ? m.json_spec.type
                  : null);
              const needs = boundSetupKeys(m.bindings).map(setupLabel);
              return (
                <div key={m.key} className={cn(!kept && "opacity-60")}>
                  <FactRow
                    tile={<SoftTile icon={<ENTITY_ICONS.mcp />} />}
                    title={m.name}
                    sub={
                      [
                        source,
                        needs.length > 0 ? `needs ${needs.join(", ")}` : null,
                        editing && kept && !installed.has(m.key)
                          ? "no agent uses it"
                          : null,
                      ]
                        .filter(Boolean)
                        .join(" · ") || null
                    }
                    trailing={
                      editing ? (
                        <Switch
                          checked={kept}
                          onCheckedChange={(on) =>
                            dispatch({
                              type: "toggleGlobalMcp",
                              key: m.key,
                              on,
                            })
                          }
                        />
                      ) : undefined
                    }
                  />
                  {kept && setupFields(byOwner[m.key])}
                </div>
              );
            })}
          </SectionCard>
        )}

        {skills.length > 0 && (
          <SectionCard>
            <SectionCardHead
              icon={<ENTITY_ICONS.skill />}
              title={`Skills · ${skills.length}`}
            />
            {skills.map((s) => (
              <FactRow
                key={s.key}
                tile={<SoftTile icon={<ENTITY_ICONS.skill />} />}
                title={s.name}
                sub={skillPreview(s.content)}
              />
            ))}
          </SectionCard>
        )}

        {automations.length > 0 && (
          <SectionCard>
            <SectionCardHead
              icon={<ENTITY_ICONS.trigger />}
              title={`Automations · ${automations.length}`}
            />
            {automations.map((a) => {
              const on = edit.autoEnabled[a.key] ?? false;
              const agent = automationAgent(preview.bundle, a);
              const agentKept =
                agent === undefined || !edit.agentOff.has(agent);
              return (
                <FactRow
                  key={a.key}
                  tile={<SoftTile icon={<ENTITY_ICONS.trigger />} />}
                  title={a.prompt || a.key}
                  sub={[
                    describeCronExpression(a.cron),
                    a.timezone,
                    agent === undefined ? a.task : nameOf(agents, agent),
                  ]
                    .filter(Boolean)
                    .join(" · ")}
                  trailing={
                    editing ? (
                      <Switch
                        checked={agentKept && on}
                        disabled={!agentKept}
                        onCheckedChange={(next) =>
                          dispatch({ type: "toggleAuto", key: a.key, on: next })
                        }
                      />
                    ) : (
                      <StatusIndicator kind={on ? "done" : "off"} size="sm">
                        {on ? "On" : "Off until enabled"}
                      </StatusIndicator>
                    )
                  }
                />
              );
            })}
          </SectionCard>
        )}

        {policies.length > 0 && (
          <SectionCard>
            <SectionCardHead
              icon={<ShieldCheck />}
              title={`Policies · ${policies.length}`}
            />
            {editing && !canAdminister && (
              <div className="border-b border-border/60 px-[15px] py-[11px]">
                <AdminOnlyHint action="importPolicies" />
              </div>
            )}
            {policies.map((p) => {
              const included = canAdminister && !edit.policyOff.has(p.key);
              const enabled = edit.policyEnabled[p.key] !== false;
              const rule = policyToRule(bundlePolicyAsPolicy(p, enabled));
              const Icon = EFFECT_STYLES[p.effect].icon;
              const subject =
                p.subject && p.subject !== "workspace"
                  ? nameOf(agents, p.subject)
                  : "Workspace";
              return (
                <FactRow
                  key={p.key}
                  tile={<SoftTile icon={<Icon />} />}
                  title={p.message || rule.label}
                  sub={[rule.category, rule.value, subject]
                    .filter(Boolean)
                    .join(" · ")}
                  trailing={
                    editing ? (
                      <span className="flex items-center gap-2">
                        <Checkbox
                          checked={included}
                          disabled={!canAdminister}
                          aria-label="Include policy"
                          onCheckedChange={(c) =>
                            dispatch({
                              type: "togglePolicyInclude",
                              key: p.key,
                              on: Boolean(c),
                            })
                          }
                        />
                        <Switch
                          checked={included && enabled}
                          disabled={!included}
                          onCheckedChange={(on) =>
                            dispatch({
                              type: "togglePolicyEnabled",
                              key: p.key,
                              on,
                            })
                          }
                        />
                      </span>
                    ) : undefined
                  }
                />
              );
            })}
          </SectionCard>
        )}

        {channels.length > 0 && (
          <SectionCard>
            <SectionCardHead
              icon={<Send />}
              title={`Channels · ${channels.length}`}
            />
            {channels.map((c) => {
              const on = edit.channelEnabled[c.key] ?? false;
              const agentKept = !edit.agentOff.has(c.agent);
              return (
                <div key={c.key}>
                  <FactRow
                    tile={<SoftTile icon={<Send />} />}
                    title={c.name}
                    sub={[c.type, nameOf(agents, c.agent)]
                      .filter(Boolean)
                      .join(" · ")}
                    trailing={
                      editing ? (
                        <Switch
                          checked={agentKept && on}
                          disabled={!agentKept}
                          onCheckedChange={(next) =>
                            dispatch({
                              type: "toggleChannel",
                              key: c.key,
                              on: next,
                            })
                          }
                        />
                      ) : (
                        <StatusIndicator kind={on ? "done" : "off"} size="sm">
                          {on ? "On" : "Off until enabled"}
                        </StatusIndicator>
                      )
                    }
                  />
                  {setupFields(byOwner[c.key])}
                </div>
              );
            })}
          </SectionCard>
        )}

        {unbound.length > 0 && (
          <SectionCard>
            <SectionCardHead icon={<SlidersHorizontal />} title="Settings" />
            {editing
              ? setupFields(unbound)
              : unbound.map((f) => (
                  <FactRow
                    key={f.key}
                    title={f.label}
                    sub={f.help}
                    trailing={
                      f.required ? (
                        <Badge variant="light" size="sm">
                          required
                        </Badge>
                      ) : undefined
                    }
                  />
                ))}
          </SectionCard>
        )}
      </div>
    </div>
  );
}

function AgentRow({
  agent,
  preview,
  models,
  edit,
  dispatch,
  canAdminister,
  mcpName,
  skillName,
  onAddProvider,
}: {
  agent: BundleAgent;
  preview: ImportPreview;
  models: ModelInstanceResponse[];
  edit: BundleEdit;
  dispatch?: (action: BundleEditAction) => void;
  canAdminister: boolean;
  mcpName: (key: string) => string;
  skillName: (key: string) => string;
  onAddProvider: () => void;
}) {
  const kept = !edit.agentOff.has(agent.key);
  const picked = edit.agentModels[agent.key] ?? null;
  const pickedModel = models.find((m) => m.id === picked);
  const suggestion = suggestedModel(agent, edit.setupValues);
  // The bundle's own model is worth a word only when it is not the one in use
  // here, e.g. "gpt-4o" from the workspace that published it.
  const showSuggestion =
    suggestion !== null &&
    suggestion !== picked &&
    !models.some((m) => m.id === suggestion);
  const toolScope = agentToolScope(preview, agent.key, canAdminister);

  return (
    <div
      className={cn(
        "space-y-3 border-b border-border/60 px-[15px] py-[13px] last:border-b-0",
        !kept && "opacity-60"
      )}
    >
      <div className="flex items-center gap-3">
        <AgentAvatar agent={{ id: agent.key, name: agent.name }} size="sm" />
        <span className="min-w-0 flex-1 truncate text-compact font-semibold">
          {agent.name}
        </span>
        {dispatch && (
          <Switch
            checked={kept}
            aria-label={`Install ${agent.name}`}
            onCheckedChange={(on) =>
              dispatch({ type: "toggleAgent", key: agent.key, on })
            }
          />
        )}
      </div>
      {agent.instruction && (
        <p className="line-clamp-3 whitespace-pre-line text-caption text-muted-foreground">
          {agent.instruction}
        </p>
      )}

      <div className="grid gap-3 md:grid-cols-2">
        <div className="space-y-1.5">
          <Label className="text-caption text-muted-foreground">Model</Label>
          {dispatch ? (
            <ProviderModelSelector
              modelInstances={models}
              value={picked ?? undefined}
              disabled={!kept}
              onValueChange={(modelId) =>
                dispatch({ type: "setAgentModel", key: agent.key, modelId })
              }
              placeholder="Select a model"
              onAddProvider={onAddProvider}
            />
          ) : (
            <p className="text-body">
              {pickedModel
                ? pickedModel.model_display_name || pickedModel.model_name
                : "No model in this workspace yet"}
            </p>
          )}
          {showSuggestion && (
            <p className="text-meta text-muted-foreground">
              The bundle suggests {suggestion}; it runs on a model of this
              workspace.
            </p>
          )}
        </div>

        {(agent.connections ?? []).length > 0 && (
          <div className="space-y-1.5">
            <Label className="text-caption text-muted-foreground">Connections</Label>
            {dispatch ? (
              <div className="space-y-1.5">
                {(agent.connections ?? []).map((ref) => {
                  const globallyOff = edit.mcpOff.has(ref);
                  return (
                    <label
                      key={ref}
                      className="flex items-center gap-2 text-control"
                    >
                      <Checkbox
                        checked={isAgentMcpOn(edit, agent.key, ref)}
                        disabled={!kept || globallyOff}
                        onCheckedChange={(c) =>
                          dispatch({
                            type: "toggleAgentMcp",
                            agentKey: agent.key,
                            mcpKey: ref,
                            on: Boolean(c),
                          })
                        }
                      />
                      <span className="min-w-0 flex-1 truncate">
                        {mcpName(ref)}
                      </span>
                      {globallyOff && (
                        <span className="text-meta text-muted-foreground">
                          not installed
                        </span>
                      )}
                    </label>
                  );
                })}
              </div>
            ) : (
              <RefList
                icon={<ENTITY_ICONS.mcp />}
                names={(agent.connections ?? []).map(mcpName)}
              />
            )}
          </div>
        )}

        {(agent.skills ?? []).length > 0 && (
          <div className="space-y-1.5">
            <Label className="text-caption text-muted-foreground">Skills</Label>
            <RefList
              icon={<ENTITY_ICONS.skill />}
              names={(agent.skills ?? []).map(skillName)}
            />
          </div>
        )}
      </div>

      {(toolScope.allowed.length > 0 || toolScope.denied.length > 0) && (
        <StatusIndicator kind="attention" size="sm" className="text-meta">
          {toolScope.allowed.length > 0
            ? `Tools locked to ${toolScope.allowed.join(", ")}; all others blocked`
            : `Blocked tools: ${toolScope.denied.join(", ")}`}
        </StatusIndicator>
      )}
    </div>
  );
}

function RefList({ icon, names }: { icon: React.ReactNode; names: string[] }) {
  return (
    <div className="flex flex-wrap gap-1.5">
      {names.map((name) => (
        <Badge
          key={name}
          variant="light"
          size="sm"
          className="gap-1 [&>svg]:h-3 [&>svg]:w-3"
        >
          {icon}
          {name}
        </Badge>
      ))}
    </div>
  );
}

// Tool scoping is governance policy: allow/deny on `tool:X` bound to an agent.
function agentToolScope(
  preview: ImportPreview,
  agentKey: string,
  canAdminister: boolean
): { allowed: string[]; denied: string[] } {
  const allowed: string[] = [];
  const denied: string[] = [];
  if (!canAdminister) return { allowed, denied };
  for (const p of preview.bundle.policies ?? []) {
    if (p.subject !== agentKey) continue;
    const m = (p.target ?? "").match(/^tool:(.+)$/);
    if (!m || m[1] === "*") continue;
    if (p.effect === "allow") allowed.push(m[1]);
    else if (p.effect === "deny") denied.push(m[1]);
  }
  return { allowed, denied };
}

// First meaningful line of a SKILL.md body, without the "# Heading" that only
// repeats the skill name.
function skillPreview(content: string | null | undefined): string | null {
  if (!content) return null;
  return (
    content
      .split("\n")
      .map((l) => l.trim())
      .find((l) => l.length > 0 && !l.startsWith("#")) ?? null
  );
}

function SetupFieldInput({
  field,
  value,
  onChange,
}: {
  field: SetupField;
  value: unknown;
  onChange: (v: unknown) => void;
}) {
  const id = `setup-${field.key}`;
  const type = field.type ?? "string";

  return (
    <div className="space-y-1.5">
      <Label htmlFor={id} className="text-control">
        {field.label}
        {field.required && <span className="ml-0.5 text-status-danger">*</span>}
      </Label>
      {type === "boolean" ? (
        <div className="flex items-center gap-2">
          <Switch
            id={id}
            checked={Boolean(value)}
            onCheckedChange={(c) => onChange(c)}
          />
          <span className="text-body text-muted-foreground">{field.help}</span>
        </div>
      ) : type === "select" ? (
        <select
          id={id}
          value={typeof value === "string" ? value : ""}
          onChange={(e) => onChange(e.target.value)}
          className="h-9 w-full rounded-md border border-input bg-background px-3 text-compact"
        >
          <option value="" disabled>
            Select…
          </option>
          {(field.options ?? []).map((opt) => (
            <option key={opt} value={opt}>
              {opt}
            </option>
          ))}
        </select>
      ) : (
        <Input
          id={id}
          type={
            type === "secret"
              ? "password"
              : type === "number"
                ? "number"
                : "text"
          }
          value={value === undefined || value === null ? "" : String(value)}
          placeholder={field.help ?? ""}
          onChange={(e) =>
            onChange(
              type === "number"
                ? e.target.valueAsNumber || e.target.value
                : e.target.value
            )
          }
        />
      )}
      {field.help && type !== "boolean" && (
        <p className="text-meta text-muted-foreground">{field.help}</p>
      )}
    </div>
  );
}

function BundleLaunch({
  name,
  plan,
  onDone,
}: {
  name: string;
  plan: LaunchPlan;
  onDone: () => void;
}) {
  const t = useTranslations("BundleInstall.launch");

  return (
    <div className="space-y-4">
      <StatusIndicator kind="done" size="sm" className="text-body">
        {t("installed", { name })}
      </StatusIndicator>

      {plan.agents.length > 0 && (
        <SectionCard>
          <SectionCardHead
            icon={<ENTITY_ICONS.agent />}
            title={t("agentsTitle", { count: plan.agents.length })}
          />
          <p className="border-b border-border/60 px-[15px] py-[9px] text-caption text-muted-foreground">
            {t("agentsHint")}
          </p>
          {plan.agents.map((agent, index) => (
            <FactRow
              key={agent.key}
              tile={
                <AgentAvatar
                  agent={{ id: agent.id, name: agent.name }}
                  size="sm"
                />
              }
              title={agent.name}
              trailing={
                <StartAgentButton
                  asChild
                  size="2xs"
                  light={index > 0}
                  className="w-auto"
                >
                  <Link href={agent.href}>{t("openChat")}</Link>
                </StartAgentButton>
              }
            />
          ))}
        </SectionCard>
      )}

      <div className="grid items-start gap-4 lg:grid-cols-2">
        {plan.todo.length > 0 && (
          <SectionCard>
            <SectionCardHead
              icon={<ListChecks />}
              title={t("todoTitle", { count: plan.todo.length })}
            />
            {plan.todo.map((item) => (
              <GlanceRow
                key={item.key}
                href={item.href}
                tile={
                  <SoftTile
                    icon={
                      item.kind === "channel" ? (
                        <Send />
                      ) : (
                        <ENTITY_ICONS.trigger />
                      )
                    }
                  />
                }
                title={item.name}
                sub={
                  item.kind === "channel"
                    ? t("off_channel")
                    : t("off_automation")
                }
                trailing={t("open")}
              />
            ))}
          </SectionCard>
        )}

        {plan.skipped.length > 0 && (
          <SectionCard>
            <SectionCardHead
              icon={<Puzzle />}
              title={t("skippedTitle", { count: plan.skipped.length })}
            />
            {plan.skipped.map((item) => {
              const Icon = BUNDLE_KIND_ICONS[item.kind];
              return (
                <FactRow
                  key={item.key}
                  tile={<SoftTile icon={<Icon />} />}
                  title={item.name}
                  sub={item.detail}
                />
              );
            })}
          </SectionCard>
        )}

        {plan.connections.length > 0 && (
          <SectionCard>
            <SectionCardHead
              icon={<ENTITY_ICONS.mcp />}
              title={t("connectionsTitle", { count: plan.connections.length })}
            />
            <p className="border-b border-border/60 px-[15px] py-[9px] text-caption text-muted-foreground">
              {t("connectionsHint")}
            </p>
            {plan.connections.map((c) => (
              <GlanceRow
                key={c.key}
                href={c.href}
                tile={<SoftTile icon={<ENTITY_ICONS.mcp />} />}
                title={c.name}
                sub={null}
                trailing={t("open")}
              />
            ))}
          </SectionCard>
        )}
      </div>

      <div className="flex items-center gap-2">
        <Button asChild variant="outline" size="sm">
          <Link href="/agents">{t("allAgents")}</Link>
        </Button>
        <Button variant="ghost" size="sm" onClick={onDone}>
          {t("done")}
        </Button>
      </div>
    </div>
  );
}

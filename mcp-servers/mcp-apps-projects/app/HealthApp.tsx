import type { Snapshot } from "@shared/health";
import { TABS, type ItemRef, type Tab } from "@shared/trace";
import { ErrorBanner } from "@kit/components/notes";
import { BoardSkeleton } from "@kit/components/skeletons";
import { StandaloneNotice } from "@kit/components/standalone-notice";
import { Page, RefreshButton, SearchField } from "@kit/components/view-header";
import { Tabs, TabsList, TabsTrigger } from "@kit/ui/tabs";
import { TooltipProvider } from "@kit/ui/tooltip";
import { call, messageOf, useView } from "@kit/lib/mcp";
import { Activity } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { BoardProvider, dayDate, useBoard } from "@/lib/board";
import { STRINGS } from "@/lib/i18n";
import { RagBadge } from "@/components/bits";
import { ArtifactsTab, MeetingsTab, PlanTab } from "@/components/delivery";
import { ProblemsTab, RaidTab, RequirementsTab } from "@/components/findings";
import { Overview } from "@/components/overview";
import { StakeholdersTab } from "@/components/people";
import { TracePanel, TraceTab } from "@/components/trace";

export function HealthApp() {
  if (window.parent === window) return <StandaloneNotice title="Project health" icon={Activity} server="projects" />;
  return <ConnectedHealth />;
}

const isTab = (value: unknown): value is Tab => typeof value === "string" && (TABS as readonly string[]).includes(value);

function ConnectedHealth() {
  const [tab, setTab] = useState<Tab>("overview");
  const [loading, setLoading] = useState(false);
  const [trail, setTrail] = useState<ItemRef[]>([]);
  const { app, isConnected, payload, setPayload, error, setError } = useView<Snapshot>("Project health", (input) => {
    if (isTab(input.tab)) setTab(input.tab);
  });

  useEffect(() => {
    if (payload?.tab && isTab(payload.tab)) setTab(payload.tab);
  }, [payload?.tab]);

  const load = useCallback(async () => {
    if (!app) return;
    setLoading(true);
    try {
      setPayload(await call<Snapshot>(app, "get_project_snapshot", {}));
      setError(null);
    } catch (failure) {
      setError(messageOf(failure));
    } finally {
      setLoading(false);
    }
  }, [app, setPayload, setError]);

  useEffect(() => {
    if (isConnected) void load();
  }, [isConnected, load]);

  const select = useCallback((ref: ItemRef) => setTrail((current) => [...current, ref]), []);

  if (!payload) {
    return (
      <Page>
        <ErrorBanner message={error} />
        {!error && <BoardSkeleton />}
      </Page>
    );
  }
  if (payload.empty) {
    const t = STRINGS.en;
    return (
      <Page width="detail">
        <div className="bg-card mt-10 flex flex-col items-center gap-2 rounded-xl border p-8 text-center">
          <Activity className="text-muted-foreground size-6" />
          <h1 className="text-base font-semibold">{t.emptyTitle}</h1>
          <p className="text-muted-foreground max-w-md text-sm">{t.emptyBody}</p>
        </div>
      </Page>
    );
  }

  return (
    <TooltipProvider delayDuration={120}>
      <BoardProvider project={payload.project} health={payload.health} app={app} onSelect={select}>
        <Page className={trail.length ? "min-h-[680px]" : undefined}>
          <Header loading={loading || !isConnected} onRefresh={() => void load()} />
          <ErrorBanner message={error} />
          <Body tab={tab} onTab={setTab} />
        </Page>
        {trail.length > 0 && (
          <TracePanel
            selected={trail[trail.length - 1]}
            history={trail.length - 1}
            onBack={() => setTrail((current) => current.slice(0, -1))}
            onClose={() => setTrail([])}
          />
        )}
      </BoardProvider>
    </TooltipProvider>
  );
}

function Header({ loading, onRefresh }: { loading: boolean; onRefresh: () => void }) {
  const { project, health, t, locale } = useBoard();
  return (
    <header className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
      <div className="flex min-w-0 items-start gap-3">
        <div className="bg-primary text-primary-foreground mt-0.5 flex size-9 shrink-0 items-center justify-center rounded-lg shadow-xs">
          <Activity className="size-4.5" strokeWidth={2.25} />
        </div>
        <div className="min-w-0">
          <div className="text-muted-foreground text-[11px] font-medium tracking-wide uppercase">
            {t.appTitle}
            {project.client ? ` · ${project.client}` : ""}
          </div>
          <h1 className="text-lg leading-tight font-semibold tracking-tight">{project.name}</h1>
          {project.summary && <p className="text-muted-foreground mt-0.5 max-w-3xl text-xs leading-relaxed">{project.summary}</p>}
        </div>
      </div>
      <div className="flex shrink-0 items-center gap-3">
        <div className="flex flex-col items-end gap-1">
          <div className="flex items-center gap-2">
            <span className="text-muted-foreground text-xs">{t.overall}</span>
            <RagBadge rag={health.rag} />
          </div>
          <span className="text-subtle-foreground tabular text-[11px]">
            {project.health ? t.leadsCall : t.derived}
            {project.asOf ? ` · ${t.asOf} ${dayDate(project.asOf, locale)}` : ""}
          </span>
        </div>
        <RefreshButton busy={loading} onClick={onRefresh} label={t.refresh} />
      </div>
      {project.health?.note && (
        <p className="text-muted-foreground border-l-2 pl-2 text-xs sm:hidden">{project.health.note}</p>
      )}
    </header>
  );
}

const SEARCHABLE: Tab[] = ["meetings", "artifacts", "stakeholders", "problems", "requirements", "trace", "raid"];

function Body({ tab, onTab }: { tab: Tab; onTab: (tab: Tab) => void }) {
  const { t, project, health } = useBoard();
  const [query, setQuery] = useState("");
  const count: Partial<Record<Tab, number>> = {
    meetings: project.meetings.length,
    artifacts: project.deliverables.length + project.inputs.length,
    stakeholders: project.stakeholders.length,
    problems: health.metrics.problems.open,
    requirements: project.requirements.length,
    raid: project.raid.filter((r) => r.status === "open").length,
  };
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="max-w-full overflow-x-auto">
          <Tabs value={tab} onValueChange={(next) => onTab(next as Tab)}>
            <TabsList>
              {TABS.map((key) => (
                <TabsTrigger key={key} value={key}>
                  {t.tabs[key]}
                  {count[key] ? <span className="text-subtle-foreground tabular text-[10.5px]">{count[key]}</span> : null}
                </TabsTrigger>
              ))}
            </TabsList>
          </Tabs>
        </div>
        {SEARCHABLE.includes(tab) && (
          <SearchField value={query} onChange={setQuery} placeholder={t.search} label={t.search} className="max-w-[260px] flex-none" />
        )}
      </div>
      {project.health?.note && tab === "overview" && (
        <div className="bg-muted/50 text-muted-foreground rounded-lg border px-3 py-2 text-xs leading-relaxed">
          <span className="text-foreground font-medium">{t.leadsCall}: </span>
          {project.health.note}
        </div>
      )}
      {tab === "overview" && <Overview />}
      {tab === "plan" && <PlanTab />}
      {tab === "meetings" && <MeetingsTab query={query} />}
      {tab === "artifacts" && <ArtifactsTab query={query} />}
      {tab === "stakeholders" && <StakeholdersTab query={query} />}
      {tab === "problems" && <ProblemsTab query={query} />}
      {tab === "requirements" && <RequirementsTab query={query} />}
      {tab === "trace" && <TraceTab query={query} />}
      {tab === "raid" && <RaidTab query={query} />}
    </div>
  );
}

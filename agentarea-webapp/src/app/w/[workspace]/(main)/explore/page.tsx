import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import SubheaderToolbar from "@/components/SubheaderToolbar";
import { browseCatalog } from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import { readUiPrefs } from "@/lib/ui-prefs-server";
import {
  ALL,
  connectionFacets,
  DEFAULT_EXPLORE_TAB,
  DEFAULT_SORT,
  EXPLORE_VIEW_KEY,
  isSortMode,
  normalize,
  PAGE,
  REGISTRY_TYPE,
  toExploreTab,
  type CatalogEntry,
  type CatalogType,
  type RegistryItem,
  type SortMode,
} from "../bundles/components/catalog-data";
import { catalogTasks, filterTasks } from "../bundles/components/catalog-tasks";
import CatalogTasksList from "../bundles/components/CatalogTasksList";
import {
  catalogSections,
  SECTION_SOURCE_SIZE,
  showsSections,
} from "../bundles/components/catalog-sections";
import CatalogGallery, {
  ExploreSortSelect,
  ExploreTypeTabs,
  ExploreViewToggle,
} from "../bundles/components/CatalogGallery";
import { ExplorePendingProvider } from "../bundles/components/explore-pending";
import ExploreContentBlock from "../bundles/components/ExploreContentBlock";
import {
  ExploreConnectionFilters,
  ExploreSearch,
} from "../bundles/components/ExploreFilters";

export const metadata: Metadata = {
  title: "Catalog",
};

interface ExplorePageProps {
  searchParams: Promise<{ [key: string]: string | string[] | undefined }>;
}

function param(v: string | string[] | undefined): string | undefined {
  return typeof v === "string" && v ? v : undefined;
}

// Unified discovery surface: one faceted gallery across every catalog type
// (bundles, agents, skills, connections).
//
// Every browse dimension — type, search, category, sort — is resolved here and
// applied by the server in one ordered, paged query, so the first page is real
// data on first paint and page N means the same thing as page 1. Changing any
// of them round-trips here (nuqs shallow:false); the gallery re-seeds from the
// new props, so loaded state can never go stale.
// Bundles the tasks tab reads its tasks from: the browse endpoint's ceiling,
// far above the catalog's bundle count.
const TASK_BUNDLES = 500;

export default async function ExplorePage({ searchParams }: ExplorePageProps) {
  const sp = await searchParams;
  const tab = toExploreTab(sp.type) ?? DEFAULT_EXPLORE_TAB;
  if (tab === "tasks")
    return <ExploreTasks query={param(sp.q) ?? ""} view={sp.view} />;
  const type: CatalogType = tab;
  const query = param(sp.q);
  const categoryParam = param(sp.category);
  const category =
    categoryParam && categoryParam !== ALL ? categoryParam : undefined;
  const { protocol, hosting, pricing } = connectionFacets(type, sp);
  const sort: SortMode = isSortMode(sp.sort) ? sp.sort : DEFAULT_SORT;

  const initialView = await exploreView(sp.view);

  // The unfiltered catalog opens on Recommended / Popular shelves above the
  // full list. They are picked from the head of the recommended order, which
  // for most types is the first page itself; skills need a longer head.
  const withSections = showsSections({
    query: query ?? "",
    category,
    protocol,
    hosting,
    pricing,
    sort,
    all: ALL,
  });
  const sourceSize = SECTION_SOURCE_SIZE[type];
  const [
    { items, total, categories, protocols, hostings, pricings, error, status },
    sectionSource,
  ] = await Promise.all([
    browseCatalog({
      registryType: REGISTRY_TYPE[type],
      q: query,
      category,
      protocol,
      hosting,
      pricing,
      sort,
      limit: PAGE,
      offset: 0,
    }),
    withSections && sourceSize > PAGE
      ? browseCatalog({
          registryType: REGISTRY_TYPE[type],
          sort,
          limit: sourceSize,
          offset: 0,
        })
      : null,
  ]);
  const tBundle = await getTranslations("BundleInstall");
  const entries: CatalogEntry[] = (items as RegistryItem[]).map((it) =>
    normalize(type, it)
  );
  const sections = withSections
    ? catalogSections(
        type,
        sectionSource
          ? (sectionSource.items as RegistryItem[]).map((it) =>
              normalize(type, it)
            )
          : entries
      )
    : [];

  return (
    // Provider wraps both the subheader (type tabs trigger the transition) and
    // the content (gallery skeletons on isPending) so the switch is flash-free.
    <ExplorePendingProvider>
      <ExploreContentBlock
        subheader={
          // A size container, so the labels fold by the band's own width.
          <div className="explore-cq flex h-full min-w-0 flex-1 items-center">
            <SubheaderToolbar
              categories={<ExploreTypeTabs />}
              // On a phone the search moves to the strip under the subheader
              // and the three filters fold into one Filters button.
              search={<ExploreSearch initialType={type} />}
              searchClassName="max-sm:hidden"
              controls={
                <>
                  <div className="flex items-center gap-3 max-sm:hidden">
                    <ExploreConnectionFilters
                      initialType={type}
                      protocols={protocols ?? []}
                      hostings={hostings ?? []}
                      pricings={pricings ?? []}
                    />
                  </div>
                  <div className="flex items-center sm:hidden">
                    <ExploreConnectionFilters
                      initialType={type}
                      protocols={protocols ?? []}
                      hostings={hostings ?? []}
                      pricings={pricings ?? []}
                      compact
                    />
                  </div>
                  <ExploreSortSelect initialSort={sort} />
                  <ExploreViewToggle initialView={initialView} />
                </>
              }
            />
          </div>
        }
      >
        <CatalogGallery
          initialType={type}
          initialEntries={entries}
          initialTotal={total}
          initialCategories={categories}
          initialProtocols={protocols}
          initialHostings={hostings}
          initialPricings={pricings}
          initialError={
            error
              ? apiErrorMessage({ error, status }, tBundle("catalogLoadFailed"))
              : null
          }
          initialView={initialView}
          initialSections={sections}
        />
      </ExploreContentBlock>
    </ExplorePendingProvider>
  );
}

// Persisted grid/table choice: URL param wins, otherwise the cookie written
// by the view toggle, otherwise grid. Seeds the toggle + gallery defaults so
// the user's last view is restored on return.
async function exploreView(
  view: string | string[] | undefined
): Promise<"grid" | "table"> {
  if (view === "table" || view === "grid") return view;
  const uiPrefs = await readUiPrefs();
  return uiPrefs.views[EXPLORE_VIEW_KEY] === "table" ? "table" : "grid";
}

// The tasks tab: every saved task the catalog's bundles ship, each with the
// button that runs it. Tasks are few and live inside their bundles, so the
// page reads the bundles once and searches the tasks itself.
async function ExploreTasks({
  query,
  view: viewParam,
}: {
  query: string;
  view: string | string[] | undefined;
}) {
  const [{ items, error, status }, view, tBundle] = await Promise.all([
    browseCatalog({
      registryType: REGISTRY_TYPE.bundles,
      sort: DEFAULT_SORT,
      limit: TASK_BUNDLES,
      offset: 0,
    }),
    exploreView(viewParam),
    getTranslations("BundleInstall"),
  ]);
  const bundles = (items as RegistryItem[]).map((it) =>
    normalize("bundles", it)
  );
  const tasks = filterTasks(catalogTasks(bundles), query);

  return (
    <ExplorePendingProvider>
      <ExploreContentBlock
        subheader={
          <div className="explore-cq flex h-full min-w-0 flex-1 items-center">
            <SubheaderToolbar
              categories={<ExploreTypeTabs />}
              search={<ExploreSearch initialType="tasks" />}
              searchClassName="max-sm:hidden"
              controls={<ExploreViewToggle initialView={view} serverRendered />}
            />
          </div>
        }
      >
        <div className="space-y-3">
          <div className="sm:hidden">
            <ExploreSearch initialType="tasks" />
          </div>
          <CatalogTasksList
            tasks={tasks}
            query={query}
            viewMode={view}
            error={
              error
                ? apiErrorMessage(
                    { error, status },
                    tBundle("catalogLoadFailed")
                  )
                : null
            }
          />
        </div>
      </ExploreContentBlock>
    </ExplorePendingProvider>
  );
}

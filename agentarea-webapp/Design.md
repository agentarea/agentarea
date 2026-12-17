# AgentArea Design System

Use this guide to apply AgentArea’s visual roles on the web. The reference shows the two themes, status glyphs, chart series and text styles. [Color & Typography in Figma](https://www.figma.com/design/OEmD7e2Ec9m0U0MdH1YdcV/AgentArea-v2.0?node-id=3025-7551)

## Design Tokens

Theme values live in [`src/styles/theme.css`](src/styles/theme.css). [`tailwind.config.ts`](tailwind.config.ts) exposes the semantic utilities. [`src/app/globals.css`](src/app/globals.css) applies them to the shared CSS, including Ory forms. Update the Figma role and its CSS alias together.

### Colors

The palette pairs AgentArea blue `#3258B6` with white, cool gray and graphite. Components consume the role that describes the surface, text or interaction. Use `hsl(var(--name))` in CSS or SVG and a named utility such as `bg-card` in JSX.

#### Surfaces, text and borders

| Figma role | CSS variable | Light | Dark | Use |
|---|---|---|---|---|
| `surface/canvas` | `--background` | `#FCFCFD` | `#141619` | Main page canvas |
| `surface/shell` | `--layout-background` | `#F3F4F6` | `#181A1E` | Application chrome |
| `surface/sidebar` | `--sidebar-background` | `#F5F6F8` | `#1B1D21` | Workspace navigation |
| `surface/sidebar-active` | `--sidebar-accent` | `#E9EBEF` | `#2D3138` | Selected navigation item |
| `surface/card` | `--card` | `#FFFFFF` | `#202328` | Cards and panels |
| `surface/popover` | `--popover` | `#FFFFFF` | `#25282E` | Menus and popovers |
| `surface/muted` | `--muted` | `#EEF0F3` | `#292D33` | Subtle fills and quiet states |
| `surface/secondary` | `--secondary` | `#EEF0F3` | `#292D33` | Secondary action fill |
| `surface/chat` | `--chat-background` | `#F5F6F8` | `#202328` | Chat canvas |
| `text/default` | `--foreground` | `#181A1F` | `#F2F4F7` | Primary readable text |
| `text/body` | `--text` | `#343941` | `#F2F4F7` | Longer body text |
| `text/muted` | `--muted-foreground` | `#575E69` | `#ACB2BC` | Secondary text, .note and placeholders |
| `text/card` | `--card-foreground` | `#181A1F` | `#F2F4F7` | Text on cards |
| `text/popover` | `--popover-foreground` | `#181A1F` | `#F2F4F7` | Text in popovers |
| `text/sidebar` | `--sidebar-foreground` | `#151515` | `#F4F4F4` | Navigation text |
| `text/sidebar-active` | `--sidebar-accent-foreground` | `#151515` | `#F4F4F4` | Selected navigation text and icon |
| `text/on-secondary` | `--secondary-foreground` | `#181A1F` | `#F2F4F7` | Secondary control labels |
| `text/link` | `--link` | `#3258B6` | `#9EB4F3` | Links and stand-alone brand-colored text |
| `border/subtle` | `--border` | `#DFE2E7` | `#383D46` | Quiet dividers and decorative outlines |
| `border/input` | `--input` | `#7D8591` | `#737C8A` | Interactive field boundaries |
| `border/focus` | `--ring` | `#3258B6` | `#9EB4F3` | Keyboard focus, with offset on filled controls |
| `border/sidebar` | `--sidebar-border` | `#DEDEDE` | `#363636` | Sidebar divider |
| `border/sidebar-focus` | `--sidebar-ring` | `#3258B6` | `#9EB4F3` | Focus in the sidebar |

Use `border-border` for decorative dividers and `border-input` when a field needs a visible boundary. Use `ring-ring` or `border-ring` for focus. Offset the ring on filled controls so it stays visible against the surrounding surface.

The current navigation row uses a cool gray fill and medium-weight text. Expanded sections use the chevron to show their state. The sidebar focus ring uses brand blue. Shared controls inside the sidebar inherit its surface and text colors.

#### Actions, badges and status

| Figma role | CSS variable | Light | Dark | Use |
|---|---|---|---|---|
| `action/primary` | `--primary` | `#3258B6` | `#365CC4` | Filled primary action |
| `action/primary-hover` | `--primary-hover` | `#254393` | `#4268CC` | Filled primary action, hover |
| `action/on-primary` | `--primary-foreground` | `#FFFFFF` | `#FFFFFF` | Text on both primary button states |
| `action/brand` | `--brand-action` | `#181A1F` | `#383D46` | Filled action with the AgentArea mark |
| `action/brand-hover` | `--brand-action-hover` | `#343941` | `#434955` | Filled action with the AgentArea mark on hover |
| `action/on-brand` | `--brand-action-foreground` | `#FFFFFF` | `#FFFFFF` | Text and mark on the filled brand action |
| `action/accent` | `--accent` | `#3258B6` | `#365CC4` | Filled brand accent |
| `action/accent-hover` | `--accent-hover` | `#254393` | `#4268CC` | Filled accent, hover |
| `action/on-accent` | `--accent-foreground` | `#FFFFFF` | `#FFFFFF` | Text on filled accent |
| `action/sidebar-primary` | `--sidebar-primary` | `#3258B6` | `#365CC4` | Filled sidebar action |
| `action/on-sidebar-primary` | `--sidebar-primary-foreground` | `#FFFFFF` | `#FFFFFF` | Text on filled sidebar action |
| `action/destructive` | `--destructive` | `#B42332` | `#BF3044` | Filled destructive action |
| `action/on-destructive` | `--destructive-foreground` | `#FFFFFF` | `#FFFFFF` | Text on filled destructive actions |
| `badge/brand` | `--accent-subtle` | `#EDF1FA` | `#232D46` | Soft blue label background |
| `badge/on-brand` | `--accent-subtle-foreground` | `#3258B6` | `#9EB4F3` | Text on soft blue labels |
| `status/success` | `--status-success` | `#08754D` | `#60D5A5` | Active or successful glyph |
| `status/info` | `--status-info` | `#3258B6` | `#9EB4F3` | Running and done glyphs |
| `status/attention` | `--status-attention` | `#181A1F` | `#F2F4F7` | Needs action or approaching a limit. Pair with a label |
| `status/danger` | `--status-danger` | `#B42332` | `#FF9BA7` | Error text, failed glyph, or exceeded limit |

Use `bg-primary text-primary-foreground hover:bg-primary-hover` for the main action. Use `text-link` and an underline for links, `bg-accent-subtle text-accent-subtle-foreground` for brand badges, and `text-status-danger` for readable error text. Budget usage uses attention at 80% and danger at 100%. Accompany those colors with a readable state label.

#### Chart palette

| Figma role | CSS variable | Light | Dark | Use |
|---|---|---|---|---|
| `chart/1` | `--chart-1` | `#3258B6` | `#9EB4F3` | Primary data series and Spend Trend |
| `chart/2` | `--chart-2` | `#434955` | `#C9CED6` | Neutral comparison series |
| `chart/3` | `--chart-3` | `#626A76` | `#A6ADBA` | Neutral comparison series |
| `chart/4` | `--chart-4` | `#75808B` | `#87919E` | Neutral comparison series |
| `chart/5` | `--chart-5` | `#848A94` | `#707984` | Neutral comparison series |

Use blue `chart-1` for the main measure, including spend. Use neutral `chart-2` through `chart-5` for comparisons and identify each series with a label or a distinct line pattern.

### Typography

Inter is loaded by the root layout for Latin and Cyrillic. Use the named utility to apply size, line height and weight together. Use `font-mono` for technical content such as code, IDs and aligned values where appropriate. Initials in avatar marks scale with the icon geometry.

| Figma style | Tailwind | Size / line height | Weight | Use |
|---|---|---|---|---|
| Page title | `text-page-title` | 20 / 28 px | 700 | Page title · H1 |
| Section title | `text-section-title` | 16 / 24 px | 600 | Section heading · H2/H3 |
| Body | `text-body` | 14 / 20 px | 400 | Descriptions and reading text |
| Compact body | `text-compact` | 13 / 18 px | 400 | Table cells and input values |
| Control label | `text-control` | 13 / 18 px | 500 | Buttons, tabs and field labels |
| Caption | `text-caption` | 12 / 16 px | 400 | Supporting text, hints and statuses |
| Metadata | `text-meta` | 11 / 16 px | 500 | Short timestamps and metadata |
| Annotation | `text-annotation` | 8 / 11 px | 500 | Short blueprint badges such as period tags |

Use `text-meta` for short metadata only. Use `text-caption text-muted-foreground` for notes and supporting text. Use compact body in tables and fields, and control labels for buttons, tabs and form labels.

### Spacing and radius

`ContentBlock` applies `px-4 py-5` to the content area. Cards use responsive padding of 14, 16 and 18 px. The base radius is 8 px (`rounded-lg`), with 6 px (`rounded-md`) and 4 px (`rounded-sm`) variants.

### Elevation and transitions

`shadow-card` provides neutral elevation. Clickable cards use `hover:shadow-md`. Keep shared control transitions in their existing components and use a visible focus ring for keyboard interaction.

## Themes

`next-themes` applies `.dark` at the root and supports light, dark and system settings. Most components use the same Tailwind classes across themes. Check both themes when changing a surface, especially text on tinted backgrounds and visible input borders.

## Component Primitives

| Component | Reference |
|---|---|
| Card | `bg-card text-card-foreground border-border` in `ui/card.tsx` and `.card` |
| Button | `text-control` for regular labels, `text-caption` for dense toolbar controls |
| Input | `bg-card border-input text-compact`, with a one-pixel `border-ring` on focus |
| Toolbar search | Borderless `SearchInput` with a stronger search icon when focused |
| StartAgentButton | Graphite `bg-brand-action` for the filled button with the AgentArea mark |
| Label | `text-control leading-none` for field labels (13 / 13 px) and `text-caption text-muted-foreground` for supporting copy |
| Link | `text-link` and a visible underline on hover or in flowing text |
| Loader | `.loader-primary` uses `--link`. `.loader-light` uses the label color for filled primary controls. |

## Usage Guidelines

Choose the component and the semantic class before adding CSS. When a role is missing, add it to the Figma reference, `theme.css` and the Tailwind map. Color variables contain HSL channels so existing opacity modifiers and SVG paints resolve in each theme.

---


## Patterns & Conventions

The token reference above is the *vocabulary*. This section is the
*grammar* — how the existing pages compose those tokens. Read before
adding a new page or visual component, and grep an existing file
referenced here when in doubt.

### Page shell

Every page renders inside `<ContentBlock>` (`src/components/ContentBlock`).
Pick one of two header shapes:

- `{ title, description?, backLink?, controls? }` — for nested resource
  pages.
- `{ breadcrumb: [{label, href?}], description?, controls? }` — for
  index pages and dashboards.

Use section title for plain headers and semibold body for the final breadcrumb.
On phones, the final breadcrumb uses semibold caption.

`<ContentBlock>` already wraps in `flex h-full flex-col overflow-hidden`
and pads its content area (`px-4 py-5`) — **do not double-wrap**.
Children go directly inside; a `<div className="main-content">` or a
`p-4` wrapper on top doubles the padding. A page that needs the content
edge to edge (a split pane, a file manager) passes `className="p-0"`.

List pages put their controls in the `subheader` band through
`SubheaderToolbar` (categories, search, then controls on the right) —
see "List page chrome" in `AGENTS.md`. The subheader is shown even
when the list is empty.

For RSC data, lazy-load with `<Suspense>` and a skeleton of what is
coming — never a spinner. The header and subheader stay outside the
boundary:

```tsx
<Suspense key={`${search}-${tab}`} fallback={<FooSkeleton viewMode={tab} />}>
  <FooContent search={search} viewMode={tab} />
</Suspense>
```

Reference: `src/app/w/[workspace]/(main)/triggers/page.tsx` (page with
subheader + controls), `src/app/w/[workspace]/(main)/inbox/page.tsx`
(page skeleton shared with `loading.tsx`).

### Surfaces — pick the right one

There are **two** surface kinds. They look similar; they behave
differently. The difference matters for affordance.

#### a) Clickable list/grid card
Reach for the `<Card>` atom (`ui/card.tsx`). It composes `card
card-shadow` from `globals.css`, which **bakes in `cursor-pointer` and
hover-shadow**. Use it where the whole card is a link.

```tsx
<Link href={`/agents/${agent.id}`}>
  <Card className="group h-full p-0 hover:-translate-y-0.5 active:scale-[0.99] hover:border-primary/20">
    …
  </Card>
</Link>
```

Reference: `src/app/w/[workspace]/(main)/agents/components/AgentCard.tsx` is the
flagship pattern.

#### b) Static dashboard widget / panel
**Do not use `<Card>`** — its `cursor-pointer` makes the user think the
panel itself is clickable. Build a panel from raw tokens:

```tsx
<section className="rounded-md border border-border bg-card text-card-foreground card-shadow">
  <header className="flex items-center justify-between border-b border-border px-4 py-3">
    <h2 className="text-section-title">Spend</h2>
    <span className="note">12% of cap</span>
  </header>
  <div className="space-y-4 p-4">…</div>
</section>
```

Why this shape:
- Uses the same card surface and divider roles as `.card`.
- `.card-shadow` reuses the documented elevation.
- Explicit `<header>` strip mirrors `ContentBlock` header style and
  gives the panel an obvious title region.
- No `cursor-pointer`, no hover-lift — affordance matches the static
  widget intent.

#### c) List rows inside a panel
Use `.card-item` (`rounded-md border border-border pr-[7px]
transition-colors`). Stack them with `space-y-1` or `space-y-2`. Keep
hover subtle: `hover:bg-muted/40`. Don't apply `.card-shadow` to inner
rows.

### Tables

Project convention is plain `<table>` with these rules — no heavy table
library:

- Wrapper: `overflow-x-auto`.
- `<thead>` row: `text-meta uppercase tracking-wide text-muted-foreground`,
  cells `pb-2 font-medium`.
- Body cells use `text-compact`.
- Numeric cells: `tabular-nums text-right`. Always.
- Row hover: `hover:bg-muted/40`.
- Row separator: `border-t border-border`.
- Cell padding: `py-2 pr-3`.
- Truncate long strings: wrap `<td>` with `max-w-[260px] truncate`.

Status emphasis: only the **number** turns red, never the row
(`<span className={count > 0 ? "text-status-danger" : undefined}>`).

### Empty states

For full-page or full-section empty: `<EmptyState>` from
`src/components/EmptyState/`. Provide `title`, `description`,
`iconsType`, optional `action`.

For *inline* empty inside a panel sub-section (e.g. blockers panel
with nothing waiting), a single muted line is enough — no decorations:

```tsx
<div className="py-6 text-center text-body text-muted-foreground">
  No blockers — fleet healthy.
</div>
```

Don't render an EmptyState inside a panel sub-section — the icon and
heading are too heavy for that scale.

### Status / banners

**One status component, icons only.** A status is a shared visual
language, not a per-page decision: a status is always a lucide glyph from
`<StatusIndicator kind>` — never a plain coloured dot, a coloured `<Badge>`,
or a glyph/colour picked at the call site.

The whole vocabulary is a closed set of **kinds** (`StatusKind` in
`src/lib/status.ts`). The kind fixes the glyph and its colour; the label
next to it stays neutral:

| kind | glyph | colour | means |
|---|---|---|---|
| `draft` | `CircleDashed` | muted | not set up, never attempted, unknown |
| `queued` | `Circle` | muted | accepted, not started |
| `scheduled` | `Clock` | muted | waiting for its moment |
| `running` | `LoaderCircle` (spins, motion-safe; still in menus) | `--status-info` | in flight |
| `attention` | `CircleAlert` | `--status-attention` (foreground) | waiting on a person — "Needs action" |
| `paused` | `CirclePause` | muted | paused |
| `active` | `CircleDot` | `--status-success` | switched on and healthy |
| `off` | `CircleMinus` | muted | switched off, stopped, expired |
| `done` | `CircleCheck` | `--status-info` | finished successfully |
| `failed` | `CircleX` | `--status-danger` | error, broken |
| `cancelled` | `CircleSlash` | muted | cancelled, revoked, rejected |

- **Task status** — every surface that shows a task's state (list row,
  table cell, page header, inbox, filter select, detail sheet) renders
  `<TaskStatus status={…} />` from `src/components/TaskStatus.tsx`.
  Everything that waits on a person (input, approval, continuation,
  blocked) is one status, **Needs action** — the task view says which. Use
  `caption="auto" | "never"` for dense rows, and
  `useTaskStatusLabel(status)` when prose needs the name on its own.
- **Every other status** (agent, trigger, trigger execution, MCP,
  connection, API key, payment, policy, invitation, billing) — a
  `get<Entity>StatusPresentation()` in `src/lib/status.ts` returns
  `{ label, kind }`; render `<StatusIndicator kind={p.kind}>`. A status the
  helpers don't cover gets a new case there, never a local map at the call
  site. A local vocabulary (connection verdict, invitation expiry) maps to
  `StatusKind`, not to colours.
- **Glyph only** — `<StatusIndicator kind="…" aria-label="…" />` without
  children (avatar corner, graph node, group header marker). Charts that
  need the raw colour read `STATUS_KIND_COLOR[kind]`.
- **Inline destructive accent** (e.g. failure count): only the
  number/value turns `text-status-danger`; surrounding row stays neutral.
- **Pills / tags** (e.g. A2UI marker): `rounded-full bg-accent-subtle px-2 py-0.5 text-meta text-accent-subtle-foreground`.
- **Banners — use sparingly**, one per page max: `<NoticeBanner>`
  (`@/components/NoticeBanner`). Neutral surface (`bg-muted/40`, `border`,
  foreground text); the tone only picks the mark. `info` (`Info`, muted) for a
  fact about the page — read-only, archived, managed by a bundle;
  `attention` (`CircleAlert`, `--status-attention`) when something waits on
  the reader. Never an amber/yellow fill or a warning triangle: a notice is
  not an alarm, and neither colour is in the palette.

```tsx
<NoticeBanner title="Managed by bundle acme" action={<Button size="xs">Duplicate</Button>}>
  Change it in the bundle and redeploy.
</NoticeBanner>
```

Don't add toast notifications for system events (project preference) —
surface state in-place via banners or inline text.

### Buttons in headers

Header CTA pattern (matches `agents/page.tsx`):

```tsx
<Button className="shrink-0 gap-2" size="xs">
  <Plus className="h-5 w-5" />
  Deploy new agent
</Button>
```

`size="xs"` is the dense toolbar button (24px). Default size (36px) is
for in-form CTAs. Loading state goes through `isLoading` prop — the
button renders the spinner; don't hand-roll.

### Icons

- Library: `lucide-react`. Don't mix with other icon sets.
- Sizes: `h-4 w-4` inline with text; `h-5 w-5` inside buttons; `h-4
  w-4` for section header icons next to a title.
- Buttons with icons get `gap-2`; section headers with icons get
  `gap-2`.

### Numerics

- Currency / counts → `tabular-nums` so digit columns align.
- Currency: `Intl.NumberFormat("en-US", { style: "currency", currency:
  "USD", minimumFractionDigits: 2, maximumFractionDigits: 2 })`.
  For very small values (< $0.01), expand to 4 fraction digits so the
  number isn't misleadingly rendered as `$0.00`.
- Relative time: short forms `just now`, `Nm ago`, `Nh ago`, `Nd ago`.
  Don't use a heavy date library if you don't already need one.

### Internationalization

- Strings live in `messages/en.json` + `messages/ru.json` under section
  keys (e.g. `Metadata`, `Common`, `AgentsPage`).
- Sidebar items have a `titleKey` matched against `Sidebar.*` keys.
- **Add a new key to *both* locale files in the same change**. A
  missing key falls back to the literal `Section.key` string —
  visually broken.
- New page metadata `title` is plain English in the file but rendered
  via `getTranslations`.

### Loading

Content loads behind a skeleton of itself, never a spinner: the page
keeps its header and subheader, and the content area shows the shape
of the view the user picked — `CollectionSkeleton` (cards or table,
from `@/components/Skeleton`) fed the page's real grid classes and
column headers, or a page-level skeleton that `loading.tsx` and the
page's `<Suspense>` fallback share. `LoadingSpinner` is for an action
in flight inside a control (`Button isLoading`), not for a page.

### Dark mode is mandatory

Use semantic colors for each surface and verify its text, field boundaries and focus indication in both themes. Shared roles resolve to the theme values in `theme.css`.

### Anti-patterns

- Using `<Card>` atom for a static dashboard widget — it forces
  `cursor-pointer` and hover-lift on a non-clickable element. Use the
  panel pattern in §"Surfaces" instead.
- Inline `style={{ … }}` for spacing or color — breaks the token
  system. Allowed only for animated transforms or inline svg patterns.
- Hardcoding hex in component code — always use tokens
  (`bg-primary`, `text-muted-foreground`, `text-status-danger`).
- Toast notifications for system events.
- Custom `h1` / `h2` sizing per page — `globals.css` already defines
  the scale.
- Hover-translate / scale on non-clickable elements — confuses
  affordance.
- Mixing icon libraries.
- Skipping i18n keys "for now".
- Re-implementing a status at the call site — a coloured dot, a coloured `<Badge>`, a lucide `CheckCircle`/`XCircle`
  chosen locally, a state→colour map — instead of `<StatusIndicator kind>`
  / `<TaskStatus>`. The copies drift the moment the design moves.
- Copy-pasting a block of JSX that already exists as a component.
  Second occurrence of a UI pattern → extract it into
  `src/components/` and use it in both places in the same change.

### New-component checklist

- [ ] Uses tokens (`bg-card`, `text-muted-foreground`, etc.) for surfaces.
- [ ] Light + dark variants present.
- [ ] No new global CSS unless added to `globals.css` `@layer base|utilities`.
- [ ] Numeric data uses `tabular-nums`.
- [ ] If clickable, hover/transition matches the card pattern; if
      not clickable, no `cursor-pointer`.
- [ ] Empty state goes through `<EmptyState>` (or muted inline copy
      for panel sub-sections).
- [ ] Lucide icon, sized `h-4 w-4` or `h-5 w-5` inline with text.
- [ ] Strings keyed in `messages/en.json` and `messages/ru.json`.
- [ ] Page-level component wrapped in `<ContentBlock>`; a list page's
      subheader goes through `SubheaderToolbar` (see "List page chrome"
      in `AGENTS.md`).
- [ ] Loading shows a skeleton of the content, with the header kept.
- [ ] Surface choice is intentional — clickable card vs static panel.
- [ ] Searched `src/components/` first — reused the existing component
      instead of a second variant of it.
- [ ] Status shown through `<TaskStatus>` (tasks) or
      `<StatusIndicator kind>` fed by a `src/lib/status.ts` presentation
      (everything else) — no dots, no coloured badges.

### References

- `src/components/ContentBlock/ContentBlock.tsx` — page shell.
- `src/components/ui/card.tsx` + `globals.css` `.card`/`.card-shadow`/
  `.card-item` — surface atoms.
- `src/components/ui/button.tsx` — variants reference.
- `src/app/w/[workspace]/(main)/agents/components/AgentCard.tsx` — flagship clickable
  card pattern.
- `src/app/w/[workspace]/(main)/inbox/page.tsx` — minimal RSC page pattern.
- `src/app/w/[workspace]/(main)/dashboard/components/*.tsx` — static panel pattern
  (Spend, Blockers, Agent rows).
- `src/styles/theme.css` — palette, theme aliases and typography.
- `src/app/globals.css` — base styles, utilities and Ory theme integration.
- `src/components/TaskStatus.tsx` + `src/lib/status.ts` +
  `src/components/ui/status-indicator.tsx` — the status stack.

---

*Last updated: 2026-12-10*

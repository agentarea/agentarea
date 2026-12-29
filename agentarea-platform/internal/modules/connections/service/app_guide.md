An app is a few files, passed as text to `apps_publish` by name. The platform decides from app.yaml how to run it, and keeps access and versions.

There are two kinds, by where the data lives:

- **The data is in connections** (GitHub, analytics, a CRM): declare them in `uses`. Nothing runs and nothing is stored; every opening reads the data afresh, as whoever is looking.
- **The app keeps the data itself**: declare `tables`. It gets a database, a history and tools agents use.

One app is one of them, from its first version.

# app.yaml

```yaml
name: Releases                    # the name in the list of apps
about: What came out this week    # one sentence, read by people and agents
lang: en                          # the language of the pages
```

## uses: read connections

```yaml
uses:
  github:                         # the connection's name or id, as tools_search shows it
    why: Show releases and open pull requests   # whoever opens another person's app reads this before allowing it
    read: [list_releases, list_pull_requests]   # only tools marked read-only
    # connection: the connection's name or id, when the pages call it by another name
views:                            # optional: other screens, each opened and pinned on its own
  - { page: week.html, title: By week }
tiles:                            # optional: small views people put on their dashboard
  - { page: count.html, title: Releases this week, size: small }
  - { page: latest.html, title: Latest releases, size: medium, opens: week.html }
```

Find the tools with `tools_search` and call them with `tools_call_read` first: the page gets the same answer, so write it for what you really saw. A tool that is not marked read-only cannot be used.

`agentarea` in `uses` is the workspace itself: `runs_list`, `inbox_list`, `task_definitions_list`, `triggers_list`, `agents_list`, `projects_list`, `streams_list`, `streams_list_events`, `stream_events_read_stream` and the other tools of those toolsets that only read. Call them without `workspace`. A list comes as `{ result: [...] }`, events as `{ events: [...], facets }`.

```js
const { events, facets } = await tools.agentarea.streams_list_events({ since, limit: 50 });
```

A page calls them as `tools[connection][tool](arguments)`:

```js
const releases = await tools["github"].list_releases({ owner, repo, perPage: 10 });
```

It gets the tool's structured content, or its text parsed as JSON, or the text. A refusal is thrown with a clear text: show it where the data would be. One answer is at most 64 KB: ask for few rows and few fields. Read things at once with `Promise.allSettled`, so one connection that does not answer does not empty the page. `window.app` is not there.

An answer is kept for five minutes in the viewer's tab, so the next screen of the app shows at once. The same read made again on one screen goes to the connection: make a refresh button repeat the reads. Few reads made at once open faster than many in a row.

Let people get from a number to what it is made of. Links are ordinary `<a href>`:

- `/tasks/<id>`, `/agents/<id>`, `/inbox`, `/events?stream=<stream id>&event=<event id>`: a screen of the workspace, without `/w/<workspace>`.
- `week.html`: another view of this app.
- `https://...`: only an address that came whole in what the page read, such as an issue's `html_url`. One the page put together is not opened.
- `source:github` or `source:github/list_releases`: the records the page got from that connection. Put it at the block that shows them, with the connection's name as its text.

Make a row lead to the thing itself, and a number to the view that explains it.

A tile answers one question at a glance, like a widget on a phone. A person puts tiles of different apps side by side, so give an app one for each question it answers, and more than one size where it helps. The dashboard draws the frame and the title above it: the page is only what is under the title.

- `small`: 1 of 4 columns, about 240 × 130 px, on a phone 170 × 130: one number and what it is compared with.
- `medium`: 2 columns, about 500 × 130 px: a number with its chart, or three rows.
- `large`: 2 columns and 2 rows, about 500 × 310 px: a list of eight rows, or a chart with its numbers.

It does not scroll: show what fits, the most important first. No sentences about what it is. Rows are links, as above. The title leads to `opens`, one of the app's screens, or to index.html. An app with no tiles is placed as its name.

## tables: keep data

```yaml
tables:
  books:                          # keys are a-z, 0-9 and _
    title: Books
    fields:
      title: { type: text, title: Title, required: true }
      shelf: { type: choice, title: Shelf, options: [Home, Office] }
      due:   { type: date, title: Return by }
      back:  { type: yes_no, title: Returned }
reminders:                        # optional
  overdue: { table: books, date: due, days_before: 1, unless: { back: true }, text: "Return tomorrow: {title}" }
```

Field types: `text`, `long` (multi-line text), `number`, `money`, `date` (YYYY-MM-DD), `yes_no`, `choice` (with `options`), `file`, `link` (with `table`: another table, holds a record's id). `id`, `created_at` and `updated_at` are kept for you.

Every table gets the tools `list_`, `add_`, `change_` and `remove_`, which agents use too. Reminders whose day has come are in the tool `due_reminders`, which a stream can poll. A field can be added at any time; earlier records stay.

Data comes through `window.app`, as whoever is looking:

```js
await app.ready                              // { name, me, tables }
app.onChange(draw)                           // calls draw once the data is there and after every change, others' too
app.list("books")                            // records, newest first
await app.add("books", { title })            // a refusal is thrown with a clear text: show it
await app.change("books", id, { back: true })  // null clears a field
await app.remove("books", id)
await app.history(id)                        // [{ op, before, after, who, at }]
await app.saveFile(file)                     // an id for a file field, up to 1.4 MB; a large image is scaled down
await app.fileUrl(id)                        // a data: URL
```

Leave empty fields out of `add`. An app with tables has one screen, index.html.

# index.html

The main screen, a piece of HTML without `<html>`, `<head>` or `<body>`: markup, `<style>` and `<script>`. Every other page is written the same way. Draw anything: a table, a board, charts in SVG or canvas. There is no network: no CDN, no outside images or fonts. Put data on the screen with `textContent`, never `innerHTML`.

Styling is there already: the font, light and dark theme, `button` (`class="main"` for the main one, `"plain"` for no border), `input`, `select`, `textarea`, `label`, `table`, `dialog`.
Classes: `.card`, `.row`, `.grow`, `.muted`, `.bad`, `.good`, `.warn`, `.chip`, `.num` (a large number), `.empty`.
Colors: `var(--foreground)`, `--muted-foreground`, `--background`, `--muted`, `--border`, `--danger`, `--success`, `--warning`, `--info`. Do not invent colors of your own.
`alert`, `confirm` and `prompt` do not work: ask in a `<dialog>`. The screen is opened on phones too, from 360 px wide, without sideways scrolling. Set event handlers in the script, not as attributes.

# Publishing

`apps_publish` without `app_id` makes a new app and answers with its `app_id` and `url`: give the person the link. `slug` is the app's name in that link, Latin letters, digits and hyphens; without it the link is made from the app's name, so give one to an app whose name is not in Latin letters. The link stays when the app is renamed. To change an app, read its files with `apps_source`, then publish all of them with its `app_id`; the data stays. The app belongs to the person you build it for and is private until they share it: to give a project's members access, add it to the project with `projects_add_connection`. An app with `uses` shows each of them only what their own access reaches, and asks everyone but the person who published it to allow the reads first. The tools of an app's tables are the person's too: to fill or read it yourself, ask them to give you access to the app's connection. The person pins the app to the sidebar, the dashboard or the overview of all workspaces with the pin above it.

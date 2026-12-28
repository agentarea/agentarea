An app is two files, passed as text to `apps_publish`. The platform runs the server, the database, access, history and versions.

# app.yaml

```yaml
name: Books                       # the name in the list of apps
about: Who borrowed which book    # one sentence, read by people and agents
lang: en                          # the language of the screen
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

# screen.html

A piece of HTML without `<html>`, `<head>` or `<body>`: markup, `<style>` and `<script>`. Draw anything: a table, a board, charts in SVG or canvas. There is no network: no CDN, no outside images or fonts.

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

Leave empty fields out of `add`. Put data on the screen with `textContent`, never `innerHTML`.

Styling is there already: the font, light and dark theme, `button` (`class="main"` for the main one, `"plain"` for no border), `input`, `select`, `textarea`, `label`, `table`, `dialog`.
Classes: `.card`, `.row`, `.grow`, `.muted`, `.bad`, `.good`, `.warn`, `.chip`, `.num` (a large number), `.empty`.
Colors: `var(--foreground)`, `--muted-foreground`, `--background`, `--muted`, `--border`, `--danger`, `--success`, `--warning`, `--info`. Do not invent colors of your own.
`alert`, `confirm` and `prompt` do not work: ask in a `<dialog>`. The screen is opened on phones too, from 360 px wide, without sideways scrolling.

# Publishing

`apps_publish` without `app_id` makes a new app and answers with its `app_id` and `url`: give the person the link. To change an app, read its files with `apps_source`, then publish both files with its `app_id`; the data stays. The app belongs to the person you build it for and is private until they share it: to give a project's members access, add it to the project with `projects_add_connection`. Its tables' tools are theirs too: to fill or read it yourself, ask them to give you access to the app's connection.

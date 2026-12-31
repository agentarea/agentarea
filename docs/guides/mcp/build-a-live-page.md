---
title: Build a live page
type: guide
description: "Turn an HTML file in your workspace into a dashboard that reads your connections each time someone opens it."
prerequisites:
  - /concepts/integration/mcp
related:
  - /guides/mcp/connect-a-remote-server
  - /guides/mcp/connect-a-private-server
  - /reference/platform-toolsets
last_updated: 2026-12-29
---

Do this when people need to look at current numbers, and an agent should not
rebuild the report every time. An agent, or you, writes the HTML once. Opening
or refreshing it runs the page's own code, not a model.

[Build an app](/guides/mcp/build-an-app) instead when the tool has data of its
own to keep or change. A live page only reads.

## Prerequisites

<Info>
- A connection in the same workspace, with tools marked read-only. A tool
  without that mark is not available to a page.
</Info>

## Declare what the page reads

List the tools under the name of their connection, in a JSON script with the id
`agentarea`:

```html
<script type="application/json" id="agentarea">
{"reads": {"crm": ["list_deals"]}}
</script>
```

The names are the ones shown in **Connections**. A page can declare up to 10
connections with 20 tools each. A call to anything else is refused.

## Call the tools

`tools.<connection>.<tool>(arguments)` returns a promise of what the tool
answered: parsed JSON, or text when it is not JSON. Use brackets for a name that
is not a plain word:

```html
<ul id="deals"></ul>
<script>
  async function refresh() {
    const list = document.getElementById("deals");
    try {
      const { deals } = await tools["crm"].list_deals({ stage: "won" });
      list.replaceChildren(...deals.map((deal) => {
        const item = document.createElement("li");
        item.textContent = `${deal.name}: ${deal.amount}`;
        return item;
      }));
    } catch (error) {
      list.textContent = error.message;
    }
  }
  refresh();
</script>
```

A failed call rejects with the reason, so show it: a viewer without access to
one connection still sees the rest of the page.

Put what you read into the page as text (`textContent`), never as markup.

An answer is kept for five minutes in the viewer's tab. The same call made again
on one screen goes to the connection, so a refresh button works by calling again.

## Link to where a number comes from

Write ordinary links. The viewer opens them, because a page cannot go anywhere
itself:

| `href` | Opens |
| --- | --- |
| `/tasks/<id>`, `/agents/<id>`, `/inbox`, `/events?stream=<id>&event=<id>` | A screen of the workspace. Leave out `/w/<workspace>`. |
| `https://...` | A site, in a new tab. The address must be in the data the page read, as a value of its own. |
| `source:crm`, `source:crm/list_deals` | The records the page got from the connection, or from one tool of it. |

```js
const link = document.createElement("a");
link.href = deal.url;
link.textContent = deal.name;
```

A link the page put together from pieces is not opened, so a page cannot carry
what it read to another site in an address.

## Open it

Save the file as `.html` in **Files** and open it there. The page asks once
whether it may read the listed tools for you, and asks again after its content
changes.

Above the page you can:

- **Pin to sidebar**: the page appears under **Pinned** and opens full size from
  there. A pin is yours alone.
- **Change with an agent**: a new task opens with the page named in it. Write
  what to change and send it.
- **Edit code**: edit the HTML in place.

Beside the page are the connections it is made from: the logo, why the page reads
it, when it answered and how many rows. On a narrow screen they are in a line at
the bottom. Select one to see the records it gave and what was asked.

Every call is made as the person looking at the page. Two people can see
different data in the same file, and each call is checked against their access
and the workspace's policies.

## Limits

- The page has no network: styles, scripts and images are inlined in the file.
- It works only inside AgentArea. A downloaded copy opens without data.
- An answer from an API connection is limited to 64 KB, so ask for fewer rows.
- Chrome and other Chromium browsers from version 152 stop a page from sending
  data out. Other browsers do not fully; there the page says so and asks at
  every opening.

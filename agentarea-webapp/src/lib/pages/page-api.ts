/**
 * What a live page finds as `tools`: `await tools["my-crm"].list_deals({...})`
 * calls a connection's tool. The page has no network and no key: every call is
 * a message to the file viewer around it, so a page opened anywhere else has
 * nobody to ask. Its links go the same way.
 */
const PAGE_API = `(() => {
  // Whoever put markup into this page's text gets no script to run from a
  // link or a form either.
  const isScript = (url) => /^[\\u0000-\\u0020]*j\\s*a\\s*v\\s*a\\s*s\\s*c\\s*r\\s*i\\s*p\\s*t\\s*:/i.test(url ?? "");
  const urls = ["href", "xlink:href", "action", "formaction"];
  // Taken now and called on the element: a form's own field can be named
  // "getAttribute" and stand in for the method.
  const { getAttribute } = Element.prototype;
  const runsScript = (element) => element instanceof Element && urls.some((name) => isScript(getAttribute.call(element, name)));
  const guard = (elements) => (event) => {
    let blocked = true;
    try {
      blocked = elements(event).some(runsScript);
    } finally {
      if (blocked) {
        event.preventDefault();
        event.stopImmediatePropagation();
      }
    }
  };
  for (const kind of ["click", "auxclick"]) addEventListener(kind, guard((event) => event.composedPath()), true);
  addEventListener("submit", guard((event) => [event.target, event.submitter]), true);

  const session = Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) => byte.toString(16)).join("");
  const waiting = new Map();
  let last = 0;
  const call = async (connector, tool, given) => {
    const args = JSON.parse(JSON.stringify(given));
    if (args === null || typeof args !== "object" || Array.isArray(args)) {
      throw new Error("The arguments of " + connector + ": " + tool + " must be an object");
    }
    return new Promise((resolve, reject) => {
      const id = ++last;
      waiting.set(id, { resolve, reject });
      parent.postMessage({ method: "agentarea/read", session, id, connector, tool, args }, "*");
    });
  };
  addEventListener("message", (event) => {
    const message = event.data;
    if (event.source !== parent || message?.method !== "agentarea/answer" || message.session !== session) return;
    const asked = waiting.get(message.id);
    waiting.delete(message.id);
    if (message.ok) asked?.resolve(message.data);
    else asked?.reject(new Error(message.error));
  });

  // Any name is a connection and any name of it a tool. "then" is neither:
  // await looks it up on whatever it is given.
  const named = (make) => new Proxy(Object.freeze({}), {
    get: (_, name) => typeof name === "string" && name !== "then" ? make(name) : undefined,
  });
  // The page has nowhere to go itself: the viewer opens its links. Last, so a
  // page that handles a click on its own link keeps it.
  const follow = (event) => {
    if (event.defaultPrevented) return;
    const link = event.composedPath().find((element) => element instanceof Element && /^a$/i.test(element.tagName) && getAttribute.call(element, "href") !== null);
    const href = link && getAttribute.call(link, "href");
    if (!href || href.startsWith("#")) return;
    event.preventDefault();
    if (event.type === "auxclick" && event.button !== 1) return;
    parent.postMessage({ method: "agentarea/link", session, href, newTab: event.metaKey || event.ctrlKey || event.button === 1 }, "*");
  };
  for (const kind of ["click", "auxclick"]) addEventListener(kind, follow);

  const tools = named((connector) => named((tool) => (args = {}) => call(connector, tool, args)));
  Object.defineProperty(window, "tools", { value: tools });
  parent.postMessage({ method: "agentarea/open", session }, "*");
})()`;

/**
 * Markup put into the page's text (a task's title, a customer's name) must
 * not run: the page reads data as the viewer, so such markup would too.
 */
const NO_INLINE_HANDLERS = `<meta http-equiv="Content-Security-Policy" content="script-src-attr 'none'">`;

/**
 * `html` with the API in place before any script of its own runs, and the
 * viewer's theme as `data-theme` on its root. `css` goes before the page's own,
 * which may override it.
 */
export function withPageApi(
  html: string,
  theme?: "light" | "dark",
  css?: string
): string {
  const themed = theme
    ? `document.documentElement.dataset.theme="${theme}";`
    : "";
  const added = `${NO_INLINE_HANDLERS}${css ? `<style>${css}</style>` : ""}<script>${themed}${PAGE_API}</script>`;
  const at =
    afterTag(html, /<head(?=[\s>])/i) ??
    afterTag(html, /<html(?=[\s>])/i) ??
    afterTag(html, /<!doctype(?=[\s>])/i) ??
    0;
  return html.slice(0, at) + added + html.slice(at);
}

/**
 * Where the first tag `start` finds ends. The end is looked for once, apart
 * from the start: one pattern for both takes minutes on a page made to be slow.
 */
function afterTag(html: string, start: RegExp): number | null {
  const found = start.exec(html);
  if (!found) return null;
  const end = html.indexOf(">", found.index);
  return end < 0 ? null : end + 1;
}

/** The script alone, for its test. */
export const pageApiSource = PAGE_API;

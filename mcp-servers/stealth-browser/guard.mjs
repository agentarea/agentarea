// What the agent may not do with the browser: read the container's files, where
// the kept logins are, or take the logins out. A page can talk an agent into
// either, so this does not depend on what the agent was told.

/** camoufox-mcp's tools that read or write files the agent names, or its settings. */
export const CLOSED_TOOLS = new Set([
	'get_config_paths',
	'init_user_config',
	'inject_context',
	'list_context_files',
	'reload_settings',
	'save_session',
]);

/** Tools after which another page may be in front of the agent. */
const MOVES = new Set(['click', 'navigate_page', 'new_page', 'press_key', 'select_page', 'wait_for_navigation']);

const OPENS = new Set(['http:', 'https:', 'data:', 'about:']);
const SHOWS = new Set([...OPENS, 'blob:']);
const SIGN_IN = /(^|[/._-])(log-?in|sign-?in|accounts|sso)([/._-]|$)/i;
const LOOK_TIMEOUT_MS = 2000;

function protocolOf(address) {
	try {
		return new URL(address).protocol;
	} catch {
		return undefined;
	}
}

/** Why a call is refused; undefined when it is not. */
export function refusal(name, args = {}) {
	if (CLOSED_TOOLS.has(name)) {
		return `${name} is not available here`;
	}

	if (args.contextPath !== undefined) {
		return 'A session here cannot start from a file';
	}

	if ((name === 'navigate_page' || name === 'new_page') && args.url && !OPENS.has(protocolOf(args.url))) {
		return `Only web addresses open here, not ${args.url}`;
	}
}

/** The agent's tools as they are offered: without the closed ones and the file argument. */
export function offered(tools) {
	return tools.filter(tool => !CLOSED_TOOLS.has(tool.name)).map(tool => {
		if (!tool.inputSchema?.properties?.contextPath) {
			return tool;
		}

		const {contextPath, ...properties} = tool.inputSchema.properties;
		return {...tool, inputSchema: {...tool.inputSchema, properties}};
	});
}

/** Closes pages that show what is not the web, however they got there. */
export async function closeForeignPages(manager) {
	const foreign = [...manager.state.pages.values()].filter(page => {
		const address = page.url();
		return address && !SHOWS.has(protocolOf(address));
	});
	await Promise.all(foreign.map(page => page.close()));
	return foreign.length > 0;
}

/** Whether a page asks to sign in: by its address or a password field in sight. */
export async function asksToSignIn(page) {
	const {hostname, pathname} = new URL(page.url());
	if (SIGN_IN.test(hostname) || SIGN_IN.test(pathname)) {
		return true;
	}

	let timer;
	const late = new Promise(resolve => {
		timer = setTimeout(() => resolve(false), LOOK_TIMEOUT_MS);
	});
	// A page that navigates away while it is looked at asks for nothing yet.
	const looked = page.locator('input[type=password]:visible').count().then(n => n > 0, () => false);
	return Promise.race([looked, late]).finally(() => clearTimeout(timer));
}

/**
 * Tells the agent, once per site, what to do at a sign-in page: a saved login
 * ends, and only a person can make a new one.
 */
export function signInNotes(manager) {
	const told = new Set();
	return async name => {
		const page = MOVES.has(name) && manager.isInitialized() && manager.getActivePage();
		if (!page || !/^https?:/.test(page.url())) {
			return;
		}

		const {host} = new URL(page.url());
		if (told.has(host) || !(await asksToSignIn(page))) {
			return;
		}

		told.add(host);
		return `This page of ${host} asks to sign in: there is no saved login for it, or it has expired. `
			+ 'If the task needs the account, do not guess or ask for a password. Ask the person with request_user_input '
			+ `to open the browser with the Browser button of this task, sign in at ${page.url().split(/[?#]/)[0]}, press Keep login and answer you; `
			+ 'then load the page again and go on. If you cannot ask, finish and say that this sign-in is needed.';
	};
}

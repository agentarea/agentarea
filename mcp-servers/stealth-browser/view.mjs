import {closeForeignPages, offered, refusal, signInNotes} from './guard.mjs';

// browser_view: the browser as a person sees and drives it beside the agent's
// task. One call acts on the active page, when it carries an action, and
// answers with a picture of it. It is for the task's page, not for the model.
export const VIEW_TOOL = {
	name: 'browser_view',
	description: 'A picture of the active page, after an optional click, input or navigation by a person',
	inputSchema: {
		type: 'object',
		properties: {
			action: {
				type: 'object',
				properties: {
					type: {type: 'string', enum: ['click', 'scroll', 'text', 'key', 'open', 'new', 'close', 'back', 'forward', 'reload', 'select', 'keep']},
					x: {type: 'number', description: 'Pixels from the left of the picture'},
					y: {type: 'number', description: 'Pixels from the top of the picture'},
					dy: {type: 'number', description: 'Pixels to scroll down'},
					text: {type: 'string'},
					key: {type: 'string', description: 'A Playwright key, such as Enter or Control+A'},
					url: {type: 'string'},
					pageId: {type: 'string'},
				},
				required: ['type'],
			},
		},
	},
	_meta: {ui: {visibility: ['app']}},
};

const SETTLE_MS = 150;
const SHOT_TIMEOUT_MS = 10_000;
const OPEN_TIMEOUT_MS = 30_000;

/** The address a person typed: https unless it says otherwise, web only. */
export function webAddress(typed) {
	const url = new URL(/^[a-z][a-z\d+.-]*:\/\//i.test(typed) ? typed : `https://${typed}`);
	if (url.protocol !== 'https:' && url.protocol !== 'http:') {
		throw new Error(`Only web addresses open here, not ${url.protocol}`);
	}

	return url.href;
}

async function act(manager, page, action) {
	const load = {timeout: OPEN_TIMEOUT_MS, waitUntil: 'commit'};
	switch (action.type) {
		case 'click': {
			return page.mouse.click(action.x, action.y);
		}

		case 'scroll': {
			await page.mouse.move(action.x, action.y);
			return page.mouse.wheel(0, action.dy);
		}

		case 'text': {
			return page.keyboard.type(action.text);
		}

		case 'key': {
			return page.keyboard.press(action.key);
		}

		case 'open': {
			return page.goto(webAddress(action.url), load);
		}

		case 'close': {
			return manager.closePage(action.pageId);
		}

		case 'back': {
			return page.goBack(load);
		}

		case 'forward': {
			return page.goForward(load);
		}

		case 'reload': {
			return page.reload(load);
		}

		case 'select': {
			return manager.setActivePage(action.pageId);
		}

		default: {
			throw new Error(`Unknown action: ${action.type}`);
		}
	}
}

/**
 * Runs browser_view. Only the action `new` opens a browser that is not open;
 * otherwise, without a page it says so. newPage opens an empty active page,
 * save writes the session to its file.
 */
export async function view(manager, {action} = {}, {newPage, save} = {}) {
	const state = {open: false, pages: []};
	const content = [];
	const opened = () => manager.isInitialized() && manager.getActivePage();
	if (action?.type === 'new') {
		// Checked first: a refused address leaves no empty page behind.
		action = {type: 'open', url: webAddress(action.url)};
		await newPage();
	}

	if (opened()) {
		if (action) {
			try {
				if (action.type === 'keep') {
					state.kept = await save();
				} else {
					await act(manager, manager.getActivePage(), action);
				}
			} catch (error) {
				// The picture still shows where the page is.
				state.error = String(error?.message ?? error).split('\n')[0];
			}

			await new Promise(resolve => {
				setTimeout(resolve, SETTLE_MS);
			});
		}

		// A click may have closed the page.
		const page = manager.getActivePage();
		if (page) {
			const picture = await page.screenshot({type: 'jpeg', quality: 60, scale: 'css', timeout: SHOT_TIMEOUT_MS});
			content.push({type: 'image', data: picture.toString('base64'), mimeType: 'image/jpeg'});
			state.open = true;
			state.url = page.url();
			state.pages = await manager.listPages();
		}
	}

	content.push({type: 'text', text: JSON.stringify(state)});
	return {content};
}

/**
 * Makes every server built after it offer browser_view beside its own tools,
 * and keeps the agent's calls within guard.mjs.
 */
export function offerView(Server, {ListToolsRequestSchema, CallToolRequestSchema}, manager, save) {
	const own = Server.prototype.setRequestHandler;
	const signInNote = signInNotes(manager);
	const failed = message => ({isError: true, content: [{type: 'text', text: message}]});
	Server.prototype.setRequestHandler = function (schema, handler) {
		let served = handler;
		if (schema === ListToolsRequestSchema) {
			served = async (...args) => {
				const listed = await handler(...args);
				return {...listed, tools: [...offered(listed.tools), VIEW_TOOL]};
			};
		} else if (schema === CallToolRequestSchema) {
			served = async (request, ...rest) => {
				const {name} = request.params;
				if (name !== VIEW_TOOL.name) {
					const refused = refusal(name, request.params.arguments);
					if (refused) {
						return failed(refused);
					}

					const answer = await handler(request, ...rest);
					if (await closeForeignPages(manager)) {
						return failed('Only web pages open here; the page was closed');
					}

					const note = await signInNote(name);
					return note ? {...answer, content: [...answer.content, {type: 'text', text: note}]} : answer;
				}

				try {
					// The server's own tool starts the browser when it is not running.
					const newPage = async () => {
						const made = await handler({...request, params: {name: 'new_page', arguments: {}}}, ...rest);
						if (made.isError) {
							throw new Error(made.content?.[0]?.text ?? 'The browser did not start');
						}
					};

					return await view(manager, request.params.arguments, {newPage, save});
				} catch (error) {
					return failed(String(error?.message ?? error));
				}
			};
		}

		return own.call(this, schema, served);
	};
}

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
					type: {type: 'string', enum: ['click', 'scroll', 'text', 'key', 'open', 'back', 'forward', 'reload', 'select']},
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

/** Runs browser_view. It opens no browser of its own: without a page it says so. */
export async function view(manager, {action} = {}) {
	const state = {open: false, pages: []};
	const content = [];
	if (manager.isInitialized() && manager.getActivePage()) {
		if (action) {
			try {
				await act(manager, manager.getActivePage(), action);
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

/** Makes every server built after it offer browser_view beside its own tools. */
export function offerView(Server, {ListToolsRequestSchema, CallToolRequestSchema}, manager) {
	const own = Server.prototype.setRequestHandler;
	Server.prototype.setRequestHandler = function (schema, handler) {
		let served = handler;
		if (schema === ListToolsRequestSchema) {
			served = async (...args) => {
				const listed = await handler(...args);
				return {...listed, tools: [...listed.tools, VIEW_TOOL]};
			};
		} else if (schema === CallToolRequestSchema) {
			served = async (request, ...rest) => {
				if (request.params.name !== VIEW_TOOL.name) {
					return handler(request, ...rest);
				}

				try {
					return await view(manager, request.params.arguments);
				} catch (error) {
					return {isError: true, content: [{type: 'text', text: String(error?.message ?? error)}]};
				}
			};
		}

		return own.call(this, schema, served);
	};
}

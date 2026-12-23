import assert from 'node:assert/strict';
import {test} from 'node:test';
import {offerView, view, webAddress} from './view.mjs';

function fakeManager({opened = true} = {}) {
	const did = [];
	const page = {
		mouse: {
			click: async (x, y) => did.push(['click', x, y]),
			move: async () => {},
			wheel: async (dx, dy) => did.push(['wheel', dx, dy]),
		},
		keyboard: {
			type: async text => did.push(['type', text]),
			async press(key) {
				if (key === 'Nope') {
					throw new Error('Unknown key: "Nope"');
				}

				did.push(['press', key]);
			},
		},
		goto: async url => did.push(['goto', url]),
		screenshot: async () => Buffer.from('picture'),
		url: () => 'https://example.com/',
		locator: () => ({count: async () => 0}),
	};
	return {
		did,
		state: {pages: new Map(opened ? [['p1', page]] : [])},
		isInitialized: () => opened,
		getActivePage: () => (opened ? page : undefined),
		listPages: async () => [{pageId: 'p1', title: 'Example', url: page.url(), isActive: true}],
	};
}

const stateOf = result => JSON.parse(result.content.at(-1).text);

test('a view acts on the page and answers with its picture', async () => {
	const manager = fakeManager();
	const result = await view(manager, {action: {type: 'click', x: 10, y: 20}});
	assert.deepEqual(manager.did, [['click', 10, 20]]);
	assert.equal(result.content[0].type, 'image');
	assert.equal(Buffer.from(result.content[0].data, 'base64').toString(), 'picture');
	assert.equal(stateOf(result).url, 'https://example.com/');
});

test('an action that fails still shows the page', async () => {
	const result = await view(fakeManager(), {action: {type: 'key', key: 'Nope'}});
	assert.equal(result.content[0].type, 'image');
	assert.match(stateOf(result).error, /Unknown key/);
});

test('a view opens no browser', async () => {
	const result = await view(fakeManager({opened: false}), {action: {type: 'open', url: 'example.com'}});
	assert.equal(result.content.length, 1);
	assert.equal(stateOf(result).open, false);
});

test('a new page starts the browser and opens the address in it', async () => {
	const manager = fakeManager({opened: false});
	const live = fakeManager();
	const newPage = async () => Object.assign(manager, live);
	const result = await view(manager, {action: {type: 'new', url: 'example.com'}}, {newPage});
	assert.deepEqual(live.did, [['goto', 'https://example.com/']]);
	assert.equal(stateOf(result).open, true);
	await assert.rejects(view(manager, {action: {type: 'new', url: 'file:///etc/passwd'}}, {
		newPage: () => assert.fail('a refused address opened a page'),
	}));
});

test('keep writes the session and says whether it did', async () => {
	const result = await view(fakeManager(), {action: {type: 'keep'}}, {save: async () => true});
	assert.equal(stateOf(result).kept, true);
	const failed = await view(fakeManager(), {action: {type: 'keep'}}, {
		async save() {
			throw new Error('reading the session timed out');
		},
	});
	assert.match(stateOf(failed).error, /timed out/);
	assert.equal(stateOf(failed).kept, undefined);
});

test('only web addresses open', () => {
	assert.equal(webAddress('example.com/a'), 'https://example.com/a');
	assert.equal(webAddress('http://example.com'), 'http://example.com/');
	assert.throws(() => webAddress('file:///state/launch.json'));
	assert.throws(() => webAddress('javascript://alert(1)'));
});

test('the server lists and serves the view beside its own tools', async () => {
	class Server {
		handlers = new Map();
		setRequestHandler(schema, handler) {
			this.handlers.set(schema, handler);
		}
	}

	const schemas = {ListToolsRequestSchema: {}, CallToolRequestSchema: {}};
	offerView(Server, schemas, fakeManager());
	const server = new Server();
	server.setRequestHandler(schemas.ListToolsRequestSchema, async () => ({tools: [{name: 'click'}]}));
	server.setRequestHandler(schemas.CallToolRequestSchema, async request => ({own: request.params.name, content: []}));
	const {tools} = await server.handlers.get(schemas.ListToolsRequestSchema)();
	assert.deepEqual(tools.map(tool => tool.name), ['click', 'browser_view']);
	const call = name => server.handlers.get(schemas.CallToolRequestSchema)({params: {name}});
	assert.deepEqual(await call('click'), {own: 'click', content: []});
	const shown = await call('browser_view');
	assert.equal(shown.content[0].type, 'image');
});

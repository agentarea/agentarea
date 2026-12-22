import assert from 'node:assert/strict';
import {test} from 'node:test';
import {closeForeignPages, offered, refusal, signInNotes} from './guard.mjs';

test('the agent opens the web and no files', () => {
	for (const url of ['https://example.com', 'http://example.com', 'data:text/html,hi', 'about:blank']) {
		assert.equal(refusal('new_page', {url}), undefined);
	}

	for (const url of ['file:///state/launch.json', ' FILE:///state', 'view-source:file:///state', 'jar:file:///a!/b', 'resource://x', '/state/launch.json']) {
		assert.match(refusal('navigate_page', {url}), /Only web addresses/);
		assert.match(refusal('new_page', {url}), /Only web addresses/);
	}

	assert.equal(refusal('navigate_page', {type: 'back'}), undefined);
	assert.equal(refusal('new_page'), undefined);
});

test('no tool takes a login out or a file in', () => {
	assert.ok(refusal('save_session', {sessionId: 's', outputPath: '/tmp/a'}));
	assert.ok(refusal('reload_settings', {configPath: '/state/launch.json'}));
	assert.ok(refusal('create_session', {contextPath: '/state/launch.json'}));
	assert.equal(refusal('create_session', {name: 'a'}), undefined);
	const tools = offered([
		{name: 'save_session'},
		{name: 'click'},
		{name: 'create_session', inputSchema: {type: 'object', properties: {name: {}, contextPath: {}}}},
	]);
	assert.deepEqual(tools, [
		{name: 'click'},
		{name: 'create_session', inputSchema: {type: 'object', properties: {name: {}}}},
	]);
});

test('a page that got to a file is closed', async () => {
	const closed = [];
	const page = url => ({url: () => url, close: async () => closed.push(url)});
	const pages = new Map([['a', page('https://example.com/')], ['b', page('file:///state/launch.json')]]);
	assert.equal(await closeForeignPages({state: {pages}}), true);
	assert.deepEqual(closed, ['file:///state/launch.json']);
	pages.delete('b');
	assert.equal(await closeForeignPages({state: {pages}}), false);
});

test('a sign-in page is pointed out once per site', async () => {
	let url = 'https://shop.example/cart';
	let fields = 0;
	const page = {url: () => url, locator: () => ({count: async () => fields})};
	const note = signInNotes({isInitialized: () => true, getActivePage: () => page});
	assert.equal(await note('navigate_page'), undefined);
	fields = 1;
	assert.equal(await note('take_snapshot'), undefined);
	assert.match(await note('click'), /request_user_input/);
	assert.equal(await note('click'), undefined);
	fields = 0;
	url = 'https://accounts.google.example/v3?token=secret';
	const told = await note('navigate_page');
	assert.match(told, /asks to sign in/);
	assert.doesNotMatch(told, /secret/);
	url = 'https://blog.example/designing';
	assert.equal(await note('navigate_page'), undefined);
});

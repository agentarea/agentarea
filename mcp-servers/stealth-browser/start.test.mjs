import assert from 'node:assert/strict';
import {existsSync, mkdtempSync, readFileSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import path from 'node:path';
import {test} from 'node:test';
import {keepSession} from './start.mjs';

function fakeManager({refuses = false} = {}) {
	const sessions = new Map();
	const contexts = [];
	return {
		contexts,
		stopped: false,
		state: {
			browser: {
				async newContext(options) {
					if (refuses && options?.storageState) {
						throw new Error('invalid cookie');
					}

					contexts.push(options);
					const name = String(contexts.length);
					return {storageState: async () => ({cookies: [{name}], origins: []})};
				},
			},
		},
		getSession: id => sessions.get(id),
		async createSession() {
			const context = await this.state.browser.newContext();
			const id = `s${sessions.size + 1}`;
			sessions.set(id, context);
			return id;
		},
		async shutdown() {
			this.stopped = true;
		},
	};
}

const place = () => path.join(mkdtempSync(path.join(tmpdir(), 'state-')), 'launch.json');

test('the default session starts from the kept file and is written back', async () => {
	const file = place();
	writeFileSync(file, '{"cookies":[],"origins":[]}');
	const manager = fakeManager();
	const save = keepSession(manager, file);
	await manager.createSession({name: 'default'});
	assert.equal(manager.contexts[0].storageState, file);
	assert.equal(await save(), true);
	assert.equal(JSON.parse(readFileSync(file, 'utf8')).cookies[0].name, '1');
});

test('a first run has no file to start from', async () => {
	const manager = fakeManager();
	keepSession(manager, place());
	await manager.createSession({name: 'default'});
	assert.equal(manager.contexts[0], undefined);
});

test('a session the agent opens for itself is not kept', async () => {
	const file = place();
	const manager = fakeManager();
	const save = keepSession(manager, file);
	await manager.createSession({name: 'other'});
	assert.equal(await save(), false);
	assert.equal(existsSync(file), false);
});

test('a file the browser refuses is moved aside and the session opens clean', async () => {
	const file = place();
	writeFileSync(file, 'not a session');
	const manager = fakeManager({refuses: true});
	keepSession(manager, file);
	await manager.createSession({name: 'default'});
	assert.equal(manager.contexts[0], undefined);
	assert.equal(existsSync(file), false);
	assert.equal(readFileSync(`${file}.bad`, 'utf8'), 'not a session');
});

test('two first calls open one default session', async () => {
	const manager = fakeManager();
	keepSession(manager, place());
	const ids = await Promise.all([manager.createSession({name: 'default'}), manager.createSession({name: 'default'})]);
	assert.equal(ids[0], ids[1]);
	assert.equal(manager.contexts.length, 1);
});

test('the session is written when the server stops', async () => {
	const file = place();
	const manager = fakeManager();
	keepSession(manager, file);
	await manager.createSession({name: 'default'});
	await manager.shutdown();
	assert.equal(existsSync(file), true);
	assert.equal(manager.stopped, true);
});

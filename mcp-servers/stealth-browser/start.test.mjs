import assert from 'node:assert/strict';
import {existsSync, mkdtempSync, readFileSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import path from 'node:path';
import {test} from 'node:test';
import {keepSession} from './start.mjs';

function fakeManager() {
	const sessions = new Map();
	const opened = [];
	return {
		opened,
		getSession: id => sessions.get(id),
		async createSession(options) {
			const id = String(opened.push(options));
			sessions.set(id, {storageState: async () => ({cookies: [{name: id}], origins: []})});
			return id;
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
	assert.equal(manager.opened[0].contextPath, file);
	assert.equal(await save(), true);
	assert.equal(JSON.parse(readFileSync(file, 'utf8')).cookies[0].name, '1');
});

test('a first run has no file to start from', async () => {
	const manager = fakeManager();
	keepSession(manager, place());
	await manager.createSession({name: 'default'});
	assert.equal(manager.opened[0].contextPath, undefined);
});

test('a session the agent opens for itself is not kept', async () => {
	const file = place();
	const manager = fakeManager();
	const save = keepSession(manager, file);
	await manager.createSession({name: 'other'});
	assert.equal(await save(), false);
	assert.equal(existsSync(file), false);
});

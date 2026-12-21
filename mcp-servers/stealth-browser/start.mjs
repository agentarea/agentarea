// Runs camoufox-mcp with a default session that outlives the container: it
// starts from launch.json in the state directory (Playwright's storageState:
// cookies and localStorage) and is written back there while the server runs.
import {existsSync, renameSync, writeFileSync} from 'node:fs';
import path from 'node:path';
import {pathToFileURL} from 'node:url';

const SAVE_EVERY_MS = 30_000;

/** Makes manager's default session start from file, and returns its saver. */
export function keepSession(manager, file) {
	const createSession = manager.createSession.bind(manager);
	let kept;
	manager.createSession = async options => {
		// The session the server opens by itself is the one kept.
		if (options?.name !== 'default' || options.contextPath) {
			return createSession(options);
		}

		const id = await createSession(
			existsSync(file) ? {...options, contextPath: file} : options,
		);
		kept = id;
		return id;
	};

	return async () => {
		const context = kept && manager.getSession(kept);
		if (!context) {
			return false;
		}

		const state = await context.storageState();
		// A container stopped mid-write must not leave half a file.
		writeFileSync(`${file}.tmp`, JSON.stringify(state, null, 2), {mode: 0o600});
		renameSync(`${file}.tmp`, file);
		return true;
	};
}

async function main(dist, dir) {
	const {browserManager} = await import(
		pathToFileURL(path.join(dist, 'browser/manager.js')).href
	);
	const save = keepSession(browserManager, path.join(dir, 'launch.json'));
	let saving = false;
	setInterval(async () => {
		if (saving) {
			return;
		}

		saving = true;
		try {
			await save();
		} catch (error) {
			console.error('stealth-browser: the session was not saved:', error);
		} finally {
			saving = false;
		}
	}, SAVE_EVERY_MS).unref();
	await import(pathToFileURL(path.join(dist, 'index.js')).href);
}

if (process.argv[2]) {
	await main(process.argv[2], process.env.STATE_DIR ?? '/state');
}

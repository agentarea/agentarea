// Runs camoufox-mcp with a default session that outlives the container: it
// starts from launch.json in the state directory (Playwright's storageState:
// cookies and localStorage) and is written back there while the server runs
// and when it stops.
import {existsSync, renameSync, writeFileSync} from 'node:fs';
import path from 'node:path';
import {pathToFileURL} from 'node:url';
import {offerView} from './view.mjs';

const SAVE_EVERY_MS = 30_000;
const SAVE_TIMEOUT_MS = 5000;

/** Makes manager's default session start from file, and returns its saver. */
export function keepSession(manager, file) {
	const createSession = manager.createSession.bind(manager);
	let kept;
	let opening;

	// camoufox-mcp's own contextPath visits every saved site to restore it, and
	// one dead site fails the session; Playwright restores without the network.
	const openFrom = (options, storageState) => {
		const {browser} = manager.state;
		const own = browser.newContext;
		browser.newContext = extra =>
			own.call(browser, {...extra, storageState});
		try {
			// newContext is called before createSession first yields.
			return createSession(options);
		} finally {
			browser.newContext = own;
		}
	};

	const openDefault = async options => {
		if (!existsSync(file)) {
			return createSession(options);
		}

		try {
			return await openFrom(options, file);
		} catch (error) {
			// Only when a clean session opens is the file to blame.
			const id = await createSession(options);
			console.error(`stealth-browser: ${file} is not usable, moved aside:`, error);
			renameSync(file, `${file}.bad`);
			return id;
		}
	};

	manager.createSession = async options => {
		// The session the server opens by itself is the one kept.
		if (options?.name !== 'default' || options.contextPath) {
			return createSession(options);
		}

		opening ??= openDefault(options).finally(() => {
			opening = undefined;
		});
		kept = await opening;
		return kept;
	};

	const save = async () => {
		const context = kept && manager.getSession(kept);
		if (!context) {
			return false;
		}

		let timer;
		const late = new Promise((_, reject) => {
			timer = setTimeout(
				() => reject(new Error('reading the session timed out')),
				SAVE_TIMEOUT_MS,
			);
		});
		const state = await Promise.race([context.storageState(), late]).finally(
			() => clearTimeout(timer),
		);
		// A container killed mid-write must not leave half a file.
		writeFileSync(`${file}.tmp`, JSON.stringify(state, null, 2), {mode: 0o600});
		renameSync(`${file}.tmp`, file);
		return true;
	};

	const shutdown = manager.shutdown.bind(manager);
	manager.shutdown = async () => {
		await save().catch(error => {
			console.error('stealth-browser: the session was not saved:', error);
		});
		return shutdown();
	};

	return save;
}

async function main(dist, dir) {
	const {browserManager} = await import(
		pathToFileURL(path.join(dist, 'browser/manager.js')).href
	);
	// The copy camoufox-mcp imports: npm installs one for both.
	const {Server} = await import('@modelcontextprotocol/sdk/server/index.js');
	const schemas = await import('@modelcontextprotocol/sdk/types.js');
	const save = keepSession(browserManager, path.join(dir, 'launch.json'));
	offerView(Server, schemas, browserManager, save);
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

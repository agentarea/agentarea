import {execFile} from 'node:child_process';
import {promises as fs} from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {promisify} from 'node:util';
import {
	listConnectionsV1ConnectionsGet,
	pullConnectionFilesV1ConnectionsConnectionIdFilesGet,
	pushConnectionFilesV1ConnectionsConnectionIdFilesPut,
} from '@agentarea/api-client';

const run = promisify(execFile);

const USAGE = `Usage:
  agentarea mcp files push <connection> <dir>   replace the files an MCP server starts with
  agentarea mcp files pull <connection> <dir>   download the files of its last finished run
<connection> is a connection's name or id.`;

const PAGE = 100;

type Named = {id: string; name: string};

/** The connection `wanted` names by id or by an exact, unambiguous name. */
export function pickConnection(rows: Named[], wanted: string): Named {
	const byId = rows.find(row => row.id === wanted);
	if (byId) {
		return byId;
	}

	const named = rows.filter(row => row.name === wanted);
	if (named.length === 1) {
		return named[0]!;
	}

	throw new Error(
		named.length === 0
			? `No MCP connection is named "${wanted}".`
			: `Several MCP connections are named "${wanted}"; use an id: ${named
					.map(row => row.id)
					.join(', ')}`,
	);
}

function describe(error: unknown): string {
	const detail = (error as {detail?: unknown} | undefined)?.detail;
	return typeof detail === 'string' ? detail : JSON.stringify(error);
}

async function findConnection(wanted: string): Promise<Named> {
	const rows: Named[] = [];
	for (;;) {
		// eslint-disable-next-line no-await-in-loop
		const {data, error} = await listConnectionsV1ConnectionsGet({
			query: {kind: 'mcp', limit: PAGE, offset: rows.length},
		});
		if (error ?? !data) {
			throw new Error(`Listing connections failed: ${describe(error)}`);
		}

		rows.push(...data.items);
		if (data.items.length === 0 || rows.length >= data.total) {
			return pickConnection(rows, wanted);
		}
	}
}

async function push(target: Named, dir: string): Promise<void> {
	const scratch = await fs.mkdtemp(path.join(os.tmpdir(), 'agentarea-'));
	try {
		const archive = path.join(scratch, 'files.tar');
		// macOS tar would add its own ._ files.
		await run('tar', ['-cf', archive, '-C', dir, '.'], {
			env: {...process.env, COPYFILE_DISABLE: '1'},
		});
		const {error} = await pushConnectionFilesV1ConnectionsConnectionIdFilesPut({
			path: {connection_id: target.id},
			body: new Blob([await fs.readFile(archive)]),
		});
		if (error) {
			throw new Error(`Upload failed: ${describe(error)}`);
		}
	} finally {
		await fs.rm(scratch, {recursive: true, force: true});
	}
}

async function pull(target: Named, dir: string): Promise<boolean> {
	const {data, error, response} =
		await pullConnectionFilesV1ConnectionsConnectionIdFilesGet({
			path: {connection_id: target.id},
			parseAs: 'blob',
		});
	if (error) {
		throw new Error(`Download failed: ${describe(error)}`);
	}

	if (response?.status === 204 || !data) {
		return false;
	}

	await fs.mkdir(dir, {recursive: true});
	if ((await fs.readdir(dir)).length > 0) {
		throw new Error(`${dir} is not empty.`);
	}

	const scratch = await fs.mkdtemp(path.join(os.tmpdir(), 'agentarea-'));
	try {
		const archive = path.join(scratch, 'files.tar');
		// The files may hold logins.
		await fs.writeFile(
			archive,
			Buffer.from(await (data as Blob).arrayBuffer()),
			{
				mode: 0o600,
			},
		);
		await fs.chmod(dir, 0o700);
		await run('tar', ['-xf', archive, '-C', dir]);
	} finally {
		await fs.rm(scratch, {recursive: true, force: true});
	}

	return true;
}

/** `agentarea mcp files push|pull <connection> <dir>`. */
export async function runMcpFiles(args: string[]): Promise<number> {
	const [verb, wanted, rawDir] = args;
	if ((verb !== 'push' && verb !== 'pull') || !wanted || !rawDir) {
		console.error(USAGE);
		return 1;
	}

	const dir = path.resolve(rawDir);
	try {
		if (verb === 'push') {
			const stat = await fs.stat(dir).catch(() => undefined);
			if (!stat?.isDirectory()) {
				throw new Error(`Not a directory: ${dir}`);
			}
		}

		const target = await findConnection(wanted);
		if (verb === 'push') {
			await push(target, dir);
			console.log(`${target.name} starts with these files on its next call.`);
		} else if (await pull(target, dir)) {
			console.log(`Files of ${target.name} are in ${dir}`);
		} else {
			console.log(`${target.name} keeps no files yet.`);
		}

		return 0;
	} catch (error: unknown) {
		console.error((error as Error).message);
		return 1;
	}
}

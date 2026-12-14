import {promises as fs} from 'node:fs';
import path from 'node:path';
import {readAgentFolder} from '../services/agentFolder.js';
import {MANIFEST_FILE, folderFormat} from '../services/bundle.js';
import {convertBundleDocument, convertFolder} from '../services/convert.js';
import {
	ORG_FILE,
	isOrgManifest,
	mergeShared,
	parseOrg,
	selectShared,
	teamSharedFiles,
} from '../services/org.js';

/** The files to rewrite, by absolute path, for a bundle folder or an organization's teams. */
async function conversions(root: string): Promise<Map<string, string>> {
	const writes = new Map<string, string>();
	const manifest = await fs
		.readFile(path.join(root, ORG_FILE), 'utf8')
		.catch(() => undefined);
	if (manifest === undefined || !isOrgManifest(manifest)) {
		const folder = await readAgentFolder(root);
		if (!folderFormat(folder.files)) {
			throw new Error(`No ${MANIFEST_FILE} in ${root}.`);
		}

		const {files, changed} = convertFolder(folder.files);
		for (const file of changed) {
			writes.set(path.join(root, file), files[file]!);
		}

		return writes;
	}

	// An organization: each team folder with the shared files it includes;
	// a shared file is written once, at the org root.
	const org = parseOrg(manifest);
	const inTeam = (relative: string) =>
		org.teams.some(
			team => relative === team.path || relative.startsWith(`${team.path}/`),
		);
	const shared = selectShared(
		(await readAgentFolder(root, inTeam)).files,
		org.shared,
	);
	for (const team of org.teams) {
		const teamRoot = path.join(root, team.path);
		// eslint-disable-next-line no-await-in-loop
		const folder = await readAgentFolder(teamRoot);
		const teamManifest = folder.files[MANIFEST_FILE];
		if (teamManifest === undefined) {
			throw new Error(`Team ${team.name}: no ${MANIFEST_FILE} in ${teamRoot}.`);
		}

		const picked = teamSharedFiles(teamManifest, shared);
		const {files, changed} = convertFolder(mergeShared(folder.files, picked));
		for (const file of changed) {
			const target = path.join(file in picked ? root : teamRoot, file);
			const other = writes.get(target);
			if (other !== undefined && other !== files[file]) {
				throw new Error(
					`${path.relative(
						root,
						target,
					)} is shared by teams that convert it differently; give each team its own copy.`,
				);
			}

			writes.set(target, files[file]!);
		}
	}

	return writes;
}

/** A bundle file (an import link's or the catalog's form) to rewrite. */
async function fileConversion(file: string): Promise<Map<string, string>> {
	const text = await fs.readFile(file, 'utf8');
	const converted = convertBundleDocument(text, path.basename(file));
	return new Map(
		converted === undefined || converted === text ? [] : [[file, converted]],
	);
}

/**
 * `agentarea convert [path]` — rewrite a bundle v1 folder, or a v1 bundle
 * file, as v2 on disk.
 */
export async function runConvert(dir: string | undefined): Promise<number> {
	const root = path.resolve(dir ?? '.');
	const isFile =
		(await fs.stat(root).catch(() => undefined))?.isFile() ?? false;
	let writes: Map<string, string>;
	try {
		writes = isFile ? await fileConversion(root) : await conversions(root);
	} catch (error) {
		console.error((error as Error).message);
		return 1;
	}

	if (writes.size === 0) {
		console.log(`${root} is bundle v2 already; nothing to change.`);
		return 0;
	}

	for (const [target, text] of writes) {
		// eslint-disable-next-line no-await-in-loop
		await fs.writeFile(target, text);
		console.log(`converted ${target}`);
	}

	console.log(
		isFile
			? `\n${root} is bundle v2 now: review the diff, then import or publish it`
			: `\n${root} is bundle v2 now: review the diff, then run: agentarea deploy ${
					dir ?? '.'
			  }`,
	);
	return 0;
}

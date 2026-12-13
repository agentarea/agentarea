import {
	type Document,
	isMap,
	isScalar,
	isSeq,
	Pair,
	parseDocument,
	Scalar,
	YAMLMap,
	YAMLSeq,
} from 'yaml';
import {globRegExp} from './org.js';

/**
 * Bundle v1 to v2 (ADR-0071). v1 lists MCP servers under `mcp:` and API
 * connections under `openapi:`; v2 lists both under one `connections:`,
 * each connection with `kind: mcp` or `kind: openapi`. Agents and projects
 * name connections under `connections`, and a policy target names a
 * connection's tool `tool:conn:<key>:<tool>`. The server reads only v2.
 */

const ENTRY_FILE = 'agentarea.yaml';
const LEGACY_FILE = 'agent.yaml';
const KINDS = {mcp: 'mcp', openapi: 'openapi'} as const;
type Kind = keyof typeof KINDS;

export type FolderConversion = {
	/** Every file of the folder, the converted ones rewritten. */
	files: Record<string, string>;
	/** The paths whose text the conversion changed, sorted. */
	changed: string[];
};

type Section = {
	value: YAMLMap;
	include: string[];
	exclude: string[];
};

function fail(message: string): never {
	throw new Error(`Cannot convert to bundle v2: ${message}`);
}

function globsOf(node: unknown, where: string): string[] {
	if (node === undefined || node === null) {
		return [];
	}

	if (isScalar(node) && typeof node.value === 'string') {
		return [node.value];
	}

	if (isSeq(node)) {
		return node.items.map(item => {
			if (isScalar(item) && typeof item.value === 'string') {
				return item.value;
			}

			return fail(`${where} must be a glob or a list of globs`);
		});
	}

	return fail(`${where} must be a glob or a list of globs`);
}

function sectionOf(
	root: YAMLMap,
	name: string,
	where = name,
): Section | undefined {
	const value = root.get(name, true);
	if (value === undefined || value === null) {
		return undefined;
	}

	if (!isMap(value)) {
		return fail(`${ENTRY_FILE}: ${where} must be a mapping`);
	}

	return {
		value,
		include: globsOf(value.get('include', true), `${where}.include`),
		exclude: globsOf(value.get('exclude', true), `${where}.exclude`),
	};
}

/** The files a section's include selects, the way the server selects them. */
function selected(section: Section | undefined, files: string[]): string[] {
	if (!section || section.include.length === 0) {
		return [];
	}

	const include = section.include.map(glob => globRegExp(glob));
	const exclude = section.exclude.map(glob => globRegExp(glob));
	return files.filter(
		file =>
			file !== ENTRY_FILE &&
			include.some(pattern => pattern.test(file)) &&
			!exclude.some(pattern => pattern.test(file)),
	);
}

/** The section's objects declared inline, by key. */
function inlineObjects(
	section: Section | undefined,
): Array<Pair<Scalar, YAMLMap>> {
	if (!section) {
		return [];
	}

	return section.value.items.filter(
		(pair): pair is Pair<Scalar, YAMLMap> =>
			isScalar(pair.key) &&
			pair.key.value !== 'include' &&
			pair.key.value !== 'exclude' &&
			isMap(pair.value),
	);
}

function keyOf(pair: Pair): unknown {
	return isScalar(pair.key) ? pair.key.value : pair.key;
}

function pairOf(map: YAMLMap, key: string): Pair | undefined {
	return map.items.find(pair => keyOf(pair) === key);
}

/** Rename a pair's key in place, so the comments on it stay. */
function renameKey(pair: Pair, name: string): void {
	if (isScalar(pair.key)) {
		pair.key.value = name;
		return;
	}

	pair.key = new Scalar(name);
}

/** Put `kind` first on a connection, unless it already has one. */
function addKind(map: YAMLMap, kind: Kind): boolean {
	if (map.has('kind')) {
		return false;
	}

	const key = new Scalar('kind');
	// A comment above the first field stays at the top.
	const first = map.items[0]?.key;
	if (isScalar(first) && first.commentBefore) {
		key.commentBefore = first.commentBefore;
		first.commentBefore = undefined;
	}

	map.items.unshift(new Pair(key, new Scalar(KINDS[kind])));
	return true;
}

/**
 * v1 names an agent's MCP servers `mcp` and its API connections `openapi`, a
 * project's MCP servers `mcp`: they become one `connections` list, MCP
 * servers first.
 */
function mergeRefs(map: YAMLMap, fields: string[]): boolean {
	const pairs = fields
		.map(field => pairOf(map, field))
		.filter((pair): pair is Pair => pair !== undefined);
	if (pairs.length === 0) {
		return false;
	}

	if (map.has('connections')) {
		return fail(
			`'connections' is set beside ${fields.join(
				' and ',
			)}; keep one list of connections`,
		);
	}

	const [first, ...rest] = pairs;
	const items: unknown[] = [];
	for (const pair of pairs) {
		if (pair.value === null || pair.value === undefined) {
			continue;
		}

		if (!isSeq(pair.value)) {
			return fail(`${String(keyOf(pair))} must be a list of keys`);
		}

		items.push(...pair.value.items);
	}

	const list = isSeq(first!.value) ? first!.value : new YAMLSeq<unknown>();
	list.items = items;
	renameKey(first!, 'connections');
	first!.value = list;
	for (const pair of rest) {
		map.delete(keyOf(pair));
	}

	return true;
}

const V1_TARGET = /^tool:(?:mcp|openapi):/;

/** A policy's v1 tool:mcp:… or tool:openapi:… target becomes tool:conn:…. */
function convertTarget(map: YAMLMap): boolean {
	const target = map.get('target', true);
	if (!isScalar(target) || typeof target.value !== 'string') {
		return false;
	}

	if (!V1_TARGET.test(target.value)) {
		return false;
	}

	target.value = target.value.replace(V1_TARGET, 'tool:conn:');
	return true;
}

function render(doc: Document): string {
	return doc.toString({lineWidth: 0});
}

function parseYaml(file: string, text: string): Document {
	const doc = parseDocument(text);
	if (doc.errors.length > 0) {
		fail(`${file}: ${doc.errors[0]!.message}`);
	}

	return doc;
}

const FRONT_MATTER = /^---\r?\n(?:---|([\s\S]*?)\r?\n---)(\r?\n?[\s\S]*)$/;

/** Rewrite a YAML file, or a Markdown file's front matter, with `edit`. */
function rewrite(
	file: string,
	text: string,
	edit: (map: YAMLMap) => boolean,
): string | undefined {
	if (file.endsWith('.md')) {
		const match = FRONT_MATTER.exec(text);
		if (!match?.[1]) {
			return undefined;
		}

		const doc = parseYaml(file, match[1]);
		if (!isMap(doc.contents) || !edit(doc.contents)) {
			return undefined;
		}

		return `---\n${render(doc)}---${match[2]!}`;
	}

	const doc = parseYaml(file, text);
	if (!isMap(doc.contents) || !edit(doc.contents)) {
		return undefined;
	}

	return render(doc);
}

/** The key a connection file declares: its name. */
function fileKey(file: string, text: string): string | undefined {
	const doc = parseYaml(file, text);
	const name = isMap(doc.contents) ? doc.contents.get('name') : undefined;
	return typeof name === 'string' ? name : undefined;
}

/** The include and exclude globs of both v1 sections, as one section's. */
function mergedGlobs(
	sections: Array<Section | undefined>,
	field: 'include' | 'exclude',
	doc: Document,
): unknown {
	const globs = sections.flatMap(section => section?.[field] ?? []);
	if (globs.length === 0) {
		return undefined;
	}

	const present = sections.filter(section => section?.value.has(field));
	if (present.length === 1) {
		return present[0]!.value.get(field, true);
	}

	const seq = doc.createNode(globs) as YAMLSeq;
	seq.flow = true;
	return seq;
}

function convertBundle(files: Record<string, string>): FolderConversion {
	const entry = files[ENTRY_FILE]!;
	const doc = parseYaml(ENTRY_FILE, entry);
	const root = doc.contents;
	if (!isMap(root) || root.has('teams')) {
		return {files, changed: []};
	}

	const version = root.get('schema_version', true);
	if (!isScalar(version) || Number(version.value) !== 1) {
		return {files, changed: []};
	}

	const paths = Object.keys(files).sort();
	const out: Record<string, string> = {...files};
	const changed = new Set<string>();
	const put = (file: string, text: string | undefined) => {
		if (text !== undefined && text !== files[file]) {
			out[file] = text;
			changed.add(file);
		}
	};

	if (root.has('connections')) {
		fail(
			`${ENTRY_FILE}: schema_version 1 with a connections section; set schema_version: 2 if the folder is already v2`,
		);
	}

	// Connections: one section, each file and inline object with its kind.
	const v1: Record<Kind, Section | undefined> = {
		mcp: sectionOf(root, 'mcp'),
		openapi: sectionOf(root, 'openapi'),
	};
	const keys = new Map<string, Kind>();
	const claim = (key: string | undefined, kind: Kind, where: string) => {
		if (key === undefined) {
			return;
		}

		// Two of one kind under one key the server refuses as it did in v1.
		const other = keys.get(key);
		if (other !== undefined && other !== kind) {
			fail(
				`${where}: '${key}' is the key of an ${other} and an ${kind} connection; v2 connections share one set of keys, so rename one`,
			);
		}

		keys.set(key, kind);
	};

	const kindOf = new Map<string, Kind>();
	for (const kind of ['mcp', 'openapi'] as const) {
		for (const file of selected(v1[kind], paths)) {
			const other = kindOf.get(file);
			if (other !== undefined) {
				fail(`${file} is selected by both ${other} and ${kind}`);
			}

			kindOf.set(file, kind);
			claim(fileKey(file, files[file]!), kind, file);
		}

		for (const pair of inlineObjects(v1[kind])) {
			claim(String(pair.key.value), kind, `${ENTRY_FILE}: ${kind}`);
			addKind(pair.value, kind);
		}
	}

	if (v1.mcp && v1.openapi) {
		// One include and exclude now select both kinds' files: they must
		// select what the two sections did.
		const merged: Section = {
			value: new YAMLMap(),
			include: [...v1.mcp.include, ...v1.openapi.include],
			exclude: [...v1.mcp.exclude, ...v1.openapi.exclude],
		};
		const now = selected(merged, paths);
		if (now.length !== kindOf.size || now.some(file => !kindOf.has(file))) {
			fail(
				`${ENTRY_FILE}: the mcp and openapi includes and excludes do not combine into one connections section that selects the same files; put each kind's files in its own folder`,
			);
		}
	}

	for (const [file, kind] of kindOf) {
		put(
			file,
			rewrite(file, files[file]!, map => addKind(map, kind)),
		);
	}

	const present = (['mcp', 'openapi'] as const).filter(kind => v1[kind]);
	if (present.length > 0) {
		const connections = new YAMLMap();
		connections.flow = present.every(kind => v1[kind]!.value.flow);
		const sections = present.map(kind => v1[kind]);
		for (const field of ['include', 'exclude'] as const) {
			const globs = mergedGlobs(sections, field, doc);
			if (globs !== undefined) {
				connections.set(field, globs);
			}
		}

		for (const kind of present) {
			for (const pair of inlineObjects(v1[kind])) {
				connections.items.push(pair);
			}
		}

		const first = pairOf(root, present[0]!)!;
		renameKey(first, 'connections');
		first.value = connections;
		for (const kind of present.slice(1)) {
			root.delete(kind);
		}
	}

	// Agents and projects: their connections in one list.
	const agents = sectionOf(root, 'agents');
	const projects = sectionOf(root, 'projects');
	for (const [section, fields] of [
		[agents, ['mcp', 'openapi']],
		[projects, ['mcp']],
	] as const) {
		for (const file of selected(section, paths)) {
			put(
				file,
				rewrite(file, out[file]!, map => mergeRefs(map, [...fields])),
			);
		}

		for (const pair of inlineObjects(section)) {
			mergeRefs(pair.value, [...fields]);
		}
	}

	// Policies: a connection's tool is tool:conn:<key>:<tool>.
	const workspace = root.get('workspace', true);
	const policySections = [
		sectionOf(root, 'policies'),
		isMap(workspace)
			? sectionOf(workspace, 'policies', 'workspace.policies')
			: undefined,
	];
	for (const section of policySections) {
		for (const file of selected(section, paths)) {
			put(file, rewrite(file, out[file]!, convertTarget));
		}

		for (const pair of inlineObjects(section)) {
			convertTarget(pair.value);
		}
	}

	version.value = 2;
	put(ENTRY_FILE, render(doc));
	return {files: out, changed: [...changed].sort()};
}

/** The deprecated one-agent layout: only its policies' targets change. */
function convertLegacy(files: Record<string, string>): FolderConversion {
	const out: Record<string, string> = {...files};
	const changed: string[] = [];
	for (const file of Object.keys(files).sort()) {
		if (!/^policies\/[^/]+\.ya?ml$/.test(file)) {
			continue;
		}

		const text = rewrite(file, files[file]!, convertTarget);
		if (text !== undefined && text !== files[file]) {
			out[file] = text;
			changed.push(file);
		}
	}

	return {files: out, changed};
}

/**
 * A bundle folder in v2. A v1 folder (schema_version: 1) is rewritten; a v2
 * folder comes back as it is. A folder the conversion cannot keep the same
 * throws, naming what to change by hand.
 */
export function convertFolder(files: Record<string, string>): FolderConversion {
	if (ENTRY_FILE in files) {
		return convertBundle(files);
	}

	if (LEGACY_FILE in files) {
		return convertLegacy(files);
	}

	return {files, changed: []};
}

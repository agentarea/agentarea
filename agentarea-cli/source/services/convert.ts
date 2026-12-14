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
import {isDeepStrictEqual} from 'node:util';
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
				`${where}: '${key}' is the key of an ${other} and an ${kind} connection; v2 connections share one set of keys, so rename one and give it renamed_from: ${key}, so a redeploy keeps what the old key created`,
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
 * A bundle file in v2: the one-document form an import link or the catalog
 * serves. v1 (schema_version 0.1.0) lists MCP servers under `mcps` and API
 * connections under `openapi`; v2 lists both under `connections`, each with
 * its kind, MCP servers first. An agent's `mcps` and `openapi` and a
 * project's `mcp` become their `connections`, and a policy target
 * tool:mcp:… or tool:openapi:… becomes tool:conn:…. Undefined when the text
 * is not a v1 bundle file.
 */
export function convertBundleDocument(
	text: string,
	file = 'bundle',
): string | undefined {
	const doc = parseYaml(file, text);
	const root = doc.contents;
	if (!isMap(root)) {
		return undefined;
	}

	const version = root.get('schema_version', true);
	if (!isScalar(version) || String(version.value) !== '0.1.0') {
		return undefined;
	}

	const lists = (['mcps', 'openapi'] as const).filter(
		field => root.get(field, true) !== undefined,
	);
	if (lists.length > 0 && root.has('connections')) {
		fail(
			`${file}: 'connections' is set beside ${lists.join(
				' and ',
			)}; keep one list of connections`,
		);
	}

	const items: unknown[] = [];
	const keys = new Map<string, Kind>();
	for (const field of lists) {
		const kind: Kind = field === 'mcps' ? 'mcp' : 'openapi';
		const list = root.get(field, true);
		if (list === null) {
			continue;
		}

		if (!isSeq(list)) {
			return fail(`${file}: ${field} must be a list`);
		}

		for (const item of list.items) {
			if (!isMap(item)) {
				return fail(`${file}: each of ${field} must be a mapping`);
			}

			const key = item.get('key');
			if (typeof key === 'string') {
				const other = keys.get(key);
				if (other !== undefined && other !== kind) {
					fail(
						`${file}: '${key}' is the key of an ${other} and an ${kind} connection; v2 connections share one set of keys, so rename one and give it renamed_from: ${key}, so a redeploy keeps what the old key created`,
					);
				}

				keys.set(key, kind);
			}

			addKind(item, kind);
			items.push(item);
		}
	}

	if (lists.length > 0) {
		const first = pairOf(root, lists[0]!)!;
		const list = isSeq(first.value) ? first.value : new YAMLSeq<unknown>();
		list.items = items;
		renameKey(first, 'connections');
		first.value = list;
		for (const field of lists.slice(1)) {
			root.delete(field);
		}
	}

	for (const [field, refs] of [
		['agents', ['mcps', 'openapi']],
		['projects', ['mcp']],
		['policies', []],
	] as const) {
		const list = root.get(field, true);
		if (!isSeq(list)) {
			continue;
		}

		for (const item of list.items) {
			if (!isMap(item)) {
				continue;
			}

			if (field === 'policies') {
				convertTarget(item);
			} else {
				mergeRefs(item, [...refs]);
			}
		}
	}

	version.value = '2';
	version.type = Scalar.QUOTE_DOUBLE;
	const converted = render(doc);
	// The rendering above reflows folded text and re-indents lists; the same
	// edits spliced into the original text keep the rest of the file as it
	// was, and are used when they read back as the same bundle.
	const spliced = spliceBundleFile(text);
	return spliced !== undefined &&
		isDeepStrictEqual(parseDocument(spliced).toJS(), doc.toJS())
		? spliced
		: converted;
}

type Edit = {start: number; end: number; text: string};

function applyEdits(text: string, edits: Edit[], base = 0): string {
	let out = text;
	for (const edit of [...edits].sort((a, b) => b.start - a.start)) {
		out =
			out.slice(0, edit.start - base) + edit.text + out.slice(edit.end - base);
	}

	return out;
}

function lineStart(text: string, at: number): number {
	return text.lastIndexOf('\n', at - 1) + 1;
}

function lineEnd(text: string, at: number): number {
	const end = text.indexOf('\n', at);
	return end === -1 ? text.length : end + 1;
}

function rangeOf(node: unknown): [number, number, number] | undefined {
	return (node as {range?: [number, number, number]} | undefined)?.range;
}

/** `kind` put before a connection's first field, in the item's own style. */
function kindEdit(text: string, item: YAMLMap, kind: Kind): Edit | undefined {
	const at = rangeOf(item.items[0]?.key)?.[0];
	if (at === undefined || item.has('kind')) {
		return undefined;
	}

	const indent = ' '.repeat(at - lineStart(text, at));
	return {
		start: at,
		end: at,
		text: item.flow ? `kind: ${kind}, ` : `kind: ${kind}\n${indent}`,
	};
}

/** The bundle file's v2 edits made in its own text, or undefined when they cannot be. */
function spliceBundleFile(text: string): string | undefined {
	const doc = parseDocument(text);
	const root = doc.contents;
	if (!isMap(root) || root.flow) {
		return undefined;
	}

	const edits: Edit[] = [];
	const version = root.get('schema_version', true);
	const versionRange = rangeOf(version);
	if (!versionRange) {
		return undefined;
	}

	edits.push({start: versionRange[0], end: versionRange[1], text: '"2"'});
	const removePair = (pair: Pair) => {
		const start = rangeOf(pair.key)?.[0];
		const end = rangeOf(pair.value)?.[1] ?? rangeOf(pair.key)?.[1];
		if (start === undefined || end === undefined) {
			return false;
		}

		edits.push({
			start: lineStart(text, start),
			end: lineEnd(text, end - 1),
			text: '',
		});
		return true;
	};

	// Connections: the mcps list renamed, the openapi items moved after it.
	const lists: Array<[Pair, Kind, YAMLSeq | undefined]> = [];
	for (const [field, kind] of [
		['mcps', 'mcp'],
		['openapi', 'openapi'],
	] as const) {
		const pair = pairOf(root, field);
		if (pair) {
			lists.push([pair, kind, isSeq(pair.value) ? pair.value : undefined]);
		}
	}

	const filled = lists.filter(([, , seq]) => seq && seq.items.length > 0);
	if (filled.some(([, , seq]) => seq!.flow) && filled.length > 1) {
		return undefined;
	}

	const [keep, ...move] = filled.length > 0 ? filled : lists.slice(0, 1);
	for (const [pair] of lists) {
		if (pair !== keep?.[0] && !move.some(([other]) => other === pair)) {
			if (!removePair(pair)) {
				return undefined;
			}
		}
	}

	if (keep) {
		const [pair, kind, seq] = keep;
		const key = rangeOf(pair.key);
		if (!key) {
			return undefined;
		}

		edits.push({start: key[0], end: key[1], text: 'connections'});
		for (const item of seq?.items ?? []) {
			const edit = isMap(item) ? kindEdit(text, item, kind) : undefined;
			if (edit) {
				edits.push(edit);
			}
		}

		const keepEnd = rangeOf(seq)?.[1];
		for (const [movedPair, movedKind, movedSeq] of move) {
			const range = rangeOf(movedSeq);
			if (keepEnd === undefined || !range || !seq) {
				return undefined;
			}

			const local = movedSeq!.items.flatMap(item => {
				const edit = isMap(item) ? kindEdit(text, item, movedKind) : undefined;
				return edit ? [edit] : [];
			});
			const from = lineStart(text, range[0]);
			const body = applyEdits(text.slice(from, range[1]), local, from).replace(
				/\s+$/,
				'',
			);
			const at = text.slice(0, keepEnd).replace(/\s+$/, '').length;
			edits.push({start: at, end: at, text: `\n${body}`});
			if (!removePair(movedPair)) {
				return undefined;
			}
		}
	}

	// An agent's or a project's references: one flow list in place of the first.
	for (const [field, refs] of [
		['agents', ['mcps', 'openapi']],
		['projects', ['mcp']],
	] as const) {
		const list = root.get(field, true);
		for (const item of isSeq(list) ? list.items : []) {
			if (!isMap(item)) {
				continue;
			}

			const pairs = refs
				.map(ref => pairOf(item, ref))
				.filter((pair): pair is Pair => pair !== undefined);
			if (pairs.length === 0) {
				continue;
			}

			if (item.flow && pairs.length > 1) {
				return undefined;
			}

			const names = pairs.flatMap(pair =>
				isSeq(pair.value)
					? pair.value.items.map(ref => String(isScalar(ref) ? ref.value : ref))
					: [],
			);
			const [first, ...rest] = pairs;
			const start = rangeOf(first!.key)?.[0];
			const end = rangeOf(first!.value)?.[1];
			if (start === undefined || end === undefined) {
				return undefined;
			}

			const value = `[${names.join(', ')}]`;
			edits.push({
				start,
				end:
					isSeq(first!.value) && !first!.value.flow
						? lineEnd(text, end - 1) - 1
						: end,
				text: `connections: ${value}`,
			});
			for (const pair of rest) {
				if (!removePair(pair)) {
					return undefined;
				}
			}
		}
	}

	// Policy targets, quoted as they were.
	const policies = root.get('policies', true);
	for (const item of isSeq(policies) ? policies.items : []) {
		const target = isMap(item) ? item.get('target', true) : undefined;
		const range = rangeOf(target);
		if (
			!range ||
			!isScalar(target) ||
			typeof target.value !== 'string' ||
			!V1_TARGET.test(target.value)
		) {
			continue;
		}

		edits.push({
			start: range[0],
			end: range[1],
			text: text
				.slice(range[0], range[1])
				.replace(/tool:(?:mcp|openapi):/, 'tool:conn:'),
		});
	}

	return applyEdits(text, edits);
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

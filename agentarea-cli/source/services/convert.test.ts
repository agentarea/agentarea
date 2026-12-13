import test from 'ava';
import {convertBundleDocument, convertFolder} from './convert.js';

const v1: Record<string, string> = {
	'agentarea.yaml': [
		'name: ops',
		'schema_version: 1',
		'agents: {include: ./agents/*.md}',
		'# Servers the agents call.',
		'mcp: {include: ./mcp/*.yaml}',
		'openapi:',
		'  include: ./openapi/*.yaml',
		'  pets:',
		'    base_url: https://pets.example.test',
		'    spec_url: https://pets.example.test/openapi.json',
		'policies: {include: ./policies/*.yaml}',
		'projects:',
		'  support: {agents: [lead], mcp: [github], skills: []}',
		'workspace:',
		'  policies:',
		'    no-deletes: {target: "tool:openapi:crm:delete_*", effect: deny}',
		'',
	].join('\n'),
	'agents/lead.md': [
		'---',
		'name: lead',
		'model: ${setup.model}',
		'mcp: [github]',
		'openapi: [crm, pets]',
		'---',
		'You lead.',
		'',
	].join('\n'),
	'mcp/github.yaml': [
		'# GitHub over the catalog',
		'name: github',
		'catalog: io.github/github',
		'',
	].join('\n'),
	'openapi/crm.yaml': [
		'name: crm',
		'base_url: https://crm.example.test',
		'spec_url: https://crm.example.test/openapi.json',
		'',
	].join('\n'),
	'policies/gate.yaml': [
		'name: gate',
		'subject: lead',
		"target: 'tool:mcp:github:create_issue'",
		'effect: approval',
		'',
	].join('\n'),
	'notes.md': 'mcp: [github]\n',
};

const v2: Record<string, string> = {
	'agentarea.yaml': [
		'name: ops',
		'schema_version: 2',
		'agents: { include: ./agents/*.md }',
		'# Servers the agents call.',
		'connections:',
		'  include: [ ./mcp/*.yaml, ./openapi/*.yaml ]',
		'  pets:',
		'    kind: openapi',
		'    base_url: https://pets.example.test',
		'    spec_url: https://pets.example.test/openapi.json',
		'policies: { include: ./policies/*.yaml }',
		'projects:',
		'  support: { agents: [ lead ], connections: [ github ], skills: [] }',
		'workspace:',
		'  policies:',
		'    no-deletes: { target: "tool:conn:crm:delete_*", effect: deny }',
		'',
	].join('\n'),
	'agents/lead.md': [
		'---',
		'name: lead',
		'model: ${setup.model}',
		'connections: [ github, crm, pets ]',
		'---',
		'You lead.',
		'',
	].join('\n'),
	'mcp/github.yaml': [
		'# GitHub over the catalog',
		'kind: mcp',
		'name: github',
		'catalog: io.github/github',
		'',
	].join('\n'),
	'openapi/crm.yaml': [
		'kind: openapi',
		'name: crm',
		'base_url: https://crm.example.test',
		'spec_url: https://crm.example.test/openapi.json',
		'',
	].join('\n'),
	'policies/gate.yaml': [
		'name: gate',
		'subject: lead',
		"target: 'tool:conn:github:create_issue'",
		'effect: approval',
		'',
	].join('\n'),
	'notes.md': 'mcp: [github]\n',
};

test('a v1 folder becomes v2: one connections section with kinds, connections on agents and projects, tool:conn: targets', t => {
	const {files, changed} = convertFolder(v1);
	for (const file of Object.keys(v2)) {
		t.is(files[file], v2[file], file);
	}

	t.deepEqual(changed, [
		'agentarea.yaml',
		'agents/lead.md',
		'mcp/github.yaml',
		'openapi/crm.yaml',
		'policies/gate.yaml',
	]);
});

test('a v2 folder comes back as it is', t => {
	const {files, changed} = convertFolder(v2);
	t.deepEqual(changed, []);
	t.deepEqual(files, v2);
	t.deepEqual(convertFolder(convertFolder(v1).files).changed, []);
});

test('one key for an MCP server and an API connection is refused', t => {
	t.throws(
		() =>
			convertFolder({
				...v1,
				'openapi/crm.yaml': 'name: github\nbase_url: https://x.test\n',
			}),
		{
			message:
				/'github' is the key of an mcp and an openapi connection; v2 connections share one set of keys/,
		},
	);
});

test('includes that cannot be one connections section are refused', t => {
	const entry = v1['agentarea.yaml']!.replace(
		'mcp: {include: ./mcp/*.yaml}',
		'mcp: {include: ./mcp/*.yaml, exclude: ./openapi/crm.yaml}',
	);
	t.throws(() => convertFolder({...v1, 'agentarea.yaml': entry}), {
		message: /do not combine into one connections section/,
	});
});

test('a section in its own folder keeps its include node', t => {
	const entry =
		'name: x\nschema_version: 1\nagents:\n  include: ./agents/*.md\nmcp:\n  include:\n    - ./mcp/*.yaml\n';
	const {files} = convertFolder({
		'agentarea.yaml': entry,
		'mcp/a.yaml': 'name: a\ncatalog: c\n',
	});
	t.is(
		files['agentarea.yaml'],
		'name: x\nschema_version: 2\nagents:\n  include: ./agents/*.md\nconnections:\n  include:\n    - ./mcp/*.yaml\n',
	);
	t.is(files['mcp/a.yaml'], 'kind: mcp\nname: a\ncatalog: c\n');
});

test('the one-agent layout has only its policy targets to change', t => {
	const legacy = {
		'agent.yaml': 'name: helper\n',
		'mcp/github.yaml': 'catalog: io.github/github\n',
		'policies/gate.yaml': 'target: tool:openapi:crm:list\neffect: deny\n',
	};
	const {files, changed} = convertFolder(legacy);
	t.deepEqual(changed, ['policies/gate.yaml']);
	t.is(
		files['policies/gate.yaml'],
		'target: tool:conn:crm:list\neffect: deny\n',
	);
	t.is(files['mcp/github.yaml'], legacy['mcp/github.yaml']);
});

test('an organization manifest is not a bundle', t => {
	const org = {
		'agentarea.yaml':
			'name: acme\nschema_version: 1\nteams: {a: {workspace: w}}\n',
	};
	t.deepEqual(convertFolder(org), {files: org, changed: []});
});

const v1File = [
	'# A team from the catalog.',
	'schema_version: 0.1.0',
	'name: shop',
	'mcps:',
	'  # The store.',
	'  - key: store',
	'    name: Store',
	'    catalog: io.example/store',
	'openapi:',
	'  - key: crm',
	'    name: CRM',
	'    spec_url: https://crm.example.test/openapi.json',
	'agents:',
	'  - key: seller',
	'    name: Seller',
	'    model: ${setup.model}',
	'    mcps: [store]',
	'    openapi: [crm]',
	'projects:',
	'  - key: launch',
	'    name: Launch',
	'    mcp: [store]',
	'policies:',
	'  - {key: no-deletes, subject: seller, target: "tool:openapi:crm:delete_*", effect: deny}',
	'  - {key: approve, subject: seller, target: "tool:mcp:store:refund", effect: approval}',
	'',
].join('\n');

test('a v1 bundle file becomes v2 with one connections list', t => {
	t.is(
		convertBundleDocument(v1File),
		[
			'# A team from the catalog.',
			'schema_version: "2"',
			'name: shop',
			'connections:',
			'  # The store.',
			'  - kind: mcp',
			'    key: store',
			'    name: Store',
			'    catalog: io.example/store',
			'  - kind: openapi',
			'    key: crm',
			'    name: CRM',
			'    spec_url: https://crm.example.test/openapi.json',
			'agents:',
			'  - key: seller',
			'    name: Seller',
			'    model: ${setup.model}',
			'    connections: [store, crm]',
			'projects:',
			'  - key: launch',
			'    name: Launch',
			'    connections: [store]',
			'policies:',
			'  - {key: no-deletes, subject: seller, target: "tool:conn:crm:delete_*", effect: deny}',
			'  - {key: approve, subject: seller, target: "tool:conn:store:refund", effect: approval}',
			'',
		].join('\n'),
	);
});

test('a v1 bundle file keeps its folded text and list indentation', t => {
	const text = [
		'schema_version: 0.1.0',
		'name: shop',
		'description: >-',
		'  A shop team that sells and',
		'  answers.',
		'openapi:',
		'- key: crm',
		'  spec_url: https://crm.example.test/openapi.json',
		'mcps:',
		'- key: store',
		'  catalog: io.example/store',
		'agents:',
		'- key: seller',
		'  mcps:',
		'  - store',
		'  openapi: [crm]',
		'  instruction: >-',
		'    Sell, and',
		'    answer.',
		'',
	].join('\n');
	t.is(
		convertBundleDocument(text),
		[
			'schema_version: "2"',
			'name: shop',
			'description: >-',
			'  A shop team that sells and',
			'  answers.',
			'connections:',
			'- kind: mcp',
			'  key: store',
			'  catalog: io.example/store',
			'- kind: openapi',
			'  key: crm',
			'  spec_url: https://crm.example.test/openapi.json',
			'agents:',
			'- key: seller',
			'  connections: [store, crm]',
			'  instruction: >-',
			'    Sell, and',
			'    answer.',
			'',
		].join('\n'),
	);
});

test('a v2 bundle file is left as it is', t => {
	const v2 = convertBundleDocument(v1File)!;
	t.is(convertBundleDocument(v2), undefined);
});

test('a v1 bundle file whose MCP server and API connection share a key is refused', t => {
	t.throws(
		() =>
			convertBundleDocument(
				v1File.replace('  - key: crm', '  - key: store'),
				'shop.yaml',
			),
		{
			message:
				/shop\.yaml: 'store' is the key of an mcp and an openapi connection.*renamed_from: store/,
		},
	);
});

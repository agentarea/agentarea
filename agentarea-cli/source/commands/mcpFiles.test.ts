import test from 'ava';
import {pickConnection} from './mcpFiles.js';

const rows = [
	{id: '1', name: 'browser'},
	{id: '2', name: 'mail'},
	{id: '3', name: 'mail'},
];

test('a connection is found by id or by its only name', t => {
	t.is(pickConnection(rows, '3').id, '3');
	t.is(pickConnection(rows, 'browser').id, '1');
});

test('a name several connections share, or none has, is refused', t => {
	t.throws(() => pickConnection(rows, 'mail'), {message: /2, 3/});
	t.throws(() => pickConnection(rows, 'other'), {message: /No MCP connection/});
});

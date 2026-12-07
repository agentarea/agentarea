import test from 'ava';
import {configManager} from '../utils/config.js';
import {tokenStorage} from '../utils/storage.js';
import {memoryTokenStorage} from '../utils/storage.fixture.js';
import {type AuthToken} from '../types/index.js';
import {apiClient} from './apiClient.js';
import {
	applyApiUrlFlag,
	explainingRejectedEnvToken,
	getApiBaseUrl,
	resolveToken,
	setRuntimeToken,
} from './apiRuntime.js';

const ISSUED_FOR_GOOD: AuthToken = {
	accessToken: 'TOKEN-ISSUED-FOR-GOOD',
	tokenType: 'Bearer',
	apiUrl: 'https://good.example',
	expiresAt: new Date(Date.now() + 60 * 60 * 1000),
};

function targetApi(url: string): void {
	// Env only: configManager.reinitialize reads, it never writes the saved config.
	process.env['AGENTAREA_API_URL'] = url;
	configManager.reinitialize();
}

test.beforeEach(async () => {
	const {storage} = memoryTokenStorage();
	await storage.saveToken(ISSUED_FOR_GOOD);
	tokenStorage.getTokenFor = async apiUrl => storage.getTokenFor(apiUrl);
	setRuntimeToken(undefined);
	apiClient.clearToken();
});

test.serial(
	'resolveToken does not hand the stored token to another host',
	async t => {
		targetApi('http://127.0.0.1:9');

		t.is(await resolveToken(), undefined);
	},
);

test.serial(
	'resolveToken sends the stored token to the host it was issued for',
	async t => {
		targetApi('https://good.example/');

		t.is(await resolveToken(), 'TOKEN-ISSUED-FOR-GOOD');
	},
);

test.serial(
	'an explicit --token is the caller’s choice and is not host-bound',
	async t => {
		targetApi('http://127.0.0.1:9');
		setRuntimeToken('EXPLICIT');

		t.is(await resolveToken(), 'EXPLICIT');
	},
);

test.serial(
	'getApiBaseUrl honours AGENTAREA_API_URL, and --api-url outranks it',
	t => {
		targetApi('https://env.example/');
		t.is(getApiBaseUrl(), 'https://env.example');

		applyApiUrlFlag(undefined);
		t.is(getApiBaseUrl(), 'https://env.example');

		applyApiUrlFlag('https://flag.example');
		t.is(getApiBaseUrl(), 'https://flag.example');
	},
);

function answering(status: number): typeof fetch {
	return async () => new Response('{}', {status});
}

async function stderrOf(run: () => Promise<unknown>): Promise<string> {
	const original = console.error;
	let written = '';
	console.error = (...parts: unknown[]) => {
		written += parts.join(' ');
	};

	try {
		await run();
	} finally {
		console.error = original;
	}

	return written;
}

test.serial(
	'a 401 on the AGENTAREA_TOKEN token says the variable, not the sign-in, was sent',
	async t => {
		targetApi('https://good.example');
		setRuntimeToken('FROM-ENV', 'env');
		const fetchImpl = explainingRejectedEnvToken(answering(401));

		const written = await stderrOf(async () => {
			await fetchImpl('https://good.example/v1/agents');
			await fetchImpl('https://good.example/v1/agents');
		});

		t.is(
			written,
			'https://good.example rejected the token in AGENTAREA_TOKEN, which the CLI sends instead of your sign-in. Unset AGENTAREA_TOKEN to use your saved sign-in for this host.',
		);
	},
);

test.serial(
	'with no saved sign-in the hint says to sign in after unsetting the variable',
	async t => {
		targetApi('http://127.0.0.1:9');
		setRuntimeToken('FROM-ENV', 'env');

		const written = await stderrOf(async () =>
			explainingRejectedEnvToken(answering(401))('http://127.0.0.1:9/v1'),
		);

		t.is(
			written,
			'http://127.0.0.1:9 rejected the token in AGENTAREA_TOKEN, which the CLI sends instead of your sign-in. Unset AGENTAREA_TOKEN and run `agentarea login --api-url=http://127.0.0.1:9`.',
		);
	},
);

test.serial('a 401 on a --token or a sign-in adds nothing', async t => {
	targetApi('https://good.example');

	setRuntimeToken('EXPLICIT');
	const onFlag = await stderrOf(async () =>
		explainingRejectedEnvToken(answering(401))('https://good.example/v1'),
	);
	setRuntimeToken('SIGNED-IN', 'sign-in');
	const onSignIn = await stderrOf(async () =>
		explainingRejectedEnvToken(answering(401))('https://good.example/v1'),
	);

	t.is(onFlag, '');
	t.is(onSignIn, '');
});

test.serial('an accepted AGENTAREA_TOKEN adds nothing', async t => {
	targetApi('https://good.example');
	setRuntimeToken('FROM-ENV', 'env');

	const written = await stderrOf(async () =>
		explainingRejectedEnvToken(answering(200))('https://good.example/v1'),
	);

	t.is(written, '');
});

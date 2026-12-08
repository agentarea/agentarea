import {configureApiClient} from '@agentarea/api-client';
import {configManager} from '../utils/config.js';
import {tokenStorage} from '../utils/storage.js';
import {apiClient} from './apiClient.js';
import {logger} from '../utils/logger.js';
import {ConfigError} from '../utils/error.js';
import {normalizeApiUrl} from '../utils/apiUrl.js';

/** Where the run's token came from: `--token`, AGENTAREA_TOKEN or the stored sign-in. */
export type TokenSource = 'flag' | 'env' | 'sign-in';

let overrideToken: string | undefined;
let overrideSource: TokenSource | undefined;
let overrideWorkspace: string | undefined;

export function setRuntimeToken(
	token: string | undefined,
	source: TokenSource = 'flag',
): void {
	overrideToken = token;
	overrideSource = token ? source : undefined;
}

async function hasSignInFor(host: string): Promise<boolean> {
	try {
		return Boolean(await tokenStorage.getTokenFor(host));
	} catch (error) {
		logger.warn('Could not read the stored token:', error);
		return false;
	}
}

/**
 * Wrap *fetchImpl* so the first 401 on a token taken from AGENTAREA_TOKEN says
 * so on stderr. The variable outranks the sign-in, so its rejection otherwise
 * reads as an expired sign-in that `agentarea login` does not fix.
 */
export function explainingRejectedEnvToken(
	fetchImpl: typeof globalThis.fetch,
): typeof globalThis.fetch {
	let explained = false;
	return async (input, init) => {
		const response = await fetchImpl(input, init);
		if (response.status === 401 && overrideSource === 'env' && !explained) {
			explained = true;
			const host = getApiBaseUrl();
			const next = (await hasSignInFor(host))
				? 'Unset AGENTAREA_TOKEN to use your saved sign-in for this host.'
				: `Unset AGENTAREA_TOKEN and run \`agentarea login --api-url=${host}\`.`;
			console.error(
				`${host} rejected the token in AGENTAREA_TOKEN, which the CLI sends instead of your sign-in. ${next}`,
			);
		}

		return response;
	};
}

export async function resolveToken(): Promise<string | undefined> {
	if (overrideToken) {
		return overrideToken;
	}

	const inMemory = apiClient.getToken()?.accessToken;
	if (inMemory) {
		return inMemory;
	}

	try {
		const stored = await tokenStorage.getTokenFor(getApiBaseUrl());
		return stored?.accessToken;
	} catch (error) {
		logger.warn('Could not read the stored token:', error);
		return undefined;
	}
}

export function setRuntimeWorkspace(slug: string | undefined): void {
	overrideWorkspace = slug;
}

/**
 * The workspace a workspace-scoped call runs in: `--workspace` wins over the
 * saved `workspace` config value. There is no default.
 */
export function requireWorkspace(): string {
	const slug = overrideWorkspace ?? configManager.get().workspace;
	if (!slug) {
		throw new ConfigError(
			'This command runs inside a workspace. Pass --workspace <slug>, or save one with `agentarea workspace use <slug>`.',
		);
	}

	return slug;
}

/**
 * Make `--api-url` the API for this run. It outranks AGENTAREA_API_URL and the
 * saved `apiBaseUrl`, which apply when the flag is absent.
 */
export function applyApiUrlFlag(apiUrl: string | undefined): void {
	if (!apiUrl) {
		return;
	}

	process.env['AGENTAREA_API_URL'] = apiUrl;
	configManager.reinitialize();
	apiClient.reinitialize();
}

/**
 * The one API URL every command uses: `--api-url` (via applyApiUrlFlag), else
 * AGENTAREA_API_URL, else the saved config, else https://api.agentarea.ai.
 */
export function getApiBaseUrl(): string {
	return normalizeApiUrl(configManager.get().apiBaseUrl);
}

export function initApiClient(): void {
	configureApiClient({
		baseUrl: getApiBaseUrl(),
		token: () => resolveToken(),
		fetch: explainingRejectedEnvToken(globalThis.fetch),
		workspace: requireWorkspace,
	});
	logger.debug('Shared API client configured');
}

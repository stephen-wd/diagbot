import { writable } from 'svelte/store';

import { fetchAuthStatus, loginSystemUser, logoutCurrentSession } from '$lib/api';
import type { AuthStatusResponse } from '$lib/types';

type AuthState = {
	loading: boolean;
	ready: boolean;
	authenticated: boolean;
	username: string;
	providers: AuthStatusResponse['providers'];
	error: string | null;
};

const emptyProviders = {
	system: false,
	google: false
};

function createAuthStore() {
	const { subscribe, set, update } = writable<AuthState>({
		loading: false,
		ready: false,
		authenticated: false,
		username: '',
		providers: emptyProviders,
		error: null
	});

	function applyStatus(status: AuthStatusResponse, error: string | null = null) {
		set({
			loading: false,
			ready: true,
			authenticated: status.authenticated,
			username: status.username || '',
			providers: status.providers,
			error
		});
	}

	return {
		subscribe,
		async load() {
			update((state) => ({ ...state, loading: true, error: null }));
			try {
				const status = await fetchAuthStatus();
				applyStatus(status);
			} catch (error) {
				update((state) => ({
					loading: false,
					ready: true,
					authenticated: false,
					username: '',
					providers: state.providers,
					error: error instanceof Error ? error.message : 'failed to load auth status'
				}));
			}
		},
		async login(username: string, password: string) {
			update((state) => ({ ...state, loading: true, error: null }));
			try {
				const status = await loginSystemUser(username, password);
				applyStatus(status);
			} catch (error) {
				update((state) => ({
					loading: false,
					ready: true,
					authenticated: false,
					username: '',
					providers: state.providers,
					error: error instanceof Error ? error.message : 'system login failed'
				}));
				throw error;
			}
		},
		async logout() {
			update((state) => ({ ...state, loading: true, error: null }));
			try {
				await logoutCurrentSession();
			} finally {
				update((state) => ({
					loading: false,
					ready: true,
					authenticated: false,
					username: '',
					providers: state.providers,
					error: null
				}));
			}
		}
	};
}

export const authStore = createAuthStore();

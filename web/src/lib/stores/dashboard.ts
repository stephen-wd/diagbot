import { writable } from 'svelte/store';

import { fetchDashboard } from '$lib/api';
import { fallbackDashboard } from '$lib/seed';
import type { DashboardResponse } from '$lib/types';

type DashboardState = {
	loading: boolean;
	error: string | null;
	data: DashboardResponse;
};

function createDashboardStore() {
	const { subscribe, set, update } = writable<DashboardState>({
		loading: false,
		error: null,
		data: fallbackDashboard
	});

	return {
		subscribe,
		async load() {
			update((state) => ({ ...state, loading: true, error: null }));
			try {
				const data = await fetchDashboard();
				set({ loading: false, error: null, data });
			} catch (error) {
				set({
					loading: false,
					error: error instanceof Error ? error.message : 'unknown error',
					data: fallbackDashboard
				});
			}
		}
	};
}

export const dashboardStore = createDashboardStore();

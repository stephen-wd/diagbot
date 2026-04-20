import type {
	ApprovalSummary,
	AuthStatusResponse,
	DashboardResponse,
	IssueDetailResponse,
	ParseIssueResponse
} from '$lib/types';

const baseURL = (import.meta.env.PUBLIC_API_BASE_URL as string | undefined) || '';

export class APIError extends Error {
	status: number;

	constructor(message: string, status: number) {
		super(message);
		this.name = 'APIError';
		this.status = status;
	}
}

function loginURL(): string {
	const next = `${window.location.pathname}${window.location.search}`;
	return `/login?next=${encodeURIComponent(next)}`;
}

async function apiFetch(input: string, init?: RequestInit): Promise<Response> {
	const response = await fetch(`${baseURL}${input}`, {
		credentials: 'include',
		...init
	});
	if (response.status === 401 || response.status === 403) {
		window.location.assign(loginURL());
		throw new APIError(`request failed with ${response.status}`, response.status);
	}
	return response;
}

export async function fetchAuthStatus(): Promise<AuthStatusResponse> {
	const response = await fetch(`${baseURL}/api/v1/auth/me`, {
		credentials: 'include'
	});
	if (!response.ok) {
		throw new APIError(`auth status request failed with ${response.status}`, response.status);
	}
	return (await response.json()) as AuthStatusResponse;
}

export async function loginSystemUser(username: string, password: string): Promise<AuthStatusResponse> {
	const response = await fetch(`${baseURL}/api/v1/auth/login`, {
		method: 'POST',
		credentials: 'include',
		headers: {
			'Content-Type': 'application/json'
		},
		body: JSON.stringify({ username, password })
	});
	if (!response.ok) {
		throw new APIError(`system login failed with ${response.status}`, response.status);
	}
	return (await response.json()) as AuthStatusResponse;
}

export async function logoutCurrentSession(): Promise<void> {
	const response = await fetch(`${baseURL}/api/v1/auth/logout`, {
		method: 'POST',
		credentials: 'include'
	});
	if (!response.ok && response.status !== 204) {
		throw new APIError(`logout failed with ${response.status}`, response.status);
	}
}

export async function fetchDashboard(): Promise<DashboardResponse> {
	try {
		const response = await apiFetch('/api/v1/dashboard');
		if (!response.ok) {
			throw new APIError(`dashboard request failed with ${response.status}`, response.status);
		}
		return (await response.json()) as DashboardResponse;
	} catch (error) {
		if (error instanceof APIError) {
			throw error;
		}
		throw new Error('dashboard request failed: unable to reach API');
	}
}

export async function decideApproval(
	id: number,
	decision: 'approve' | 'reject',
	actor: string,
	note: string
): Promise<ApprovalSummary> {
	const response = await apiFetch(`/api/v1/approvals/${id}/${decision}`, {
		method: 'POST',
		headers: {
			'Content-Type': 'application/json'
		},
		body: JSON.stringify({ actor, note })
	});

	if (!response.ok) {
		throw new Error(`approval ${decision} failed with ${response.status}`);
	}

	const payload = (await response.json()) as { approval: ApprovalSummary };
	return payload.approval;
}

export async function parseIssuePreview(input: {
	org: string;
	repo: string;
	title: string;
	body: string;
	defaultProject: string;
}): Promise<ParseIssueResponse> {
	const response = await apiFetch('/api/v1/parse/issue', {
		method: 'POST',
		headers: {
			'Content-Type': 'application/json'
		},
		body: JSON.stringify(input)
	});

	if (!response.ok) {
		throw new Error(`parse preview failed with ${response.status}`);
	}

	return (await response.json()) as ParseIssueResponse;
}

export async function fetchIssueDetail(org: string, repo: string, number: number): Promise<IssueDetailResponse> {
	const response = await apiFetch(`/api/v1/issues/${encodeURIComponent(org)}/${encodeURIComponent(repo)}/${number}`);
	if (!response.ok) {
		throw new Error(`issue detail request failed with ${response.status}`);
	}
	const payload = (await response.json()) as IssueDetailResponse;
	return {
		...payload,
		evidence: Array.isArray(payload.evidence) ? payload.evidence : []
	};
}

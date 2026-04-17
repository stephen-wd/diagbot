import { fallbackDashboard } from '$lib/seed';
import type { ApprovalSummary, DashboardResponse, ParseIssueResponse } from '$lib/types';

const baseURL = (import.meta.env.PUBLIC_API_BASE_URL as string | undefined) || '';

export async function fetchDashboard(): Promise<DashboardResponse> {
	try {
		const response = await fetch(`${baseURL}/api/v1/dashboard`);
		if (!response.ok) {
			throw new Error(`dashboard request failed with ${response.status}`);
		}
		return (await response.json()) as DashboardResponse;
	} catch {
		return fallbackDashboard;
	}
}

export async function decideApproval(
	id: number,
	decision: 'approve' | 'reject',
	actor: string,
	note: string
): Promise<ApprovalSummary> {
	const response = await fetch(`${baseURL}/api/v1/approvals/${id}/${decision}`, {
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
	title: string;
	body: string;
	defaultProject: string;
}): Promise<ParseIssueResponse> {
	const response = await fetch(`${baseURL}/api/v1/parse/issue`, {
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

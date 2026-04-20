import type { DashboardResponse } from '$lib/types';

export const emptyDashboard: DashboardResponse = {
	stats: {
		repositories: 0,
		openIssues: 0,
		queuedRuns: 0,
		awaitingApprovals: 0
	},
	config: {
		organizations: 0,
		repositories: 0,
		projects: 0,
		logSources: 0
	},
	issues: [],
	runs: [],
	approvals: [],
	recent: []
};

export const fallbackDashboard: DashboardResponse = {
	stats: {
		repositories: 2,
		openIssues: 2,
		queuedRuns: 2,
		awaitingApprovals: 1
	},
	config: {
		organizations: 1,
		repositories: 2,
		projects: 2,
		logSources: 3
	},
	issues: [
		{
			id: 1,
			org: 'acme',
			repo: 'order-service',
			number: 142,
			title: '[diag] order creation failed',
			project: 'order-service',
			environment: 'prod',
			severity: 'sev2',
			status: 'collecting',
			openedBy: 'alice',
			updatedAt: new Date().toISOString(),
			evidenceCount: 0
		},
		{
			id: 2,
			org: 'acme',
			repo: 'payment-service',
			number: 88,
			title: '[diag] duplicate request timeout',
			project: 'payment-service',
			environment: 'test',
			severity: 'sev3',
			status: 'collecting',
			openedBy: 'bob',
			updatedAt: new Date().toISOString(),
			evidenceCount: 1
		}
	],
	runs: [
		{
			id: 1001,
			issueRef: 'acme/order-service#142',
			status: 'queued',
			triggerType: 'issue_opened',
			requestedBy: 'alice',
			approvalStatus: 'pending',
			createdAt: new Date().toISOString()
		},
		{
			id: 1002,
			issueRef: 'acme/payment-service#88',
			status: 'running',
			triggerType: 'issue_opened',
			requestedBy: 'bob',
			approvalStatus: 'not_required',
			createdAt: new Date().toISOString()
		}
	],
	approvals: [
		{
			id: 501,
			issueRef: 'acme/order-service#142',
			requestedFrom: 'sre',
			status: 'pending',
			requestedBy: 'alice',
			createdAt: new Date().toISOString()
		}
	],
	recent: [
		{
			deliveryId: 'seed-1',
			eventName: 'issues',
			action: 'opened',
			repo: 'acme/order-service',
			issueRef: 'acme/order-service#142',
			receivedAt: new Date().toISOString()
		}
	]
};

import type { DashboardResponse } from '$lib/types';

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
			status: 'awaiting_approval',
			openedBy: 'alice',
			updatedAt: new Date().toISOString()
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
			updatedAt: new Date().toISOString()
		}
	],
	runs: [
		{
			id: 1001,
			issueRef: 'acme/order-service#142',
			status: 'blocked',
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

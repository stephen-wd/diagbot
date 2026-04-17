export interface DashboardStats {
	repositories: number;
	openIssues: number;
	queuedRuns: number;
	awaitingApprovals: number;
}

export interface ConfigSummary {
	organizations: number;
	repositories: number;
	projects: number;
	logSources: number;
}

export interface IssueSummary {
	id: number;
	org: string;
	repo: string;
	number: number;
	title: string;
	project: string;
	environment: string;
	severity: string;
	status: string;
	openedBy: string;
	updatedAt: string;
}

export interface RunSummary {
	id: number;
	issueRef: string;
	status: string;
	triggerType: string;
	requestedBy: string;
	approvalStatus: string;
	createdAt: string;
}

export interface ApprovalSummary {
	id: number;
	issueRef: string;
	requestedFrom: string;
	status: string;
	requestedBy: string;
	createdAt: string;
	decisionBy?: string;
	decisionNote?: string;
	decisionAt?: string;
}

export interface WebhookEventView {
	deliveryId: string;
	eventName: string;
	action: string;
	repo: string;
	issueRef: string;
	receivedAt: string;
}

export interface DashboardResponse {
	stats: DashboardStats;
	config: ConfigSummary;
	issues: IssueSummary[];
	runs: RunSummary[];
	approvals: ApprovalSummary[];
	recent: WebhookEventView[];
}

export interface IssueFields {
	project: string;
	environment: string;
	timeRangeRaw: string;
	identifierType: string;
	identifierValue: string;
	severity: string;
	symptom: string;
	extraContext: string;
}

export interface ParseResult {
	fields: IssueFields;
	missingFields: string[];
	confidence: number;
	needsAIFallback: boolean;
}

export interface ParseIssueResponse {
	result: ParseResult;
}

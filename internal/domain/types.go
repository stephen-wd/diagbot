package domain

type HealthResponse struct {
	Status string `json:"status"`
}

type DashboardStats struct {
	Repositories      int `json:"repositories"`
	OpenIssues        int `json:"openIssues"`
	QueuedRuns        int `json:"queuedRuns"`
	AwaitingApprovals int `json:"awaitingApprovals"`
}

type ConfigSummary struct {
	Organizations int `json:"organizations"`
	Repositories  int `json:"repositories"`
	Projects      int `json:"projects"`
	LogSources    int `json:"logSources"`
}

type IssueSummary struct {
	ID          int64  `json:"id"`
	Org         string `json:"org"`
	Repo        string `json:"repo"`
	Number      int64  `json:"number"`
	Title       string `json:"title"`
	Project     string `json:"project"`
	Environment string `json:"environment"`
	Severity    string `json:"severity"`
	Status      string `json:"status"`
	OpenedBy    string `json:"openedBy"`
	UpdatedAt   string `json:"updatedAt"`
}

func (i IssueSummary) Reference() string {
	return i.Org + "/" + i.Repo + "#" + itoa(i.Number)
}

type RunSummary struct {
	ID             int64  `json:"id"`
	IssueRef       string `json:"issueRef"`
	Status         string `json:"status"`
	TriggerType    string `json:"triggerType"`
	RequestedBy    string `json:"requestedBy"`
	ApprovalStatus string `json:"approvalStatus"`
	CreatedAt      string `json:"createdAt"`
}

type ApprovalSummary struct {
	ID            int64  `json:"id"`
	IssueRef      string `json:"issueRef"`
	RequestedFrom string `json:"requestedFrom"`
	Status        string `json:"status"`
	RequestedBy   string `json:"requestedBy"`
	CreatedAt     string `json:"createdAt"`
	DecisionBy    string `json:"decisionBy,omitempty"`
	DecisionNote  string `json:"decisionNote,omitempty"`
	DecisionAt    string `json:"decisionAt,omitempty"`
}

type DashboardResponse struct {
	Stats     DashboardStats     `json:"stats"`
	Config    ConfigSummary      `json:"config"`
	Issues    []IssueSummary     `json:"issues"`
	Runs      []RunSummary       `json:"runs"`
	Approvals []ApprovalSummary  `json:"approvals"`
	Recent    []WebhookEventView `json:"recent"`
}

type WebhookEventView struct {
	DeliveryID string `json:"deliveryId"`
	EventName  string `json:"eventName"`
	Action     string `json:"action"`
	Repo       string `json:"repo"`
	IssueRef   string `json:"issueRef"`
	ReceivedAt string `json:"receivedAt"`
}

type IssueFields struct {
	Project         string `json:"project"`
	Environment     string `json:"environment"`
	TimeRangeRaw    string `json:"timeRangeRaw"`
	IdentifierType  string `json:"identifierType"`
	IdentifierValue string `json:"identifierValue"`
	Severity        string `json:"severity"`
	Symptom         string `json:"symptom"`
	ExtraContext    string `json:"extraContext"`
}

type ParseResult struct {
	Fields          IssueFields `json:"fields"`
	MissingFields   []string    `json:"missingFields"`
	Confidence      float64     `json:"confidence"`
	NeedsAIFallback bool        `json:"needsAIFallback"`
}

type ParseIssueRequest struct {
	Title          string `json:"title"`
	Body           string `json:"body"`
	DefaultProject string `json:"defaultProject"`
}

type ParseIssueResponse struct {
	Result ParseResult `json:"result"`
}

type ApprovalDecisionRequest struct {
	Actor string `json:"actor"`
	Note  string `json:"note"`
}

type ApprovalDecisionResponse struct {
	Approval ApprovalSummary `json:"approval"`
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}

	sign := ""
	if v < 0 {
		sign = "-"
		v = -v
	}

	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + (v % 10))
		v /= 10
	}
	return sign + string(buf[i:])
}

package domain

type HealthResponse struct {
	Status string `json:"status"`
}

type AuthProviders struct {
	System bool `json:"system"`
	Google bool `json:"google"`
}

type AuthStatusResponse struct {
	Authenticated bool          `json:"authenticated"`
	Username      string        `json:"username,omitempty"`
	Providers     AuthProviders `json:"providers"`
}

type SystemLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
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
	ID             int64  `json:"id"`
	InstallationID int64  `json:"installationId,omitempty"`
	Org            string `json:"org"`
	Repo           string `json:"repo"`
	Number         int64  `json:"number"`
	Title          string `json:"title"`
	Body           string `json:"body,omitempty"`
	CreatedAt      string `json:"createdAt,omitempty"`
	Project        string `json:"project"`
	Environment    string `json:"environment"`
	Severity       string `json:"severity"`
	Status         string `json:"status"`
	OpenedBy       string `json:"openedBy"`
	UpdatedAt      string `json:"updatedAt"`
	EvidenceCount  int    `json:"evidenceCount"`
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

type EvidenceSummary struct {
	ID           int64    `json:"id"`
	IssueRef     string   `json:"issueRef,omitempty"`
	SourceRef    string   `json:"sourceRef"`
	SourceType   string   `json:"sourceType"`
	Query        string   `json:"query"`
	StartAt      string   `json:"startAt"`
	EndAt        string   `json:"endAt"`
	LineCount    int      `json:"lineCount"`
	SampleLines  []string `json:"sampleLines"`
	ArtifactPath string   `json:"artifactPath,omitempty"`
	ArtifactURL  string   `json:"artifactUrl,omitempty"`
	ArtifactSize int64    `json:"artifactSize,omitempty"`
	Summary      string   `json:"summary,omitempty"`
	Findings     []string `json:"findings,omitempty"`
	NextSteps    []string `json:"nextSteps,omitempty"`
	Truncated    bool     `json:"truncated"`
	Status       string   `json:"status"`
	Error        string   `json:"error,omitempty"`
	CapturedAt   string   `json:"capturedAt"`
}

type IssueDetailResponse struct {
	Issue     IssueSummary      `json:"issue"`
	Evidence  []EvidenceSummary `json:"evidence"`
	SystemURL string            `json:"systemUrl,omitempty"`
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
	Fields                 IssueFields `json:"fields"`
	IssueType              string      `json:"issueType"`
	NeedsDiagnosticContext bool        `json:"needsDiagnosticContext"`
	MissingFields          []string    `json:"missingFields"`
	DefaultsApplied        []string    `json:"defaultsApplied,omitempty"`
	Confidence             float64     `json:"confidence"`
	NeedsAIFallback        bool        `json:"needsAIFallback"`
}

type IssueCommentInput struct {
	AuthorLogin       string `json:"authorLogin,omitempty"`
	AuthorAssociation string `json:"authorAssociation,omitempty"`
	CreatedAt         string `json:"createdAt,omitempty"`
	UpdatedAt         string `json:"updatedAt,omitempty"`
	Body              string `json:"body"`
}

type ParseIssueRequest struct {
	Org            string              `json:"org"`
	Repo           string              `json:"repo"`
	Title          string              `json:"title"`
	Body           string              `json:"body"`
	CommentItems   []IssueCommentInput `json:"commentItems,omitempty"`
	DefaultProject string              `json:"defaultProject"`
	CreatedAt      string              `json:"createdAt,omitempty"`
	ImageURLs      []string            `json:"imageUrls,omitempty"`
}

type ParseIssueResponse struct {
	Result ParseResult `json:"result"`
}

type DiagnosticPreviewRequest struct {
	Org            string              `json:"org"`
	Repo           string              `json:"repo"`
	Title          string              `json:"title"`
	Body           string              `json:"body"`
	CommentItems   []IssueCommentInput `json:"commentItems,omitempty"`
	DefaultProject string              `json:"defaultProject"`
	CreatedAt      string              `json:"createdAt,omitempty"`
	ImageURLs      []string            `json:"imageUrls,omitempty"`
}

type DiagnosticPreviewResponse struct {
	Project                string   `json:"project"`
	Environment            string   `json:"environment"`
	IssueType              string   `json:"issueType"`
	NeedsDiagnosticContext bool     `json:"needsDiagnosticContext"`
	SourceRef              string   `json:"sourceRef"`
	SourceType             string   `json:"sourceType"`
	Targets                []string `json:"targets,omitempty"`
	LogPaths               []string `json:"logPaths,omitempty"`
	Query                  string   `json:"query"`
	StartAt                string   `json:"startAt"`
	EndAt                  string   `json:"endAt"`
	MissingFields          []string `json:"missingFields"`
	DefaultsApplied        []string `json:"defaultsApplied,omitempty"`
	FollowUp               []string `json:"followUp,omitempty"`
	NeedsAIFallback        bool     `json:"needsAIFallback"`
}

type DiagnosticQueryRequest struct {
	Org            string              `json:"org"`
	Repo           string              `json:"repo"`
	IssueNumber    int64               `json:"issueNumber,omitempty"`
	Title          string              `json:"title"`
	Body           string              `json:"body"`
	CommentItems   []IssueCommentInput `json:"commentItems,omitempty"`
	DefaultProject string              `json:"defaultProject"`
	CreatedAt      string              `json:"createdAt,omitempty"`
	ImageURLs      []string            `json:"imageUrls,omitempty"`
}

type DiagnosticQueryResponse struct {
	Preview  DiagnosticPreviewResponse `json:"preview"`
	Evidence EvidenceSummary           `json:"evidence"`
}

type DiagnosticDryRunRequest struct {
	Org            string              `json:"org"`
	Repo           string              `json:"repo"`
	IssueNumber    int64               `json:"issueNumber,omitempty"`
	Title          string              `json:"title"`
	Body           string              `json:"body"`
	CommentItems   []IssueCommentInput `json:"commentItems,omitempty"`
	DefaultProject string              `json:"defaultProject"`
	CreatedAt      string              `json:"createdAt,omitempty"`
	ImageURLs      []string            `json:"imageUrls,omitempty"`
}

type DiagnosticDryRunResponse struct {
	Action    string                    `json:"action"`
	Writeback bool                      `json:"writeback"`
	Reason    string                    `json:"reason,omitempty"`
	Preview   DiagnosticPreviewResponse `json:"preview"`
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

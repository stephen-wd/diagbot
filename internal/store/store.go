package store

import (
	"errors"
	"strings"

	"git.y9i.net/tools/diagbot/internal/domain"
	gh "git.y9i.net/tools/diagbot/internal/github"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrAlreadyDecided    = errors.New("already decided")
	ErrDuplicateDelivery = errors.New("duplicate delivery")
)

type IntakeState struct {
	IssueStatus    string
	RunStatus      string
	ApprovalStatus string
	NeedsApproval  bool
}

type Store interface {
	Dashboard() domain.DashboardResponse
	Issues() []domain.IssueSummary
	FindIssue(org, repo string, number int64) (domain.IssueSummary, bool)
	Runs() []domain.RunSummary
	Approvals() []domain.ApprovalSummary
	HasPendingApproval(issueRef string) bool
	Evidence() []domain.EvidenceSummary
	FindEvidence(id int64) (domain.EvidenceSummary, bool)
	EvidenceByIssue(issueRef string) []domain.EvidenceSummary
	SaveEvidence(summary domain.EvidenceSummary) (domain.EvidenceSummary, error)
	ApproveApproval(id int64, actor, note string) (domain.ApprovalSummary, error)
	RejectApproval(id int64, actor, note string) (domain.ApprovalSummary, error)
	RecordWebhook(event gh.WebhookEvent, project, environment, severity string, intake IntakeState) error
}

func OpenStore(dataFile string) (Store, error) {
	dataFile = strings.TrimSpace(dataFile)
	if strings.HasSuffix(dataFile, ".db") || strings.HasSuffix(dataFile, ".sqlite") || strings.HasSuffix(dataFile, ".sqlite3") {
		return NewSQLiteStore(dataFile)
	}
	return OpenJSONStore(dataFile)
}

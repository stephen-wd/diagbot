package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"git.y9i.net/tools/diagbot/internal/domain"
	gh "git.y9i.net/tools/diagbot/internal/github"
)

type MemoryStore struct {
	mu             sync.RWMutex
	dataFile       string
	deliveries     map[string]struct{}
	issues         []domain.IssueSummary
	runs           []domain.RunSummary
	approvals      []domain.ApprovalSummary
	evidence       []domain.EvidenceSummary
	recent         []domain.WebhookEventView
	config         domain.ConfigSummary
	nextIssueID    int64
	nextRunID      int64
	nextEvidenceID int64
}

var _ Store = (*MemoryStore)(nil)

type snapshot struct {
	Deliveries     []string                  `json:"deliveries"`
	Issues         []domain.IssueSummary     `json:"issues"`
	Runs           []domain.RunSummary       `json:"runs"`
	Approvals      []domain.ApprovalSummary  `json:"approvals"`
	Evidence       []domain.EvidenceSummary  `json:"evidence"`
	Recent         []domain.WebhookEventView `json:"recent"`
	Config         domain.ConfigSummary      `json:"config"`
	NextIssueID    int64                     `json:"nextIssueId"`
	NextRunID      int64                     `json:"nextRunId"`
	NextEvidenceID int64                     `json:"nextEvidenceId"`
}

func NewMemoryStore() *MemoryStore {
	now := time.Now()
	return &MemoryStore{
		deliveries: map[string]struct{}{
			"seed-1": {},
		},
		issues: []domain.IssueSummary{
			{
				ID:             1,
				InstallationID: 123,
				Org:            "acme",
				Repo:           "order-service",
				Number:         142,
				Title:          "[diag] order creation failed",
				Body:           "### Environment\nprod\n\n### Symptom\n订单创建请求报错，怀疑最近发布后开始出现。",
				CreatedAt:      now.Add(-2 * time.Hour).Format(time.RFC3339),
				Project:        "order-service",
				Environment:    "prod",
				Severity:       "sev2",
				Status:         "collecting",
				OpenedBy:       "alice",
				UpdatedAt:      now.Add(-12 * time.Minute).Format(time.RFC3339),
			},
			{
				ID:             2,
				InstallationID: 124,
				Org:            "acme",
				Repo:           "payment-service",
				Number:         88,
				Title:          "[diag] duplicate request timeout",
				Body:           "### Environment\ntest\n\n### Symptom\n压测时出现 duplicate request timeout。",
				CreatedAt:      now.Add(-90 * time.Minute).Format(time.RFC3339),
				Project:        "payment-service",
				Environment:    "test",
				Severity:       "sev3",
				Status:         "collecting",
				OpenedBy:       "bob",
				UpdatedAt:      now.Add(-5 * time.Minute).Format(time.RFC3339),
			},
		},
		runs: []domain.RunSummary{
			{
				ID:             1001,
				IssueRef:       "acme/order-service#142",
				Status:         "queued",
				TriggerType:    "issue_opened",
				RequestedBy:    "alice",
				ApprovalStatus: "pending",
				CreatedAt:      now.Add(-12 * time.Minute).Format(time.RFC3339),
			},
			{
				ID:             1002,
				IssueRef:       "acme/payment-service#88",
				Status:         "running",
				TriggerType:    "issue_opened",
				RequestedBy:    "bob",
				ApprovalStatus: "not_required",
				CreatedAt:      now.Add(-5 * time.Minute).Format(time.RFC3339),
			},
		},
		approvals: []domain.ApprovalSummary{
			{
				ID:            501,
				IssueRef:      "acme/order-service#142",
				RequestedFrom: "sre",
				Status:        "pending",
				RequestedBy:   "alice",
				CreatedAt:     now.Add(-12 * time.Minute).Format(time.RFC3339),
			},
		},
		evidence: []domain.EvidenceSummary{
			{
				ID:         7001,
				IssueRef:   "acme/payment-service#88",
				SourceRef:  "ssh-order-test",
				SourceType: "ssh_file",
				Query:      "timeout OR duplicate OR retry",
				StartAt:    now.Add(-20 * time.Minute).Format(time.RFC3339),
				EndAt:      now.Add(-5 * time.Minute).Format(time.RFC3339),
				LineCount:  3,
				SampleLines: []string{
					`{"level":"error","msg":"duplicate request timeout","trace_id":"abc123"}`,
					`{"level":"warn","msg":"retry scheduled","trace_id":"abc123"}`,
				},
				Summary: "已抓到包含异常关键词的日志样本",
				Findings: []string{
					"样本日志中有 1 条包含 error/exception 关键词",
					"样本日志中有 1 条包含 timeout 关键词",
				},
				NextSteps: []string{
					"优先排查下游依赖或网络超时链路",
					"结合样本中的主机名和时间继续扩大检索范围",
				},
				Truncated:  false,
				Status:     "success",
				CapturedAt: now.Add(-4 * time.Minute).Format(time.RFC3339),
			},
		},
		recent: []domain.WebhookEventView{
			{
				DeliveryID: "seed-1",
				EventName:  "issues",
				Action:     "opened",
				Repo:       "acme/order-service",
				IssueRef:   "acme/order-service#142",
				ReceivedAt: now.Add(-12 * time.Minute).Format(time.RFC3339),
			},
		},
		config: domain.ConfigSummary{
			Organizations: 1,
			Repositories:  2,
			Projects:      2,
			LogSources:    3,
		},
		nextIssueID:    3,
		nextRunID:      1003,
		nextEvidenceID: 7002,
	}
}

func OpenJSONStore(dataFile string) (Store, error) {
	store := NewMemoryStore()
	store.dataFile = strings.TrimSpace(dataFile)
	if store.dataFile == "" {
		return store, nil
	}

	body, err := os.ReadFile(store.dataFile)
	switch {
	case err == nil:
		if len(body) == 0 {
			return store, nil
		}
		var state snapshot
		if err := json.Unmarshal(body, &state); err != nil {
			return nil, err
		}
		store.applySnapshot(state)
		return store, nil
	case errors.Is(err, os.ErrNotExist):
		if err := store.persist(); err != nil {
			return nil, err
		}
		return store, nil
	default:
		return nil, err
	}
}

func (s *MemoryStore) Dashboard() domain.DashboardResponse {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return domain.DashboardResponse{
		Stats: domain.DashboardStats{
			Repositories:      s.config.Repositories,
			OpenIssues:        len(s.issues),
			QueuedRuns:        len(s.runs),
			AwaitingApprovals: len(s.approvals),
		},
		Config:    s.config,
		Issues:    append([]domain.IssueSummary(nil), s.issues...),
		Runs:      append([]domain.RunSummary(nil), s.runs...),
		Approvals: append([]domain.ApprovalSummary(nil), s.approvals...),
		Recent:    append([]domain.WebhookEventView(nil), s.recent...),
	}
}

func (s *MemoryStore) Issues() []domain.IssueSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.IssueSummary(nil), s.issues...)
}

func (s *MemoryStore) FindIssue(org, repo string, number int64) (domain.IssueSummary, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, issue := range s.issues {
		if issue.Org == org && issue.Repo == repo && issue.Number == number {
			return issue, true
		}
	}
	return domain.IssueSummary{}, false
}

func (s *MemoryStore) Runs() []domain.RunSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.RunSummary(nil), s.runs...)
}

func (s *MemoryStore) Approvals() []domain.ApprovalSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.ApprovalSummary(nil), s.approvals...)
}

func (s *MemoryStore) HasPendingApproval(issueRef string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, approval := range s.approvals {
		if approval.IssueRef == issueRef && approval.Status == "pending" {
			return true
		}
	}
	return false
}

func (s *MemoryStore) Evidence() []domain.EvidenceSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.EvidenceSummary(nil), s.evidence...)
}

func (s *MemoryStore) FindEvidence(id int64) (domain.EvidenceSummary, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, evidence := range s.evidence {
		if evidence.ID == id {
			return evidence, true
		}
	}
	return domain.EvidenceSummary{}, false
}

func (s *MemoryStore) EvidenceByIssue(issueRef string) []domain.EvidenceSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var evidence []domain.EvidenceSummary
	for _, item := range s.evidence {
		if item.IssueRef == issueRef {
			evidence = append(evidence, item)
		}
	}
	return evidence
}

func (s *MemoryStore) SaveEvidence(summary domain.EvidenceSummary) (domain.EvidenceSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	summary.ID = s.nextEvidenceID
	s.nextEvidenceID++
	s.evidence = append([]domain.EvidenceSummary{summary}, s.evidence...)
	if err := s.persistLocked(); err != nil {
		return domain.EvidenceSummary{}, err
	}
	return summary, nil
}

func (s *MemoryStore) ApproveApproval(id int64, actor, note string) (domain.ApprovalSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.approvals {
		approval := &s.approvals[i]
		if approval.ID != id {
			continue
		}
		if approval.Status != "pending" {
			return *approval, ErrAlreadyDecided
		}

		now := time.Now().Format(time.RFC3339)
		approval.Status = "approved"
		approval.DecisionBy = actor
		approval.DecisionNote = note
		approval.DecisionAt = now

		s.transitionIssueAndRunForApproval(approval.IssueRef, true, now)
		if err := s.persistLocked(); err != nil {
			return domain.ApprovalSummary{}, err
		}
		return *approval, nil
	}

	return domain.ApprovalSummary{}, ErrNotFound
}

func (s *MemoryStore) RejectApproval(id int64, actor, note string) (domain.ApprovalSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.approvals {
		approval := &s.approvals[i]
		if approval.ID != id {
			continue
		}
		if approval.Status != "pending" {
			return *approval, ErrAlreadyDecided
		}

		now := time.Now().Format(time.RFC3339)
		approval.Status = "rejected"
		approval.DecisionBy = actor
		approval.DecisionNote = note
		approval.DecisionAt = now

		s.transitionIssueAndRunForApproval(approval.IssueRef, false, now)
		if err := s.persistLocked(); err != nil {
			return domain.ApprovalSummary{}, err
		}
		return *approval, nil
	}

	return domain.ApprovalSummary{}, ErrNotFound
}

func (s *MemoryStore) RecordWebhook(event gh.WebhookEvent, project, environment, severity string, intake IntakeState) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if strings.TrimSpace(event.DeliveryID) != "" {
		if _, ok := s.deliveries[event.DeliveryID]; ok {
			return ErrDuplicateDelivery
		}
		s.deliveries[event.DeliveryID] = struct{}{}
	}

	now := time.Now().Format(time.RFC3339)

	s.recent = append([]domain.WebhookEventView{{
		DeliveryID: event.DeliveryID,
		EventName:  event.EventName,
		Action:     event.Action,
		Repo:       event.OrgName + "/" + event.RepoName,
		IssueRef:   formatIssueRef(event.OrgName, event.RepoName, event.IssueNumber),
		ReceivedAt: now,
	}}, s.recent...)
	if len(s.recent) > 10 {
		s.recent = s.recent[:10]
	}

	if event.EventName == "issues" && (event.Action == "opened" || event.Action == "reopened") {
		s.issues = append([]domain.IssueSummary{{
			ID:             s.nextIssueID,
			InstallationID: event.InstallationID,
			Org:            event.OrgName,
			Repo:           event.RepoName,
			Number:         event.IssueNumber,
			Title:          event.Title,
			Body:           event.Body,
			CreatedAt:      firstNonEmptyString(event.IssueCreatedAt, now),
			Project:        project,
			Environment:    environment,
			Severity:       severity,
			Status:         intake.IssueStatus,
			OpenedBy:       event.SenderLogin,
			UpdatedAt:      now,
		}}, filterIssue(s.issues, event.OrgName, event.RepoName, event.IssueNumber)...)
		s.nextIssueID++
		s.runs = append([]domain.RunSummary{{
			ID:             s.nextRunID,
			IssueRef:       formatIssueRef(event.OrgName, event.RepoName, event.IssueNumber),
			Status:         intake.RunStatus,
			TriggerType:    "issue_opened",
			RequestedBy:    event.SenderLogin,
			ApprovalStatus: intake.ApprovalStatus,
			CreatedAt:      now,
		}}, s.runs...)
		s.nextRunID++

		if intake.NeedsApproval {
			s.approvals = append([]domain.ApprovalSummary{{
				ID:            int64(len(s.approvals) + 501),
				IssueRef:      formatIssueRef(event.OrgName, event.RepoName, event.IssueNumber),
				RequestedFrom: "sre",
				Status:        "pending",
				RequestedBy:   event.SenderLogin,
				CreatedAt:     now,
			}}, s.approvals...)
		}
		return s.persistLocked()
	}

	if event.EventName == "issue_comment" && event.Action == "created" {
		s.upsertIssueFromComment(event, project, environment, severity, intake, now)
		s.runs = append([]domain.RunSummary{{
			ID:             s.nextRunID,
			IssueRef:       formatIssueRef(event.OrgName, event.RepoName, event.IssueNumber),
			Status:         intake.RunStatus,
			TriggerType:    "issue_comment",
			RequestedBy:    event.SenderLogin,
			ApprovalStatus: intake.ApprovalStatus,
			CreatedAt:      now,
		}}, s.runs...)
		s.nextRunID++
		if intake.NeedsApproval {
			s.ensurePendingApproval(formatIssueRef(event.OrgName, event.RepoName, event.IssueNumber), event.SenderLogin, now)
		}
	}
	return s.persistLocked()
}

func (s *MemoryStore) upsertIssueFromComment(event gh.WebhookEvent, project, environment, severity string, intake IntakeState, now string) {
	for i := range s.issues {
		issue := &s.issues[i]
		if issue.Org != event.OrgName || issue.Repo != event.RepoName || issue.Number != event.IssueNumber {
			continue
		}

		issue.Title = firstNonEmptyString(event.Title, issue.Title)
		issue.Body = chooseIssueValue(issue.Body, event.Body)
		issue.CreatedAt = firstNonEmptyString(issue.CreatedAt, event.IssueCreatedAt)
		issue.Project = chooseIssueValue(issue.Project, project)
		issue.Environment = chooseIssueEnvironment(issue.Environment, environment)
		issue.Severity = chooseIssueSeverity(issue.Severity, severity)
		issue.Status = intake.IssueStatus
		issue.UpdatedAt = now
		return
	}
}

func (s *MemoryStore) ensurePendingApproval(issueRef, requestedBy, now string) {
	for i := range s.approvals {
		approval := s.approvals[i]
		if approval.IssueRef == issueRef && approval.Status == "pending" {
			return
		}
	}
	s.approvals = append([]domain.ApprovalSummary{{
		ID:            int64(len(s.approvals) + 501),
		IssueRef:      issueRef,
		RequestedFrom: "sre",
		Status:        "pending",
		RequestedBy:   requestedBy,
		CreatedAt:     now,
	}}, s.approvals...)
}

func chooseIssueEnvironment(current, incoming string) string {
	incoming = strings.TrimSpace(strings.ToLower(incoming))
	if incoming == "" || incoming == "unknown" {
		return current
	}
	return incoming
}

func chooseIssueSeverity(current, incoming string) string {
	incoming = strings.TrimSpace(strings.ToLower(incoming))
	if incoming == "" {
		return current
	}
	if strings.TrimSpace(current) != "" && incoming == "sev3" {
		return current
	}
	return incoming
}

func chooseIssueValue(current, incoming string) string {
	incoming = strings.TrimSpace(incoming)
	if incoming == "" {
		return current
	}
	return incoming
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func (s *MemoryStore) transitionIssueAndRunForApproval(issueRef string, approved bool, now string) {
	for i := range s.issues {
		if s.issues[i].Reference() != issueRef {
			continue
		}
		if approved {
			if s.issues[i].Status == "awaiting_approval" {
				s.issues[i].Status = "collecting"
			}
		} else if s.issues[i].Status == "awaiting_approval" {
			s.issues[i].Status = "manual_review"
		}
		s.issues[i].UpdatedAt = now
		break
	}

	for i := range s.runs {
		if s.runs[i].IssueRef != issueRef {
			continue
		}
		if approved {
			s.runs[i].ApprovalStatus = "approved"
			if s.runs[i].Status == "blocked" {
				s.runs[i].Status = "queued"
			}
		} else if s.runs[i].Status == "blocked" {
			s.runs[i].ApprovalStatus = "rejected"
			s.runs[i].Status = "canceled"
		} else {
			s.runs[i].ApprovalStatus = "rejected"
		}
		break
	}
}

func formatIssueRef(org, repo string, number int64) string {
	return org + "/" + repo + "#" + strconv.FormatInt(number, 10)
}

func filterIssue(issues []domain.IssueSummary, org, repo string, number int64) []domain.IssueSummary {
	filtered := make([]domain.IssueSummary, 0, len(issues))
	for _, issue := range issues {
		if issue.Org == org && issue.Repo == repo && issue.Number == number {
			continue
		}
		filtered = append(filtered, issue)
	}
	return filtered
}

func (s *MemoryStore) persist() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.persistSnapshot(s.snapshotLocked())
}

func (s *MemoryStore) persistLocked() error {
	return s.persistSnapshot(s.snapshotLocked())
}

func (s *MemoryStore) persistSnapshot(state snapshot) error {
	if s.dataFile == "" {
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(s.dataFile), 0o755); err != nil {
		return err
	}

	body, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}

	tmp := s.dataFile + ".tmp"
	if err := os.WriteFile(tmp, body, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.dataFile)
}

func (s *MemoryStore) snapshotLocked() snapshot {
	return snapshot{
		Deliveries:     mapKeys(s.deliveries),
		Issues:         append([]domain.IssueSummary(nil), s.issues...),
		Runs:           append([]domain.RunSummary(nil), s.runs...),
		Approvals:      append([]domain.ApprovalSummary(nil), s.approvals...),
		Evidence:       append([]domain.EvidenceSummary(nil), s.evidence...),
		Recent:         append([]domain.WebhookEventView(nil), s.recent...),
		Config:         s.config,
		NextIssueID:    s.nextIssueID,
		NextRunID:      s.nextRunID,
		NextEvidenceID: s.nextEvidenceID,
	}
}

func (s *MemoryStore) applySnapshot(state snapshot) {
	s.deliveries = make(map[string]struct{}, len(state.Deliveries))
	for _, delivery := range state.Deliveries {
		s.deliveries[delivery] = struct{}{}
	}
	s.issues = append([]domain.IssueSummary(nil), state.Issues...)
	s.runs = append([]domain.RunSummary(nil), state.Runs...)
	s.approvals = append([]domain.ApprovalSummary(nil), state.Approvals...)
	s.evidence = append([]domain.EvidenceSummary(nil), state.Evidence...)
	s.recent = append([]domain.WebhookEventView(nil), state.Recent...)
	s.config = state.Config
	s.nextIssueID = state.NextIssueID
	s.nextRunID = state.NextRunID
	s.nextEvidenceID = state.NextEvidenceID
	if s.nextIssueID == 0 {
		s.nextIssueID = int64(len(s.issues) + 1)
	}
	if s.nextRunID == 0 {
		s.nextRunID = 1000 + int64(len(s.runs)) + 1
	}
	if s.nextEvidenceID == 0 {
		s.nextEvidenceID = 7000 + int64(len(s.evidence)) + 1
	}
	if s.deliveries == nil {
		s.deliveries = make(map[string]struct{})
	}
}

func mapKeys(values map[string]struct{}) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

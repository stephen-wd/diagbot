package store

import (
	"strconv"
	"strings"
	"sync"
	"time"

	"git.y9i.net/tools/diagbot/internal/domain"
	gh "git.y9i.net/tools/diagbot/internal/github"
)

type MemoryStore struct {
	mu          sync.RWMutex
	issues      []domain.IssueSummary
	runs        []domain.RunSummary
	approvals   []domain.ApprovalSummary
	recent      []domain.WebhookEventView
	config      domain.ConfigSummary
	nextIssueID int64
	nextRunID   int64
}

func NewMemoryStore() *MemoryStore {
	now := time.Now()
	return &MemoryStore{
		issues: []domain.IssueSummary{
			{
				ID:          1,
				Org:         "acme",
				Repo:        "order-service",
				Number:      142,
				Title:       "[diag] order creation failed",
				Project:     "order-service",
				Environment: "prod",
				Severity:    "sev2",
				Status:      "awaiting_approval",
				OpenedBy:    "alice",
				UpdatedAt:   now.Add(-12 * time.Minute).Format(time.RFC3339),
			},
			{
				ID:          2,
				Org:         "acme",
				Repo:        "payment-service",
				Number:      88,
				Title:       "[diag] duplicate request timeout",
				Project:     "payment-service",
				Environment: "test",
				Severity:    "sev3",
				Status:      "collecting",
				OpenedBy:    "bob",
				UpdatedAt:   now.Add(-5 * time.Minute).Format(time.RFC3339),
			},
		},
		runs: []domain.RunSummary{
			{
				ID:             1001,
				IssueRef:       "acme/order-service#142",
				Status:         "blocked",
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
		nextIssueID: 3,
		nextRunID:   1003,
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

func (s *MemoryStore) ApproveApproval(id int64, actor, note string) (domain.ApprovalSummary, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.approvals {
		approval := &s.approvals[i]
		if approval.ID != id {
			continue
		}
		if approval.Status != "pending" {
			return *approval, false
		}

		now := time.Now().Format(time.RFC3339)
		approval.Status = "approved"
		approval.DecisionBy = actor
		approval.DecisionNote = note
		approval.DecisionAt = now

		s.transitionIssueAndRunForApproval(approval.IssueRef, true, now)
		return *approval, true
	}

	return domain.ApprovalSummary{}, false
}

func (s *MemoryStore) RejectApproval(id int64, actor, note string) (domain.ApprovalSummary, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.approvals {
		approval := &s.approvals[i]
		if approval.ID != id {
			continue
		}
		if approval.Status != "pending" {
			return *approval, false
		}

		now := time.Now().Format(time.RFC3339)
		approval.Status = "rejected"
		approval.DecisionBy = actor
		approval.DecisionNote = note
		approval.DecisionAt = now

		s.transitionIssueAndRunForApproval(approval.IssueRef, false, now)
		return *approval, true
	}

	return domain.ApprovalSummary{}, false
}

func (s *MemoryStore) RecordWebhook(event gh.WebhookEvent, project, environment, severity string) {
	s.mu.Lock()
	defer s.mu.Unlock()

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
			ID:          s.nextIssueID,
			Org:         event.OrgName,
			Repo:        event.RepoName,
			Number:      event.IssueNumber,
			Title:       event.Title,
			Project:     project,
			Environment: environment,
			Severity:    severity,
			Status:      statusForEnvironment(environment),
			OpenedBy:    event.SenderLogin,
			UpdatedAt:   now,
		}}, filterIssue(s.issues, event.OrgName, event.RepoName, event.IssueNumber)...)
		s.nextIssueID++
		s.runs = append([]domain.RunSummary{{
			ID:             s.nextRunID,
			IssueRef:       formatIssueRef(event.OrgName, event.RepoName, event.IssueNumber),
			Status:         runStatusForEnvironment(environment),
			TriggerType:    "issue_opened",
			RequestedBy:    event.SenderLogin,
			ApprovalStatus: approvalStatusForEnvironment(environment),
			CreatedAt:      now,
		}}, s.runs...)
		s.nextRunID++

		if environment == "prod" {
			s.approvals = append([]domain.ApprovalSummary{{
				ID:            int64(len(s.approvals) + 501),
				IssueRef:      formatIssueRef(event.OrgName, event.RepoName, event.IssueNumber),
				RequestedFrom: "sre",
				Status:        "pending",
				RequestedBy:   event.SenderLogin,
				CreatedAt:     now,
			}}, s.approvals...)
		}
		return
	}

	if event.EventName == "issue_comment" && event.Action == "created" {
		s.runs = append([]domain.RunSummary{{
			ID:             s.nextRunID,
			IssueRef:       formatIssueRef(event.OrgName, event.RepoName, event.IssueNumber),
			Status:         "queued",
			TriggerType:    "issue_comment",
			RequestedBy:    event.SenderLogin,
			ApprovalStatus: "not_required",
			CreatedAt:      now,
		}}, s.runs...)
		s.nextRunID++
	}
}

func (s *MemoryStore) transitionIssueAndRunForApproval(issueRef string, approved bool, now string) {
	for i := range s.issues {
		if s.issues[i].Reference() != issueRef {
			continue
		}
		if approved {
			s.issues[i].Status = "collecting"
		} else {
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
			s.runs[i].Status = "queued"
		} else {
			s.runs[i].ApprovalStatus = "rejected"
			s.runs[i].Status = "canceled"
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

func statusForEnvironment(environment string) string {
	if strings.EqualFold(environment, "prod") {
		return "awaiting_approval"
	}
	return "collecting"
}

func runStatusForEnvironment(environment string) string {
	if strings.EqualFold(environment, "prod") {
		return "blocked"
	}
	return "queued"
}

func approvalStatusForEnvironment(environment string) string {
	if strings.EqualFold(environment, "prod") {
		return "pending"
	}
	return "not_required"
}

package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"git.y9i.net/tools/diagbot/internal/domain"
	gh "git.y9i.net/tools/diagbot/internal/github"
)

func TestSQLiteStore(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "diagbot-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "test.db")
	s, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("failed to create sqlite store: %v", err)
	}

	t.Run("RecordWebhook_IssueOpened", func(t *testing.T) {
		event := gh.WebhookEvent{
			EventName:      "issues",
			Action:         "opened",
			OrgName:        "acme",
			RepoName:       "service-a",
			IssueNumber:    1,
			Title:          "test issue",
			Body:           "prod 环境创建订单失败",
			IssueCreatedAt: "2026-04-17T09:00:00Z",
			SenderLogin:    "alice",
			InstallationID: 100,
		}
		intake := IntakeState{
			IssueStatus:    "collecting",
			RunStatus:      "queued",
			ApprovalStatus: "not_required",
		}
		err := s.RecordWebhook(event, "service-a", "prod", "sev2", intake)
		if err != nil {
			t.Errorf("failed to record webhook: %v", err)
		}

		issue, ok := s.FindIssue("acme", "service-a", 1)
		if !ok {
			t.Error("issue not found")
		}
		if issue.Title != "test issue" || issue.Project != "service-a" || issue.Status != "collecting" {
			t.Errorf("unexpected issue: %+v", issue)
		}
		if issue.Body != "prod 环境创建订单失败" || issue.CreatedAt != "2026-04-17T09:00:00Z" {
			t.Errorf("expected body + createdAt to persist, got %+v", issue)
		}

		runs := s.Runs()
		if len(runs) != 1 {
			t.Errorf("expected 1 run, got %d", len(runs))
		}
		if runs[0].IssueRef != "acme/service-a#1" || runs[0].Status != "queued" {
			t.Errorf("unexpected run: %+v", runs[0])
		}
	})

	t.Run("RecordWebhook_Duplicate", func(t *testing.T) {
		event := gh.WebhookEvent{
			DeliveryID:  "delivery-123",
			EventName:   "issues",
			Action:      "opened",
			OrgName:     "acme",
			RepoName:    "service-a",
			IssueNumber: 2,
		}
		intake := IntakeState{IssueStatus: "collecting", RunStatus: "queued"}

		err1 := s.RecordWebhook(event, "service-a", "prod", "sev2", intake)
		if err1 != nil {
			t.Errorf("first record failed: %v", err1)
		}

		err2 := s.RecordWebhook(event, "service-a", "prod", "sev2", intake)
		if err2 != ErrDuplicateDelivery {
			t.Errorf("expected ErrDuplicateDelivery, got %v", err2)
		}
	})

	t.Run("SaveAndFindEvidence", func(t *testing.T) {
		evidence := domain.EvidenceSummary{
			IssueRef:    "acme/service-a#1",
			SourceRef:   "source-1",
			SourceType:  "loki",
			Query:       "{job=\"test\"}",
			StartAt:     time.Now().Add(-1 * time.Hour).Format(time.RFC3339),
			EndAt:       time.Now().Format(time.RFC3339),
			LineCount:   10,
			SampleLines: []string{"line 1", "line 2"},
			Status:      "success",
			CapturedAt:  time.Now().Format(time.RFC3339),
		}

		saved, err := s.SaveEvidence(evidence)
		if err != nil {
			t.Fatalf("failed to save evidence: %v", err)
		}
		if saved.ID == 0 {
			t.Error("expected non-zero ID")
		}

		found, ok := s.FindEvidence(saved.ID)
		if !ok {
			t.Error("evidence not found")
		}
		if found.IssueRef != evidence.IssueRef || len(found.SampleLines) != 2 {
			t.Errorf("unexpected evidence: %+v", found)
		}

		all := s.EvidenceByIssue("acme/service-a#1")
		if len(all) == 0 {
			t.Error("expected evidence in list")
		}
	})

	t.Run("Approvals", func(t *testing.T) {
		event := gh.WebhookEvent{
			EventName:   "issues",
			Action:      "opened",
			OrgName:     "acme",
			RepoName:    "secure-service",
			IssueNumber: 10,
			SenderLogin: "alice",
		}
		intake := IntakeState{
			IssueStatus:    "awaiting_approval",
			RunStatus:      "blocked",
			ApprovalStatus: "pending",
			NeedsApproval:  true,
		}
		_ = s.RecordWebhook(event, "secure-service", "prod", "sev1", intake)

		approvals := s.Approvals()
		var approvalID int64
		for _, a := range approvals {
			if a.IssueRef == "acme/secure-service#10" {
				approvalID = a.ID
				break
			}
		}
		if approvalID == 0 {
			t.Fatal("approval not found")
		}

		if !s.HasPendingApproval("acme/secure-service#10") {
			t.Error("expected pending approval")
		}

		// Approve
		_, err := s.ApproveApproval(approvalID, "bob", "looks good")
		if err != nil {
			t.Fatalf("failed to approve: %v", err)
		}

		if s.HasPendingApproval("acme/secure-service#10") {
			t.Error("expected no pending approval after decision")
		}

		issue, _ := s.FindIssue("acme", "secure-service", 10)
		if issue.Status != "collecting" {
			t.Errorf("expected issue status 'collecting', got %s", issue.Status)
		}
	})
}

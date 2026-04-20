package store

import (
	"path/filepath"
	"testing"

	"git.y9i.net/tools/diagbot/internal/domain"
	gh "git.y9i.net/tools/diagbot/internal/github"
)

func TestRecordWebhookAddsIssueAndRun(t *testing.T) {
	mem := NewMemoryStore()

	if err := mem.RecordWebhook(gh.WebhookEvent{
		DeliveryID:     "test-1",
		EventName:      "issues",
		Action:         "opened",
		OrgName:        "acme",
		RepoName:       "inventory-service",
		IssueNumber:    9,
		Title:          "[diag] stock mismatch",
		Body:           "prod 创建库存时失败",
		IssueCreatedAt: "2026-04-17T10:30:00Z",
		SenderLogin:    "carol",
	}, "inventory-service", "prod", "sev2", IntakeState{
		IssueStatus:    "collecting",
		RunStatus:      "queued",
		ApprovalStatus: "pending",
		NeedsApproval:  true,
	}); err != nil {
		t.Fatalf("record webhook: %v", err)
	}

	issues := mem.Issues()
	if issues[0].Repo != "inventory-service" || issues[0].Number != 9 {
		t.Fatalf("expected newest issue to be inventory-service#9, got %+v", issues[0])
	}
	if issues[0].Body != "prod 创建库存时失败" {
		t.Fatalf("expected body to persist, got %q", issues[0].Body)
	}
	if issues[0].CreatedAt != "2026-04-17T10:30:00Z" {
		t.Fatalf("expected createdAt to persist, got %q", issues[0].CreatedAt)
	}

	runs := mem.Runs()
	if runs[0].IssueRef != "acme/inventory-service#9" {
		t.Fatalf("expected issue ref acme/inventory-service#9, got %q", runs[0].IssueRef)
	}
	if issues[0].Status != "collecting" || runs[0].Status != "queued" || runs[0].ApprovalStatus != "pending" {
		t.Fatalf("expected collecting/queued/pending, got issue=%q run=%q approval=%q", issues[0].Status, runs[0].Status, runs[0].ApprovalStatus)
	}
}

func TestApproveApprovalTransitionsIssueAndRun(t *testing.T) {
	mem := NewMemoryStore()

	approval, err := mem.ApproveApproval(501, "sre-bot", "approved")
	if err != nil {
		t.Fatalf("expected approval decision to succeed: %v", err)
	}
	if approval.Status != "approved" {
		t.Fatalf("expected approved status, got %q", approval.Status)
	}

	issues := mem.Issues()
	if issues[0].Status != "collecting" {
		t.Fatalf("expected issue status collecting, got %q", issues[0].Status)
	}

	runs := mem.Runs()
	if runs[0].Status != "queued" || runs[0].ApprovalStatus != "approved" {
		t.Fatalf("expected queued/approved run, got %q/%q", runs[0].Status, runs[0].ApprovalStatus)
	}
}

func TestOpenJSONStorePersistsAndReloadsState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "diagbot.json")

	mem, err := OpenJSONStore(path)
	if err != nil {
		t.Fatalf("open persistent store: %v", err)
	}

	if err := mem.RecordWebhook(gh.WebhookEvent{
		DeliveryID:     "persist-1",
		EventName:      "issues",
		Action:         "opened",
		OrgName:        "acme",
		RepoName:       "checkout-service",
		IssueNumber:    77,
		Title:          "[diag] persistence test",
		Body:           "checkout 请求失败",
		IssueCreatedAt: "2026-04-17T11:00:00Z",
		SenderLogin:    "dora",
	}, "checkout-service", "test", "sev3", IntakeState{
		IssueStatus:    "collecting",
		RunStatus:      "queued",
		ApprovalStatus: "not_required",
	}); err != nil {
		t.Fatalf("record persistent webhook: %v", err)
	}

	reloaded, err := OpenJSONStore(path)
	if err != nil {
		t.Fatalf("reload persistent store: %v", err)
	}

	issues := reloaded.Issues()
	if issues[0].Repo != "checkout-service" || issues[0].Number != 77 {
		t.Fatalf("expected reloaded issue checkout-service#77, got %+v", issues[0])
	}
	if issues[0].Body != "checkout 请求失败" || issues[0].CreatedAt != "2026-04-17T11:00:00Z" {
		t.Fatalf("expected body + createdAt to reload, got %+v", issues[0])
	}
}

func TestRecordWebhookRejectsDuplicateDelivery(t *testing.T) {
	mem := NewMemoryStore()
	event := gh.WebhookEvent{
		DeliveryID:  "duplicate-1",
		EventName:   "issues",
		Action:      "opened",
		OrgName:     "acme",
		RepoName:    "inventory-service",
		IssueNumber: 10,
		Title:       "[diag] duplicate delivery",
		SenderLogin: "carol",
	}

	if err := mem.RecordWebhook(event, "inventory-service", "test", "sev3", IntakeState{
		IssueStatus:    "collecting",
		RunStatus:      "queued",
		ApprovalStatus: "not_required",
	}); err != nil {
		t.Fatalf("record first webhook: %v", err)
	}

	if err := mem.RecordWebhook(event, "inventory-service", "test", "sev3", IntakeState{
		IssueStatus:    "collecting",
		RunStatus:      "queued",
		ApprovalStatus: "not_required",
	}); err != ErrDuplicateDelivery {
		t.Fatalf("expected ErrDuplicateDelivery, got %v", err)
	}

	issues := mem.Issues()
	if issues[0].Repo != "inventory-service" || issues[0].Number != 10 {
		t.Fatalf("expected only first issue insert to win, got %+v", issues[0])
	}
}

func TestRecordWebhookCommentUpdatesExistingIssueState(t *testing.T) {
	mem := NewMemoryStore()

	if err := mem.RecordWebhook(gh.WebhookEvent{
		DeliveryID:     "comment-seed-open",
		EventName:      "issues",
		Action:         "opened",
		OrgName:        "acme",
		RepoName:       "inventory-service",
		IssueNumber:    11,
		Title:          "[diag] stock mismatch",
		Body:           "### Symptom\n最初信息不完整",
		IssueCreatedAt: "2026-04-17T12:00:00Z",
		SenderLogin:    "carol",
	}, "inventory-service", "unknown", "sev3", IntakeState{
		IssueStatus:    "needs_info",
		RunStatus:      "blocked",
		ApprovalStatus: "not_required",
	}); err != nil {
		t.Fatalf("record opened webhook: %v", err)
	}

	if err := mem.RecordWebhook(gh.WebhookEvent{
		DeliveryID:     "comment-seed-comment",
		EventName:      "issue_comment",
		Action:         "created",
		OrgName:        "acme",
		RepoName:       "inventory-service",
		IssueNumber:    11,
		Title:          "[diag] stock mismatch",
		Body:           "### Environment\nprod\n\n### Symptom\n库存写入失败",
		IssueCreatedAt: "2026-04-17T12:00:00Z",
		SenderLogin:    "carol",
	}, "inventory-service", "prod", "sev2", IntakeState{
		IssueStatus:    "collecting",
		RunStatus:      "queued",
		ApprovalStatus: "pending",
		NeedsApproval:  true,
	}); err != nil {
		t.Fatalf("record comment webhook: %v", err)
	}

	issues := mem.Issues()
	if issues[0].Status != "collecting" {
		t.Fatalf("expected updated issue status collecting, got %q", issues[0].Status)
	}
	if issues[0].Environment != "prod" {
		t.Fatalf("expected updated environment prod, got %q", issues[0].Environment)
	}
	if issues[0].Severity != "sev2" {
		t.Fatalf("expected updated severity sev2, got %q", issues[0].Severity)
	}
	if issues[0].Body != "### Environment\nprod\n\n### Symptom\n库存写入失败" {
		t.Fatalf("expected issue body to update from comment webhook, got %q", issues[0].Body)
	}
	if issues[0].CreatedAt != "2026-04-17T12:00:00Z" {
		t.Fatalf("expected createdAt to stay stable, got %q", issues[0].CreatedAt)
	}

	runs := mem.Runs()
	if runs[0].TriggerType != "issue_comment" || runs[0].ApprovalStatus != "pending" || runs[0].Status != "queued" {
		t.Fatalf("expected comment-triggered queued/pending run, got %+v", runs[0])
	}

	approvals := mem.Approvals()
	if approvals[0].IssueRef != "acme/inventory-service#11" || approvals[0].Status != "pending" {
		t.Fatalf("expected pending approval for issue 11, got %+v", approvals[0])
	}
}

func TestSaveEvidencePrependsLatestRecord(t *testing.T) {
	mem := NewMemoryStore()

	saved, err := mem.SaveEvidence(domain.EvidenceSummary{
		IssueRef:    "acme/order-service#321",
		SourceRef:   "ssh-order-prod",
		SourceType:  "ssh_file",
		Query:       "abc123",
		StartAt:     "2026-04-17T10:00:00Z",
		EndAt:       "2026-04-17T10:30:00Z",
		LineCount:   2,
		SampleLines: []string{"line 1", "line 2"},
		Status:      "success",
		CapturedAt:  "2026-04-17T10:31:00Z",
	})
	if err != nil {
		t.Fatalf("save evidence: %v", err)
	}

	evidence := mem.Evidence()
	if evidence[0].ID != saved.ID || evidence[0].IssueRef != "acme/order-service#321" {
		t.Fatalf("expected newest evidence to be saved record, got %+v", evidence[0])
	}
}

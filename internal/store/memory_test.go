package store

import (
	"testing"

	gh "git.y9i.net/tools/diagbot/internal/github"
)

func TestRecordWebhookAddsIssueAndRun(t *testing.T) {
	mem := NewMemoryStore()

	mem.RecordWebhook(gh.WebhookEvent{
		DeliveryID:  "test-1",
		EventName:   "issues",
		Action:      "opened",
		OrgName:     "acme",
		RepoName:    "inventory-service",
		IssueNumber: 9,
		Title:       "[diag] stock mismatch",
		SenderLogin: "carol",
	}, "inventory-service", "prod", "sev2")

	issues := mem.Issues()
	if issues[0].Repo != "inventory-service" || issues[0].Number != 9 {
		t.Fatalf("expected newest issue to be inventory-service#9, got %+v", issues[0])
	}

	runs := mem.Runs()
	if runs[0].IssueRef != "acme/inventory-service#9" {
		t.Fatalf("expected issue ref acme/inventory-service#9, got %q", runs[0].IssueRef)
	}
}

func TestApproveApprovalTransitionsIssueAndRun(t *testing.T) {
	mem := NewMemoryStore()

	approval, ok := mem.ApproveApproval(501, "sre-bot", "approved")
	if !ok {
		t.Fatal("expected approval decision to succeed")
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

package store

import (
	"path/filepath"
	"testing"

	gh "git.y9i.net/tools/diagbot/internal/github"
)

func TestRecordWebhookAddsIssueAndRun(t *testing.T) {
	mem := NewMemoryStore()

	if err := mem.RecordWebhook(gh.WebhookEvent{
		DeliveryID:  "test-1",
		EventName:   "issues",
		Action:      "opened",
		OrgName:     "acme",
		RepoName:    "inventory-service",
		IssueNumber: 9,
		Title:       "[diag] stock mismatch",
		SenderLogin: "carol",
	}, "inventory-service", "prod", "sev2"); err != nil {
		t.Fatalf("record webhook: %v", err)
	}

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
		DeliveryID:  "persist-1",
		EventName:   "issues",
		Action:      "opened",
		OrgName:     "acme",
		RepoName:    "checkout-service",
		IssueNumber: 77,
		Title:       "[diag] persistence test",
		SenderLogin: "dora",
	}, "checkout-service", "test", "sev3"); err != nil {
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
}

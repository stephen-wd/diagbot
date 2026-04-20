package diagnostics

import (
	"testing"
	"time"

	"git.y9i.net/tools/diagbot/internal/config"
	"git.y9i.net/tools/diagbot/internal/domain"
)

func TestBuildPlanResolvesSSHFilePlan(t *testing.T) {
	app, err := config.Load("../../examples/config/diagbot.example.yaml")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	plan, err := BuildPlan(app, domain.ParseResult{
		Fields: domain.IssueFields{
			Project:         "order-service",
			Environment:     "prod",
			TimeRangeRaw:    "last 30m",
			IdentifierType:  "trace_id",
			IdentifierValue: "abc123",
		},
	}, time.Date(2026, 4, 17, 10, 30, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("build plan: %v", err)
	}

	if plan.SourceRef != "ssh-order-prod" {
		t.Fatalf("expected ssh-order-prod source, got %q", plan.SourceRef)
	}
	if plan.SourceType != "ssh_file" {
		t.Fatalf("expected ssh_file source, got %q", plan.SourceType)
	}
	if len(plan.Hosts) != 3 || len(plan.LogPaths) != 2 {
		t.Fatalf("expected hosts/log paths in plan, got %+v", plan)
	}
	if plan.Query != "abc123" {
		t.Fatalf("unexpected query: %q", plan.Query)
	}
	if got := plan.EndAt.Sub(plan.StartAt); got != 30*time.Minute {
		t.Fatalf("expected 30m range, got %s", got)
	}
}

func TestParseTimeRangeExplicitUTCOffset(t *testing.T) {
	now := time.Date(2026, 4, 17, 12, 0, 0, 0, time.UTC)

	startAt, endAt, err := ParseTimeRange("2026-04-17 10:20 ~ 10:35 UTC+7", now)
	if err != nil {
		t.Fatalf("parse time range: %v", err)
	}

	if startAt.Location().String() != "UTC+7" {
		t.Fatalf("expected UTC+7 location, got %q", startAt.Location())
	}
	if startAt.Hour() != 10 || startAt.Minute() != 20 {
		t.Fatalf("unexpected start time: %s", startAt)
	}
	if endAt.Hour() != 10 || endAt.Minute() != 35 {
		t.Fatalf("unexpected end time: %s", endAt)
	}
}

func TestParseTimeRangeSingleExplicitTimestamp(t *testing.T) {
	now := time.Date(2026, 4, 17, 12, 0, 0, 0, time.UTC)

	startAt, endAt, err := ParseTimeRange("2026-04-02 01:33:14 UTC", now)
	if err != nil {
		t.Fatalf("parse time range: %v", err)
	}

	if got := endAt.Sub(startAt); got != 30*time.Minute {
		t.Fatalf("expected 30m window, got %s", got)
	}
	if startAt.Format(time.RFC3339) != "2026-04-02T01:18:14Z" {
		t.Fatalf("unexpected start time: %s", startAt.Format(time.RFC3339))
	}
	if endAt.Format(time.RFC3339) != "2026-04-02T01:48:14Z" {
		t.Fatalf("unexpected end time: %s", endAt.Format(time.RFC3339))
	}
}

func TestBuildPlanEmptyTimeRangeUsesSymmetricWindowAroundRef(t *testing.T) {
	app, err := config.Load("../../examples/config/diagbot.example.yaml")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	ref := time.Date(2026, 4, 17, 10, 30, 0, 0, time.UTC)
	plan, err := BuildPlan(app, domain.ParseResult{
		Fields: domain.IssueFields{
			Project:         "order-service",
			Environment:     "test",
			TimeRangeRaw:    "",
			IdentifierType:  "trace_id",
			IdentifierValue: "abc123",
		},
	}, ref)
	if err != nil {
		t.Fatalf("build plan: %v", err)
	}

	expectStart := ref.Add(-30 * time.Minute)
	expectEnd := ref.Add(30 * time.Minute)
	if !plan.StartAt.Equal(expectStart) {
		t.Fatalf("expected start %s, got %s", expectStart, plan.StartAt)
	}
	if !plan.EndAt.Equal(expectEnd) {
		t.Fatalf("expected end %s, got %s", expectEnd, plan.EndAt)
	}
}

func TestBuildPlanEmptyTimeRangeUsesShorterWindowForProd(t *testing.T) {
	app, err := config.Load("../../examples/config/diagbot.example.yaml")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	ref := time.Date(2026, 4, 17, 10, 30, 0, 0, time.UTC)
	plan, err := BuildPlan(app, domain.ParseResult{
		Fields: domain.IssueFields{
			Project:         "order-service",
			Environment:     "prod",
			TimeRangeRaw:    "",
			IdentifierType:  "trace_id",
			IdentifierValue: "abc123",
		},
	}, ref)
	if err != nil {
		t.Fatalf("build plan: %v", err)
	}

	expectStart := ref.Add(-15 * time.Minute)
	expectEnd := ref.Add(15 * time.Minute)
	if !plan.StartAt.Equal(expectStart) {
		t.Fatalf("expected start %s, got %s", expectStart, plan.StartAt)
	}
	if !plan.EndAt.Equal(expectEnd) {
		t.Fatalf("expected end %s, got %s", expectEnd, plan.EndAt)
	}
}

func TestDefaultSnapshotWindowByEnvironment(t *testing.T) {
	cases := []struct {
		env  string
		want time.Duration
	}{
		{"prod", 15 * time.Minute},
		{"PROD", 15 * time.Minute},
		{"production", 15 * time.Minute},
		{"staging", 30 * time.Minute},
		{"test", 30 * time.Minute},
		{"dev", 30 * time.Minute},
		{"", 30 * time.Minute},
	}
	for _, tc := range cases {
		got := DefaultSnapshotWindow(tc.env)
		if got != tc.want {
			t.Errorf("env=%q: want %s, got %s", tc.env, tc.want, got)
		}
	}
}

func TestBuildSSHSearchTermsFallsBackToSymptomTokens(t *testing.T) {
	terms := BuildSSHSearchTerms(domain.IssueFields{
		IdentifierType: "none",
		Symptom:        "POST /api/orders returned 500 for three users",
	})

	if len(terms) == 0 {
		t.Fatal("expected fallback symptom terms")
	}
	if terms[0] != "POST" {
		t.Fatalf("expected POST as first term, got %q", terms[0])
	}
}

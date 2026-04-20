package diagnostics

import (
	"testing"

	"git.y9i.net/tools/diagbot/internal/domain"
)

func TestAnalyzeEvidenceWithErrors(t *testing.T) {
	summary, findings, nextSteps := AnalyzeEvidence(domain.ParseResult{
		Fields: domain.IssueFields{
			IdentifierType:  "trace_id",
			IdentifierValue: "abc123",
		},
	}, QueryResult{
		LineCount: 2,
		SampleLines: []string{
			`{"level":"error","msg":"request timeout","trace_id":"abc123"}`,
			`{"level":"fatal","msg":"panic in worker","trace_id":"abc123"}`,
		},
	})

	if summary == "" {
		t.Fatal("expected summary")
	}
	if len(findings) < 3 {
		t.Fatalf("expected findings, got %v", findings)
	}
	if len(nextSteps) == 0 {
		t.Fatalf("expected next steps, got %v", nextSteps)
	}
}

func TestAnalyzeEvidenceWithoutMatches(t *testing.T) {
	summary, findings, nextSteps := AnalyzeEvidence(domain.ParseResult{}, QueryResult{})

	if summary != "未找到匹配日志" {
		t.Fatalf("unexpected summary: %q", summary)
	}
	if len(findings) == 0 || len(nextSteps) == 0 {
		t.Fatalf("expected fallback findings and steps, got %v / %v", findings, nextSteps)
	}
}

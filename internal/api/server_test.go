package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"git.y9i.net/tools/diagbot/internal/config"
	"git.y9i.net/tools/diagbot/internal/domain"
	"git.y9i.net/tools/diagbot/internal/store"
)

func TestHandleParseIssue(t *testing.T) {
	srv := NewServer(config.Runtime{}, store.NewMemoryStore())

	body, err := json.Marshal(domain.ParseIssueRequest{
		DefaultProject: "order-service",
		Body: `### Environment
prod

### Time Range
2026-04-17 10:20 ~ 10:35 UTC+7

### Identifier Type
trace_id

### Identifier Value
abc123

### Symptom
orders are failing`,
	})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/parse/issue", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestHandleApproveApproval(t *testing.T) {
	srv := NewServer(config.Runtime{}, store.NewMemoryStore())

	body, err := json.Marshal(domain.ApprovalDecisionRequest{
		Actor: "sre-bot",
		Note:  "verified incident scope",
	})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/approvals/501/approve", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	issuesReq := httptest.NewRequest(http.MethodGet, "/api/v1/issues", nil)
	issuesRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(issuesRec, issuesReq)
	if issuesRec.Code != http.StatusOK {
		t.Fatalf("expected issues 200, got %d", issuesRec.Code)
	}
}

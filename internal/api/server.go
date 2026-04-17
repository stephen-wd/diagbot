package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"git.y9i.net/tools/diagbot/internal/config"
	"git.y9i.net/tools/diagbot/internal/domain"
	gh "git.y9i.net/tools/diagbot/internal/github"
	"git.y9i.net/tools/diagbot/internal/parser"
	"git.y9i.net/tools/diagbot/internal/service"
	"git.y9i.net/tools/diagbot/internal/store"
	"git.y9i.net/tools/diagbot/internal/ui"
)

type Server struct {
	cfg      config.Runtime
	store    *store.MemoryStore
	mux      *http.ServeMux
	frontend http.Handler
}

func NewServer(cfg config.Runtime, mem *store.MemoryStore) *Server {
	s := &Server{
		cfg:      cfg,
		store:    mem,
		mux:      http.NewServeMux(),
		frontend: ui.Handler(),
	}

	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.withCORS(s.mux)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/v1/healthz", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/dashboard", s.handleDashboard)
	s.mux.HandleFunc("GET /api/v1/issues", s.handleIssues)
	s.mux.HandleFunc("GET /api/v1/runs", s.handleRuns)
	s.mux.HandleFunc("GET /api/v1/approvals", s.handleApprovals)
	s.mux.HandleFunc("POST /api/v1/parse/issue", s.handleParseIssue)
	s.mux.HandleFunc("POST /api/v1/approvals/{id}/approve", s.handleApproveApproval)
	s.mux.HandleFunc("POST /api/v1/approvals/{id}/reject", s.handleRejectApproval)
	s.mux.HandleFunc("POST /api/v1/webhooks/github", s.handleGitHubWebhook)
	s.mux.HandleFunc("/", s.handleFrontend)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, domain.HealthResponse{Status: "ok"})
}

func (s *Server) handleDashboard(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Dashboard())
}

func (s *Server) handleIssues(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Issues())
}

func (s *Server) handleRuns(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Runs())
}

func (s *Server) handleApprovals(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Approvals())
}

func (s *Server) handleParseIssue(w http.ResponseWriter, r *http.Request) {
	var req domain.ParseIssueRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}

	result := parser.ParseMarkdown(parseInput(req.Title, req.Body, req.DefaultProject))
	writeJSON(w, http.StatusOK, domain.ParseIssueResponse{Result: result})
}

func (s *Server) handleApproveApproval(w http.ResponseWriter, r *http.Request) {
	s.handleApprovalDecision(w, r, true)
}

func (s *Server) handleRejectApproval(w http.ResponseWriter, r *http.Request) {
	s.handleApprovalDecision(w, r, false)
}

func (s *Server) handleGitHubWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "failed to read payload", http.StatusBadRequest)
		return
	}

	if !gh.VerifySignature(s.cfg.GitHubWebhookSecret, body, r.Header.Get("X-Hub-Signature-256")) {
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}

	eventName := r.Header.Get("X-GitHub-Event")
	deliveryID := r.Header.Get("X-GitHub-Delivery")
	event, err := gh.ParseWebhook(eventName, deliveryID, body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if event.IsPullRequest {
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "ignored_pr_comment"})
		return
	}

	parsed := parser.ParseMarkdown(parseInput(event.Title, event.Body, event.RepoName))

	project := parsed.Fields.Project
	if project == "" {
		project = event.RepoName
	}
	environment := parsed.Fields.Environment
	if environment == "" {
		environment = "unknown"
	}
	severity := parsed.Fields.Severity
	if severity == "" {
		severity = "sev3"
	}

	if event.EventName == "issue_comment" {
		if _, ok := service.ExtractDiagCommand(event.CommentBody); !ok {
			writeJSON(w, http.StatusAccepted, map[string]string{"status": "ignored_comment"})
			return
		}
	}

	if err := s.store.RecordWebhook(event, project, environment, severity); err != nil {
		http.Error(w, "failed to persist webhook state", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"status":      "accepted",
		"event":       fmt.Sprintf("%s.%s", event.EventName, event.Action),
		"project":     project,
		"environment": environment,
		"missing":     parsed.MissingFields,
		"needsAI":     parsed.NeedsAIFallback,
	})
}

func defaultFieldAliases() parser.FieldAliases {
	return parser.FieldAliases{
		"project":          {"Project", "Service"},
		"environment":      {"Environment", "Env", "环境"},
		"time_range":       {"Time Range", "时间范围"},
		"identifier_type":  {"Identifier Type"},
		"identifier_value": {"Identifier Value"},
		"severity":         {"Severity"},
		"symptom":          {"Symptom", "Problem Description", "现象描述"},
		"extra_context":    {"Extra Context"},
	}
}

func parseInput(title, body, defaultProject string) parser.ParseInput {
	return parser.ParseInput{
		Title:                  title,
		Body:                   body,
		DefaultProject:         defaultProject,
		Aliases:                defaultFieldAliases(),
		AllowedEnvironments:    []string{"dev", "test", "prod"},
		AllowedIdentifierTypes: []string{"trace_id", "request_id", "user_id", "order_id", "none"},
	}
}

func (s *Server) handleApprovalDecision(w http.ResponseWriter, r *http.Request, approved bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "invalid approval id", http.StatusBadRequest)
		return
	}

	var req domain.ApprovalDecisionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Actor) == "" {
		req.Actor = "diagbot-ui"
	}

	var approval domain.ApprovalSummary
	if approved {
		approval, err = s.store.ApproveApproval(id, req.Actor, req.Note)
	} else {
		approval, err = s.store.RejectApproval(id, req.Actor, req.Note)
	}
	if err != nil {
		if err == store.ErrNotFound || err == store.ErrAlreadyDecided {
			http.Error(w, "approval not found or already decided", http.StatusNotFound)
			return
		}
		http.Error(w, "failed to persist approval decision", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, domain.ApprovalDecisionResponse{Approval: approval})
}

func (s *Server) handleFrontend(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		http.NotFound(w, r)
		return
	}
	s.frontend.ServeHTTP(w, r)
}

func (s *Server) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && strings.EqualFold(origin, s.cfg.FrontendOrigin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-GitHub-Event, X-GitHub-Delivery, X-Hub-Signature-256")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

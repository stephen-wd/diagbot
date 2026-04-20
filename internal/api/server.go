package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"git.y9i.net/tools/diagbot/internal/ai"
	"git.y9i.net/tools/diagbot/internal/artifacts"
	"git.y9i.net/tools/diagbot/internal/auth"
	"git.y9i.net/tools/diagbot/internal/authz"
	"git.y9i.net/tools/diagbot/internal/config"
	"git.y9i.net/tools/diagbot/internal/diagnostics"
	"git.y9i.net/tools/diagbot/internal/domain"
	gh "git.y9i.net/tools/diagbot/internal/github"
	"git.y9i.net/tools/diagbot/internal/parser"
	"git.y9i.net/tools/diagbot/internal/service"
	"git.y9i.net/tools/diagbot/internal/store"
	"git.y9i.net/tools/diagbot/internal/ui"
)

type Server struct {
	cfg        config.Runtime
	app        *config.App
	store      store.Store
	github     gh.Client
	logs       diagnostics.QueryClient
	fallback   parser.FallbackParser
	artifacts  *artifacts.Store
	mux        *http.ServeMux
	frontend   http.Handler
	sessions   *auth.SessionManager
	googleAuth workspaceAuthClient
	authorizer *authz.Authorizer
}

type viewerContextKey struct{}

type workspaceAuthClient interface {
	Enabled() bool
	AuthCodeURL(state, nonce string) string
	Exchange(ctx context.Context, code string) (auth.GoogleIdentity, error)
}

// Artifacts returns the artifact store, or nil when artifact persistence is
// disabled. Exposed so callers (notably the main binary) can run retention
// cleanup against the same store without reconstructing it.
func (s *Server) Artifacts() *artifacts.Store {
	return s.artifacts
}

func NewServer(cfg config.Runtime, app *config.App, sstore store.Store, githubClient gh.Client) *Server {
	if githubClient == nil {
		githubClient = gh.NoopClient{}
	}
	var loki diagnostics.QueryClient = diagnostics.NoopQueryClient{}
	if strings.TrimSpace(cfg.LokiBaseURL) != "" {
		if client, err := diagnostics.NewLokiClient(cfg.LokiBaseURL, cfg.LokiTenantID, cfg.LokiBearerToken); err == nil {
			loki = client
		}
	}

	sshFile := diagnostics.NewSSHFileClient()
	if app != nil {
		sshFile.SetAllowedCommands(app.Global.Security.AllowedCommands)
		if app.Global.Security.AuditLogEnabled {
			sshFile.SetAuditor(diagnostics.NewLogAuditor(log.Printf))
		}
	}

	sessions := auth.NewSessionManager(cfg.AuthSessionSecret, secureCookies(cfg))
	if sessions == nil && app != nil && app.AuthEnabled() {
		sessions = auth.NewEphemeralSessionManager(secureCookies(cfg))
		log.Printf("auth session secret not configured: using ephemeral session signing key")
	}

	s := &Server{
		cfg:      cfg,
		app:      app,
		store:    sstore,
		github:   githubClient,
		logs:     diagnostics.NewRoutingClient(loki, sshFile),
		mux:      http.NewServeMux(),
		frontend: ui.Handler(),
		sessions: sessions,
	}
	if app != nil {
		s.authorizer = app.Authorizer()
	}
	if (strings.TrimSpace(cfg.GoogleOAuthClientID) != "" || strings.TrimSpace(cfg.GoogleOAuthClientSecret) != "") &&
		(s.sessions == nil || strings.TrimSpace(cfg.PublicBaseURL) == "") {
		log.Printf("google workspace auth disabled: PUBLIC_BASE_URL and AUTH_SESSION_SECRET are required")
	}
	if app != nil {
		redirectURL := strings.TrimSpace(cfg.PublicBaseURL)
		if redirectURL != "" {
			redirectURL += "/auth/google/callback"
		}
		s.googleAuth = auth.NewGoogleWorkspaceAuth(
			cfg.GoogleOAuthClientID,
			cfg.GoogleOAuthClientSecret,
			redirectURL,
			app.Global.Security.GoogleWorkspace.HostedDomains,
		)
	}
	if strings.TrimSpace(cfg.ArtifactDir) != "" {
		if artifactStore, err := artifacts.New(cfg.ArtifactDir); err == nil {
			s.artifacts = artifactStore
		}
	}
	if app != nil && app.Global.Parsing.AIFallbackEnabled {
		fallback, err := ai.NewOpenAIParser(ai.OpenAIConfig{
			BaseURL:           cfg.AIBaseURL,
			APIKey:            cfg.AIAPIKey,
			Model:             cfg.AIModel,
			Timeout:           time.Duration(cfg.AITimeoutSeconds) * time.Second,
			ImageMaxCount:     cfg.AIImageMaxCount,
			ImageMaxBytes:     int64(cfg.AIImageMaxBytes),
			ImageFetchTimeout: time.Duration(cfg.AIImageFetchTimeout) * time.Second,
			GitHubToken:       cfg.GitHubToken,
		})
		if err == nil {
			s.fallback = fallback
		}
	}

	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.withCORS(s.withViewerAuth(s.mux))
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/v1/healthz", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/auth/me", s.handleAuthStatus)
	s.mux.HandleFunc("POST /api/v1/auth/login", s.handleSystemLogin)
	s.mux.HandleFunc("POST /api/v1/auth/logout", s.handleAPILogout)
	s.mux.HandleFunc("GET /auth/login", s.handleAuthLogin)
	s.mux.HandleFunc("GET /auth/logout", s.handleAuthLogout)
	s.mux.HandleFunc("GET /auth/google/callback", s.handleGoogleCallback)
	s.mux.HandleFunc("GET /api/v1/dashboard", s.handleDashboard)
	s.mux.HandleFunc("GET /api/v1/issues", s.handleIssues)
	s.mux.HandleFunc("GET /api/v1/issues/{org}/{repo}/{number}", s.handleIssueDetail)
	s.mux.HandleFunc("GET /api/v1/runs", s.handleRuns)
	s.mux.HandleFunc("GET /api/v1/approvals", s.handleApprovals)
	s.mux.HandleFunc("GET /api/v1/evidence", s.handleEvidence)
	s.mux.HandleFunc("GET /api/v1/evidence/{id}/artifact", s.handleEvidenceArtifact)
	s.mux.HandleFunc("POST /api/v1/parse/issue", s.handleParseIssue)
	s.mux.HandleFunc("POST /api/v1/diagnostics/preview", s.handleDiagnosticPreview)
	s.mux.HandleFunc("POST /api/v1/diagnostics/dry-run", s.handleDiagnosticDryRun)
	s.mux.HandleFunc("POST /api/v1/diagnostics/query", s.handleDiagnosticQuery)
	s.mux.HandleFunc("POST /api/v1/approvals/{id}/approve", s.handleApproveApproval)
	s.mux.HandleFunc("POST /api/v1/approvals/{id}/reject", s.handleRejectApproval)
	s.mux.HandleFunc("POST /api/v1/webhooks/github", s.handleGitHubWebhook)
	s.mux.HandleFunc("/", s.handleFrontend)
}

func (s *Server) withViewerAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.requiresViewerAuth(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		if viewer, ok := s.viewerFromRequest(r); ok {
			ctx := context.WithValue(r.Context(), viewerContextKey{}, viewer)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		if isAPIPath(r.URL.Path) {
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		http.Redirect(w, r, "/login?next="+url.QueryEscape(requestNextPath(r)), http.StatusFound)
	})
}

func (s *Server) requiresViewerAuth(path string) bool {
	if s == nil || s.app == nil || !s.app.AuthEnabled() {
		return false
	}
	return !isPublicPath(path)
}

func (s *Server) viewerFromRequest(r *http.Request) (config.ViewerConfig, bool) {
	if viewer, ok := s.viewerFromSession(r); ok {
		return viewer, true
	}
	return s.viewerFromBasicAuth(r)
}

func (s *Server) viewerFromSession(r *http.Request) (config.ViewerConfig, bool) {
	if s == nil || s.app == nil || s.sessions == nil {
		return config.ViewerConfig{}, false
	}
	session, ok := s.sessions.Viewer(r)
	if !ok {
		return config.ViewerConfig{}, false
	}
	return s.app.FindViewer(session.Username)
}

func (s *Server) viewerFromBasicAuth(r *http.Request) (config.ViewerConfig, bool) {
	if s == nil || s.app == nil {
		return config.ViewerConfig{}, false
	}
	username, password, ok := r.BasicAuth()
	if !ok {
		return config.ViewerConfig{}, false
	}
	return s.app.AuthenticateViewer(username, password)
}

func viewerFromContext(ctx context.Context) (config.ViewerConfig, bool) {
	viewer, ok := ctx.Value(viewerContextKey{}).(config.ViewerConfig)
	return viewer, ok
}

func (s *Server) currentViewer(r *http.Request) (config.ViewerConfig, bool) {
	if s == nil || s.app == nil || !s.app.AuthEnabled() {
		return config.ViewerConfig{AllowAll: true}, false
	}
	return viewerFromContext(r.Context())
}

func (s *Server) currentSubject(r *http.Request) (string, bool) {
	viewer, ok := s.currentViewer(r)
	if !ok {
		return "", false
	}
	subject := strings.TrimSpace(viewer.Username)
	return subject, subject != ""
}

func (s *Server) googleAuthEnabled() bool {
	return s != nil && s.googleAuth != nil && s.googleAuth.Enabled() && s.sessions != nil
}

func (s *Server) authProviders() domain.AuthProviders {
	return domain.AuthProviders{
		System: s != nil && s.app != nil && s.app.LocalLoginEnabled() && s.sessions != nil,
		Google: s.googleAuthEnabled(),
	}
}

func (s *Server) authStatus(r *http.Request) domain.AuthStatusResponse {
	status := domain.AuthStatusResponse{
		Providers: s.authProviders(),
	}
	viewer, ok := s.viewerFromRequest(r)
	if !ok {
		return status
	}
	status.Authenticated = true
	status.Username = strings.TrimSpace(viewer.Username)
	return status
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.authStatus(r))
}

func (s *Server) handleSystemLogin(w http.ResponseWriter, r *http.Request) {
	if s == nil || s.app == nil || !s.app.LocalLoginEnabled() || s.sessions == nil {
		http.Error(w, "system login not configured", http.StatusServiceUnavailable)
		return
	}

	var req domain.SystemLoginRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}

	viewer, ok := s.app.AuthenticateViewer(req.Username, req.Password)
	if !ok {
		http.Error(w, "invalid username or password", http.StatusUnauthorized)
		return
	}
	if err := s.sessions.SetViewer(w, viewer.Username); err != nil {
		http.Error(w, "failed to create session", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, domain.AuthStatusResponse{
		Authenticated: true,
		Username:      viewer.Username,
		Providers:     s.authProviders(),
	})
}

func (s *Server) handleAPILogout(w http.ResponseWriter, _ *http.Request) {
	if s.sessions != nil {
		s.sessions.ClearViewer(w)
		s.sessions.ClearOAuthState(w)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if !s.googleAuthEnabled() {
		http.Error(w, "google workspace login not configured", http.StatusServiceUnavailable)
		return
	}
	if viewer, ok := s.viewerFromSession(r); ok && strings.TrimSpace(viewer.Username) != "" {
		http.Redirect(w, r, safeNextPath(r.URL.Query().Get("next")), http.StatusFound)
		return
	}

	state, err := s.sessions.SetOAuthState(w, r.URL.Query().Get("next"))
	if err != nil {
		http.Error(w, "failed to initialize login", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, s.googleAuth.AuthCodeURL(state.State, state.Nonce), http.StatusFound)
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if s.sessions != nil {
		s.sessions.ClearViewer(w)
		s.sessions.ClearOAuthState(w)
	}
	http.Redirect(w, r, "/login", http.StatusFound)
}

func (s *Server) handleGoogleCallback(w http.ResponseWriter, r *http.Request) {
	if !s.googleAuthEnabled() {
		http.Error(w, "google workspace login not configured", http.StatusServiceUnavailable)
		return
	}
	state, ok := s.sessions.OAuthState(r)
	s.sessions.ClearOAuthState(w)
	if !ok || state.State != strings.TrimSpace(r.URL.Query().Get("state")) {
		http.Error(w, "invalid oauth state", http.StatusBadRequest)
		return
	}
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" {
		http.Error(w, "missing oauth code", http.StatusBadRequest)
		return
	}

	identity, err := s.googleAuth.Exchange(r.Context(), code)
	if err != nil {
		http.Error(w, "google workspace login failed", http.StatusBadGateway)
		return
	}
	if identity.Nonce != state.Nonce {
		http.Error(w, "invalid oauth nonce", http.StatusBadRequest)
		return
	}

	viewer, ok := s.app.FindViewer(identity.Email)
	if !ok {
		http.Error(w, "workspace account is not authorized", http.StatusForbidden)
		return
	}
	if err := s.sessions.SetViewer(w, viewer.Username); err != nil {
		http.Error(w, "failed to create session", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, safeNextPath(state.Next), http.StatusFound)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, domain.HealthResponse{Status: "ok"})
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	dashboard := s.store.Dashboard()
	issues := s.filterIssuesForRequest(r, dashboard.Issues)
	runs := s.filterRunsForRequest(r, dashboard.Runs)
	approvals := s.filterApprovalsForRequest(r, dashboard.Approvals)
	recent := s.filterRecentForRequest(r, dashboard.Recent)
	summary := s.app.Summary()
	if subject, ok := s.currentSubject(r); ok {
		summary = s.app.VisibleSummaryForSubject(subject)
	}
	dashboard.Config.Organizations = summary.Organizations
	dashboard.Config.Repositories = summary.Repositories
	dashboard.Config.Projects = summary.Projects
	dashboard.Config.LogSources = summary.LogSources
	dashboard.Issues = s.hydrateIssueEvidenceCounts(issues)
	dashboard.Runs = runs
	dashboard.Approvals = approvals
	dashboard.Recent = recent
	dashboard.Stats.Repositories = summary.Repositories
	dashboard.Stats.OpenIssues = len(dashboard.Issues)
	dashboard.Stats.AwaitingApprovals = 0
	dashboard.Stats.QueuedRuns = 0
	for _, approval := range dashboard.Approvals {
		if approval.Status == "pending" {
			dashboard.Stats.AwaitingApprovals++
		}
	}
	for _, run := range dashboard.Runs {
		if run.Status == "queued" || run.Status == "blocked" || run.Status == "running" {
			dashboard.Stats.QueuedRuns++
		}
	}
	writeJSON(w, http.StatusOK, dashboard)
}

func (s *Server) handleIssues(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.hydrateIssueEvidenceCounts(s.filterIssuesForRequest(r, s.store.Issues())))
}

// hydrateIssueEvidenceCounts fills EvidenceCount on each summary by consulting
// the evidence store. Intentionally computed at read time; evidence writes
// don't have to touch issue records.
func (s *Server) hydrateIssueEvidenceCounts(issues []domain.IssueSummary) []domain.IssueSummary {
	if len(issues) == 0 {
		return issues
	}
	counts := make(map[string]int)
	for _, ev := range s.store.Evidence() {
		counts[ev.IssueRef]++
	}
	for i := range issues {
		issues[i].EvidenceCount = counts[issues[i].Reference()]
	}
	return issues
}

func (s *Server) filterIssuesForRequest(r *http.Request, issues []domain.IssueSummary) []domain.IssueSummary {
	subject, ok := s.currentSubject(r)
	if !ok {
		return issues
	}
	filtered := make([]domain.IssueSummary, 0, len(issues))
	for _, issue := range issues {
		if s.allows(subject, authz.ActionIssueRead, issue.Org, issue.Repo, issue.Project) {
			filtered = append(filtered, issue)
		}
	}
	return filtered
}

func (s *Server) canViewIssue(r *http.Request, issue domain.IssueSummary) bool {
	subject, ok := s.currentSubject(r)
	if !ok {
		return true
	}
	return s.allows(subject, authz.ActionIssueRead, issue.Org, issue.Repo, issue.Project)
}

func (s *Server) canAccessIssueRef(r *http.Request, issueRef, action string) bool {
	if strings.TrimSpace(issueRef) == "" {
		return false
	}
	subject, ok := s.currentSubject(r)
	if !ok {
		return true
	}
	issue, ok := issueFromRef(s.store, issueRef)
	if !ok {
		return false
	}
	return s.allows(subject, action, issue.Org, issue.Repo, issue.Project)
}

func (s *Server) filterRunsForRequest(r *http.Request, runs []domain.RunSummary) []domain.RunSummary {
	subject, ok := s.currentSubject(r)
	if !ok {
		return runs
	}
	filtered := make([]domain.RunSummary, 0, len(runs))
	for _, run := range runs {
		if s.canAccessIssueRefWithSubject(subject, run.IssueRef, authz.ActionRunRead) {
			filtered = append(filtered, run)
		}
	}
	return filtered
}

func (s *Server) filterApprovalsForRequest(r *http.Request, approvals []domain.ApprovalSummary) []domain.ApprovalSummary {
	subject, ok := s.currentSubject(r)
	if !ok {
		return approvals
	}
	filtered := make([]domain.ApprovalSummary, 0, len(approvals))
	for _, approval := range approvals {
		if s.canAccessIssueRefWithSubject(subject, approval.IssueRef, authz.ActionApprovalRead) {
			filtered = append(filtered, approval)
		}
	}
	return filtered
}

func (s *Server) filterEvidenceForRequest(r *http.Request, evidence []domain.EvidenceSummary) []domain.EvidenceSummary {
	subject, ok := s.currentSubject(r)
	if !ok {
		return evidence
	}
	filtered := make([]domain.EvidenceSummary, 0, len(evidence))
	for _, item := range evidence {
		if s.canAccessIssueRefWithSubject(subject, item.IssueRef, authz.ActionEvidenceRead) {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func (s *Server) filterRecentForRequest(r *http.Request, recent []domain.WebhookEventView) []domain.WebhookEventView {
	subject, ok := s.currentSubject(r)
	if !ok {
		return recent
	}
	filtered := make([]domain.WebhookEventView, 0, len(recent))
	for _, event := range recent {
		if s.canAccessIssueRefWithSubject(subject, event.IssueRef, authz.ActionIssueRead) {
			filtered = append(filtered, event)
		}
	}
	return filtered
}

func (s *Server) canAccessIssueRefWithSubject(subject, issueRef, action string) bool {
	if strings.TrimSpace(issueRef) == "" {
		return false
	}
	issue, ok := issueFromRef(s.store, issueRef)
	if !ok {
		return false
	}
	return s.allows(subject, action, issue.Org, issue.Repo, issue.Project)
}

func (s *Server) allows(subject, action, org, repo, project string) bool {
	if s == nil || s.app == nil || s.authorizer == nil {
		return true
	}
	return s.authorizer.Allows(subject, action, s.app.AccessResource(org, repo, project))
}

func (s *Server) authorizeRepoAccess(w http.ResponseWriter, r *http.Request, org, repo, project string) bool {
	subject, ok := s.currentSubject(r)
	if !ok {
		return true
	}
	if s.allows(subject, authz.ActionDiagnosticRun, org, repo, project) {
		return true
	}
	http.Error(w, "forbidden", http.StatusForbidden)
	return false
}

func (s *Server) handleIssueDetail(w http.ResponseWriter, r *http.Request) {
	number, err := strconv.ParseInt(r.PathValue("number"), 10, 64)
	if err != nil || number <= 0 {
		http.Error(w, "invalid issue number", http.StatusBadRequest)
		return
	}
	org := strings.TrimSpace(r.PathValue("org"))
	repo := strings.TrimSpace(r.PathValue("repo"))
	issue, ok := s.store.FindIssue(org, repo, number)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if !s.canViewIssue(r, issue) {
		http.NotFound(w, r)
		return
	}
	evidence := s.hydrateEvidenceLinks(s.store.EvidenceByIssue(issue.Reference()))
	if evidence == nil {
		evidence = []domain.EvidenceSummary{}
	}
	writeJSON(w, http.StatusOK, domain.IssueDetailResponse{
		Issue:     issue,
		Evidence:  evidence,
		SystemURL: s.issueSystemURL(issue),
	})
}

func (s *Server) handleRuns(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.filterRunsForRequest(r, s.store.Runs()))
}

func (s *Server) handleApprovals(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.filterApprovalsForRequest(r, s.store.Approvals()))
}

func (s *Server) handleEvidence(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.hydrateEvidenceLinks(s.filterEvidenceForRequest(r, s.store.Evidence())))
}

func (s *Server) handleEvidenceArtifact(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "invalid evidence id", http.StatusBadRequest)
		return
	}
	if s.artifacts == nil {
		http.Error(w, "artifact storage not configured", http.StatusServiceUnavailable)
		return
	}
	evidence, ok := s.store.FindEvidence(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if !s.canAccessIssueRef(r, evidence.IssueRef, authz.ActionArtifactRead) {
		http.NotFound(w, r)
		return
	}
	if strings.TrimSpace(evidence.ArtifactPath) == "" {
		http.NotFound(w, r)
		return
	}
	artifactPath, err := s.artifacts.Resolve(evidence.ArtifactPath)
	if err != nil {
		http.Error(w, "artifact not available", http.StatusGone)
		return
	}
	if _, err := os.Stat(artifactPath); err != nil {
		http.Error(w, "artifact not available", http.StatusGone)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	http.ServeFile(w, r, artifactPath)
}

func (s *Server) handleParseIssue(w http.ResponseWriter, r *http.Request) {
	var req domain.ParseIssueRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}

	result := parser.Resolve(r.Context(), s.parseInput(req.Org, req.Repo, req.Title, req.Body, req.CommentItems, req.ImageURLs, req.DefaultProject, parseReferenceTime(req.CreatedAt)), s.fallback)
	writeJSON(w, http.StatusOK, domain.ParseIssueResponse{Result: result})
}

func (s *Server) handleDiagnosticPreview(w http.ResponseWriter, r *http.Request) {
	var req domain.DiagnosticPreviewRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Org) != "" && strings.TrimSpace(req.Repo) != "" && !s.authorizeRepoAccess(w, r, req.Org, req.Repo, req.DefaultProject) {
		return
	}

	referenceTime := parseReferenceTime(req.CreatedAt)
	parsed := parser.Resolve(r.Context(), s.parseInput(req.Org, req.Repo, req.Title, req.Body, req.CommentItems, req.ImageURLs, req.DefaultProject, referenceTime), s.fallback)
	response := domain.DiagnosticPreviewResponse{
		Project:                parsed.Fields.Project,
		Environment:            parsed.Fields.Environment,
		IssueType:              parsed.IssueType,
		NeedsDiagnosticContext: parsed.NeedsDiagnosticContext,
		MissingFields:          parsed.MissingFields,
		DefaultsApplied:        parsed.DefaultsApplied,
		FollowUp:               parser.MissingFieldPrompts(parsed.MissingFields),
		NeedsAIFallback:        parsed.NeedsAIFallback,
	}
	if !parsed.NeedsDiagnosticContext {
		writeJSON(w, http.StatusOK, response)
		return
	}
	if len(parsed.MissingFields) > 0 {
		writeJSON(w, http.StatusOK, response)
		return
	}

	plan, err := diagnostics.BuildPlan(s.app, parsed, referenceTime)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	response.SourceRef = plan.SourceRef
	response.SourceType = plan.SourceType
	response.Targets = append([]string(nil), plan.Hosts...)
	response.LogPaths = append([]string(nil), plan.LogPaths...)
	response.Query = plan.Query
	response.StartAt = plan.StartAt.Format(time.RFC3339)
	response.EndAt = plan.EndAt.Format(time.RFC3339)
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleDiagnosticDryRun(w http.ResponseWriter, r *http.Request) {
	var req domain.DiagnosticDryRunRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Org) != "" && strings.TrimSpace(req.Repo) != "" && !s.authorizeRepoAccess(w, r, req.Org, req.Repo, req.DefaultProject) {
		return
	}

	referenceTime := parseReferenceTime(req.CreatedAt)
	parsed := parser.Resolve(r.Context(), s.parseInput(req.Org, req.Repo, req.Title, req.Body, req.CommentItems, req.ImageURLs, req.DefaultProject, referenceTime), s.fallback)
	response := domain.DiagnosticDryRunResponse{
		Action:    "needs_info",
		Writeback: false,
		Preview: domain.DiagnosticPreviewResponse{
			Project:                parsed.Fields.Project,
			Environment:            parsed.Fields.Environment,
			IssueType:              parsed.IssueType,
			NeedsDiagnosticContext: parsed.NeedsDiagnosticContext,
			MissingFields:          parsed.MissingFields,
			DefaultsApplied:        parsed.DefaultsApplied,
			FollowUp:               parser.MissingFieldPrompts(parsed.MissingFields),
			NeedsAIFallback:        parsed.NeedsAIFallback,
		},
	}

	switch {
	case !parsed.NeedsDiagnosticContext:
		response.Action = "skip_diagnostics"
		response.Reason = "issue does not require runtime diagnostics"
		writeJSON(w, http.StatusOK, response)
		return
	case len(parsed.MissingFields) > 0:
		response.Action = "needs_info"
		response.Reason = "missing required diagnostic context"
		writeJSON(w, http.StatusOK, response)
		return
	}

	plan, err := diagnostics.BuildPlan(s.app, parsed, referenceTime)
	if err != nil {
		response.Action = "no_route"
		response.Reason = err.Error()
		writeJSON(w, http.StatusOK, response)
		return
	}

	response.Action = "ready_to_collect"
	response.Preview.SourceRef = plan.SourceRef
	response.Preview.SourceType = plan.SourceType
	response.Preview.Targets = append([]string(nil), plan.Hosts...)
	response.Preview.LogPaths = append([]string(nil), plan.LogPaths...)
	response.Preview.Query = plan.Query
	response.Preview.StartAt = plan.StartAt.Format(time.RFC3339)
	response.Preview.EndAt = plan.EndAt.Format(time.RFC3339)
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleDiagnosticQuery(w http.ResponseWriter, r *http.Request) {
	var req domain.DiagnosticQueryRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Org) != "" && strings.TrimSpace(req.Repo) != "" && !s.authorizeRepoAccess(w, r, req.Org, req.Repo, req.DefaultProject) {
		return
	}

	referenceTime := parseReferenceTime(req.CreatedAt)
	parsed := parser.Resolve(r.Context(), s.parseInput(req.Org, req.Repo, req.Title, req.Body, req.CommentItems, req.ImageURLs, req.DefaultProject, referenceTime), s.fallback)
	preview := domain.DiagnosticPreviewResponse{
		Project:                parsed.Fields.Project,
		Environment:            parsed.Fields.Environment,
		IssueType:              parsed.IssueType,
		NeedsDiagnosticContext: parsed.NeedsDiagnosticContext,
		MissingFields:          parsed.MissingFields,
		DefaultsApplied:        parsed.DefaultsApplied,
		FollowUp:               parser.MissingFieldPrompts(parsed.MissingFields),
		NeedsAIFallback:        parsed.NeedsAIFallback,
	}
	if !parsed.NeedsDiagnosticContext {
		http.Error(w, "issue does not require diagnostics", http.StatusConflict)
		return
	}
	if len(parsed.MissingFields) > 0 {
		http.Error(w, "diagnostic query requires a complete parse result", http.StatusBadRequest)
		return
	}

	plan, err := diagnostics.BuildPlan(s.app, parsed, referenceTime)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	preview.SourceRef = plan.SourceRef
	preview.SourceType = plan.SourceType
	preview.Targets = append([]string(nil), plan.Hosts...)
	preview.LogPaths = append([]string(nil), plan.LogPaths...)
	preview.Query = plan.Query
	preview.StartAt = plan.StartAt.Format(time.RFC3339)
	preview.EndAt = plan.EndAt.Format(time.RFC3339)

	queryCtx := r.Context()
	cancel := func() {}
	if plan.Timeout > 0 {
		queryCtx, cancel = context.WithTimeout(r.Context(), plan.Timeout)
	}
	defer cancel()

	result, err := s.logs.Query(queryCtx, plan)
	if err != nil {
		if err == diagnostics.ErrQueryClientNotConfigured {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	evidence := domain.EvidenceSummary{
		IssueRef:    issueRefFromParts(req.Org, req.Repo, req.IssueNumber),
		SourceRef:   plan.SourceRef,
		SourceType:  plan.SourceType,
		Query:       plan.Query,
		StartAt:     plan.StartAt.Format(time.RFC3339),
		EndAt:       plan.EndAt.Format(time.RFC3339),
		LineCount:   result.LineCount,
		SampleLines: result.SampleLines,
		Truncated:   result.Truncated,
		Status:      "success",
		CapturedAt:  time.Now().Format(time.RFC3339),
	}
	if s.artifacts != nil {
		capturedAt, _ := time.Parse(time.RFC3339, evidence.CapturedAt)
		if artifactPath, artifactSize, err := s.artifacts.Save(evidence.IssueRef, plan.SourceRef, result.Lines, capturedAt); err == nil {
			evidence.ArtifactPath = artifactPath
			evidence.ArtifactSize = artifactSize
		}
	}
	evidence.Summary, evidence.Findings, evidence.NextSteps = diagnostics.AnalyzeEvidence(parsed, result)

	saved, err := s.store.SaveEvidence(evidence)
	if err != nil {
		http.Error(w, "failed to persist evidence summary", http.StatusInternalServerError)
		return
	}
	saved = s.hydrateEvidenceLinks([]domain.EvidenceSummary{saved})[0]

	writeJSON(w, http.StatusOK, domain.DiagnosticQueryResponse{
		Preview:  preview,
		Evidence: saved,
	})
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

	webhookComments := []domain.IssueCommentInput(nil)
	if strings.TrimSpace(event.CommentBody) != "" {
		webhookComments = append(webhookComments, domain.IssueCommentInput{
			AuthorLogin:       event.CommentAuthorLogin,
			AuthorAssociation: event.CommentAuthorAssociation,
			CreatedAt:         event.CommentCreatedAt,
			UpdatedAt:         event.CommentUpdatedAt,
			Body:              event.CommentBody,
		})
	}
	parsed := parser.Resolve(r.Context(), s.parseInput(event.OrgName, event.RepoName, event.Title, event.Body, webhookComments, nil, "", issueReferenceTime(event)), s.fallback)
	if !parsed.NeedsDiagnosticContext {
		writeJSON(w, http.StatusAccepted, map[string]any{
			"status":    "ignored_non_diagnostic",
			"issueType": parsed.IssueType,
		})
		return
	}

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

	commentCommand, hasCommentCommand := service.ExtractDiagCommand(event.CommentBody)

	intake := deriveIntakeState(parsed, environment)
	if err := s.store.RecordWebhook(event, project, environment, severity, intake); err != nil {
		if err == store.ErrDuplicateDelivery {
			writeJSON(w, http.StatusAccepted, map[string]any{
				"status":   "duplicate_delivery",
				"event":    fmt.Sprintf("%s.%s", event.EventName, event.Action),
				"delivery": event.DeliveryID,
			})
			return
		}
		http.Error(w, "failed to persist webhook state", http.StatusInternalServerError)
		return
	}
	if issue, ok := s.store.FindIssue(event.OrgName, event.RepoName, event.IssueNumber); ok {
		s.syncIssueToGitHub(r.Context(), gh.IssueReference{
			InstallationID: event.InstallationID,
			Owner:          event.OrgName,
			Repo:           event.RepoName,
			Number:         event.IssueNumber,
		}, issue, parsed)
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"status":      "accepted",
		"event":       fmt.Sprintf("%s.%s", event.EventName, event.Action),
		"project":     project,
		"environment": environment,
		"missing":     parsed.MissingFields,
		"needsAI":     parsed.NeedsAIFallback,
		"commentCommand": func() string {
			if hasCommentCommand {
				return commentCommand
			}
			return ""
		}(),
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

func (s *Server) parseInput(org, repo, title, body string, commentItems []domain.IssueCommentInput, imageURLs []string, defaultProject string, referenceTime time.Time) parser.ParseInput {
	aliases := defaultFieldAliases()
	project := defaultProject
	allowedEnvironments := []string{"dev", "test", "prod"}
	defaultSeverity := "sev3"
	defaultTimeRanges := map[string]string{"default": "2h"}
	requireEnvironment := len(allowedEnvironments) > 1
	requireTimeRange := false
	requireIdentifierOrSymptom := true
	nonDiagnosticTitlePrefixes := []string(nil)
	nonDiagnosticKeywords := []string(nil)

	if repoCfg, ok := s.app.FindRepo(org, repo); ok {
		if strings.TrimSpace(repoCfg.DefaultProject) != "" {
			project = repoCfg.DefaultProject
		}
		nonDiagnosticTitlePrefixes = append(nonDiagnosticTitlePrefixes, repoCfg.IssueRouting.NonDiagnosticTitlePrefixes...)
		nonDiagnosticKeywords = append(nonDiagnosticKeywords, repoCfg.IssueRouting.NonDiagnosticKeywords...)
		if len(repoCfg.IssueForm.FieldAliases) > 0 {
			aliases = mergeAliases(aliases, repoCfg.IssueForm.FieldAliases)
		}
		if envs := s.app.AllowedEnvironments(project); len(envs) > 0 {
			allowedEnvironments = envs
		}
	}
	if strings.TrimSpace(project) == "" {
		project = repo
	}
	preferAIFirst := false
	if s.app != nil {
		preferAIFirst = strings.EqualFold(s.app.Global.Parsing.Mode, "ai_first")
	}
	if defaults, requirements, ok := s.app.ProjectParseConfig(project); ok {
		if strings.TrimSpace(defaults.Severity) != "" {
			defaultSeverity = defaults.Severity
		}
		if len(defaults.TimeRanges) > 0 {
			defaultTimeRanges = defaults.TimeRanges
		}
		requireEnvironment = requirements.RequireEnvironment
		requireTimeRange = requirements.RequireTimeRange
		requireIdentifierOrSymptom = requirements.RequireIdentifierOrSymptom
	} else {
		requireEnvironment = len(allowedEnvironments) > 1
	}
	if referenceTime.IsZero() {
		referenceTime = time.Now()
	}
	normalizedComments := normalizeCommentInputs(commentItems)
	collectedImageURLs := collectImageURLs(body, normalizedComments, imageURLs)

	return parser.ParseInput{
		Org:                        org,
		Repo:                       repo,
		Title:                      title,
		Body:                       body,
		Comments:                   normalizedComments,
		ImageURLs:                  collectedImageURLs,
		DefaultProject:             project,
		DefaultSeverity:            defaultSeverity,
		DefaultTimeRanges:          defaultTimeRanges,
		ReferenceTime:              referenceTime,
		PreferAIFirst:              preferAIFirst,
		RequireEnvironment:         requireEnvironment,
		RequireTimeRange:           requireTimeRange,
		RequireIdentifierOrSymptom: requireIdentifierOrSymptom,
		Aliases:                    aliases,
		NonDiagnosticTitlePrefixes: nonDiagnosticTitlePrefixes,
		NonDiagnosticKeywords:      nonDiagnosticKeywords,
		AllowedEnvironments:        allowedEnvironments,
		AllowedIdentifierTypes:     []string{"trace_id", "request_id", "user_id", "order_id", "none"},
	}
}

func collectImageURLs(body string, comments []domain.IssueCommentInput, explicit []string) []string {
	values := append([]string(nil), explicit...)
	values = append(values, parser.ExtractImageURLs(body)...)
	for _, comment := range comments {
		values = append(values, parser.ExtractImageURLs(comment.Body)...)
	}
	values = dedupeStrings(values)
	if len(values) > 3 {
		return values[:3]
	}
	return values
}

func normalizeCommentInputs(structured []domain.IssueCommentInput) []domain.IssueCommentInput {
	var comments []domain.IssueCommentInput
	for _, comment := range structured {
		comment.Body = strings.TrimSpace(comment.Body)
		if comment.Body == "" {
			continue
		}
		comment.AuthorLogin = strings.TrimSpace(comment.AuthorLogin)
		comment.AuthorAssociation = strings.TrimSpace(comment.AuthorAssociation)
		comment.CreatedAt = strings.TrimSpace(comment.CreatedAt)
		comment.UpdatedAt = strings.TrimSpace(comment.UpdatedAt)
		comments = append(comments, comment)
	}
	return dedupeCommentInputs(comments)
}

func dedupeCommentInputs(values []domain.IssueCommentInput) []domain.IssueCommentInput {
	var comments []domain.IssueCommentInput
	seen := make(map[string]struct{}, len(values))
	for _, comment := range values {
		key := strings.Join([]string{
			comment.AuthorLogin,
			comment.AuthorAssociation,
			comment.CreatedAt,
			comment.UpdatedAt,
			comment.Body,
		}, "\x00")
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		comments = append(comments, comment)
	}
	return comments
}

func dedupeStrings(values []string) []string {
	var result []string
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if slicesContains(result, value) {
			continue
		}
		result = append(result, value)
	}
	return result
}

func mergeAliases(base parser.FieldAliases, overrides map[string][]string) parser.FieldAliases {
	merged := make(parser.FieldAliases, len(base)+len(overrides))
	for key, values := range base {
		merged[key] = append([]string(nil), values...)
	}
	for key, values := range overrides {
		merged[key] = append([]string(nil), values...)
	}
	return merged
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

	viewer, viewerAuthenticated := s.currentViewer(r)
	if viewerAuthenticated {
		req.Actor = viewer.Username
	} else if strings.TrimSpace(req.Actor) == "" {
		req.Actor = "diagbot-ui"
	}

	for _, approval := range s.store.Approvals() {
		if approval.ID == id && !s.canAccessIssueRef(r, approval.IssueRef, authz.ActionApprovalRead) {
			http.NotFound(w, r)
			return
		}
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

	if issue, ok := issueFromRef(s.store, approval.IssueRef); ok {
		s.syncIssueToGitHub(r.Context(), gh.IssueReference{
			InstallationID: issue.InstallationID,
			Owner:          issue.Org,
			Repo:           issue.Repo,
			Number:         issue.Number,
		}, issue, domain.ParseResult{})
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
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-GitHub-Event, X-GitHub-Delivery, X-Hub-Signature-256")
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

func isPublicPath(path string) bool {
	switch path {
	case "/api/v1/healthz",
		"/api/v1/auth/me",
		"/api/v1/auth/login",
		"/api/v1/auth/logout",
		"/api/v1/webhooks/github",
		"/auth/login",
		"/auth/logout",
		"/auth/google/callback",
		"/login":
		return true
	default:
		return false
	}
}

func isAPIPath(path string) bool {
	return strings.HasPrefix(path, "/api/")
}

func requestNextPath(r *http.Request) string {
	if r == nil || r.URL == nil {
		return "/issues"
	}
	if value := strings.TrimSpace(r.URL.RequestURI()); value != "" {
		return safeNextPath(value)
	}
	return "/issues"
}

func safeNextPath(nextPath string) string {
	nextPath = strings.TrimSpace(nextPath)
	if nextPath == "" || !strings.HasPrefix(nextPath, "/") || strings.HasPrefix(nextPath, "//") {
		return "/issues"
	}
	return nextPath
}

func secureCookies(cfg config.Runtime) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(cfg.PublicBaseURL)), "https://")
}

func deriveIntakeState(parsed domain.ParseResult, environment string) store.IntakeState {
	if len(parsed.MissingFields) > 0 {
		return store.IntakeState{
			IssueStatus:    "needs_info",
			RunStatus:      "blocked",
			ApprovalStatus: "not_required",
		}
	}
	if strings.EqualFold(environment, "prod") {
		return store.IntakeState{
			IssueStatus:    "collecting",
			RunStatus:      "queued",
			ApprovalStatus: "pending",
			NeedsApproval:  true,
		}
	}
	return store.IntakeState{
		IssueStatus:    "collecting",
		RunStatus:      "queued",
		ApprovalStatus: "not_required",
	}
}

func (s *Server) syncIssueToGitHub(ctx context.Context, ref gh.IssueReference, issue domain.IssueSummary, parsed domain.ParseResult) {
	if s.github == nil || s.app == nil {
		return
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	statusLabel := labelForIssueStatus(s.app.Global.GitHub.Labels, issue.Status)
	if err := s.github.SetDiagLabel(timeoutCtx, ref, allDiagLabels(s.app.Global.GitHub.Labels), statusLabel); err != nil {
		return
	}

	evidence := s.hydrateEvidenceLinks(s.store.EvidenceByIssue(issue.Reference()))
	comment := s.renderSummaryComment(s.app.Global.GitHub.BotCommentMarker, issue, parsed, evidence)
	s.github.UpsertIssueSummaryComment(timeoutCtx, ref, s.app.Global.GitHub.BotCommentMarker, comment)
}

func labelForIssueStatus(labels config.GitHubLabels, status string) string {
	switch status {
	case "needs_info":
		return labels.NeedsInfo
	case "collecting":
		return labels.Collecting
	case "analyzed":
		return labels.Analyzed
	case "manual_review":
		return labels.ManualReview
	case "failed":
		return labels.Failed
	case "awaiting_approval":
		if strings.TrimSpace(labels.ManualReview) != "" {
			return labels.ManualReview
		}
		return labels.Pending
	default:
		return labels.Pending
	}
}

func allDiagLabels(labels config.GitHubLabels) []string {
	values := []string{
		labels.Pending,
		labels.NeedsInfo,
		labels.Collecting,
		labels.Analyzed,
		labels.ManualReview,
		labels.Failed,
	}
	seen := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if slicesContains(seen, value) {
			continue
		}
		seen = append(seen, value)
	}
	return seen
}

func (s *Server) renderSummaryComment(marker string, issue domain.IssueSummary, parsed domain.ParseResult, evidence []domain.EvidenceSummary) string {
	lines := []string{
		"## DiagBot Summary",
		"",
		"Status: `" + issue.Status + "`",
	}
	if parsed.IssueType != "" {
		lines = append(lines, "Issue Type: `"+parsed.IssueType+"`")
	}
	lines = append(lines,
		"",
		"- project: `"+issue.Project+"`",
		"- environment: `"+issue.Environment+"`",
		"- severity: `"+issue.Severity+"`",
		"- opened_by: `"+issue.OpenedBy+"`",
	)
	if s.store != nil && s.store.HasPendingApproval(issue.Reference()) {
		lines = append(lines, "- restricted_access_review: `pending`")
	}
	if parsed.Fields.TimeRangeRaw != "" {
		lines = append(lines, "- time_range: `"+parsed.Fields.TimeRangeRaw+"`")
	}
	if parsed.Fields.IdentifierType != "" {
		identifier := parsed.Fields.IdentifierType
		if parsed.Fields.IdentifierValue != "" {
			identifier += "=" + parsed.Fields.IdentifierValue
		}
		lines = append(lines, "- identifier: `"+identifier+"`")
	}
	if parsed.Fields.Symptom != "" {
		lines = append(lines, "", "### Symptom", parsed.Fields.Symptom)
	}
	if len(parsed.MissingFields) > 0 {
		lines = append(lines, "", "### Missing Fields", "- "+strings.Join(parsed.MissingFields, "\n- "))
		if prompts := parser.MissingFieldPrompts(parsed.MissingFields); len(prompts) > 0 {
			lines = append(lines, "", "### Follow Up", "- "+strings.Join(prompts, "\n- "))
		}
	}
	if len(parsed.DefaultsApplied) > 0 {
		lines = append(lines, "", "### Defaults Applied", "- "+strings.Join(parsed.DefaultsApplied, "\n- "))
	}
	if systemURL := s.issueSystemURL(issue); strings.TrimSpace(systemURL) != "" && strings.TrimSpace(s.cfg.PublicBaseURL) != "" {
		lines = append(lines, "", "### System Link", systemURL)
	}
	if len(evidence) > 0 {
		latest := evidence[0]
		lines = append(lines, "", "### Latest Evidence",
			"- captured_at: `"+latest.CapturedAt+"`",
			"- source: `"+latest.SourceRef+"`",
			"- line_count: `"+strconv.Itoa(latest.LineCount)+"`",
		)
		if latest.ArtifactURL != "" && strings.TrimSpace(s.cfg.PublicBaseURL) != "" {
			lines = append(lines, "- artifact: "+latest.ArtifactURL)
		}
	}
	lines = append(lines, "", fmt.Sprintf("Parser confidence: `%.0f%%`", parsed.Confidence*100))
	if marker != "" {
		lines = append([]string{marker}, lines...)
	}
	return strings.Join(lines, "\n")
}

func (s *Server) hydrateEvidenceLinks(values []domain.EvidenceSummary) []domain.EvidenceSummary {
	if values == nil {
		return []domain.EvidenceSummary{}
	}
	for i := range values {
		if values[i].ID > 0 && strings.TrimSpace(values[i].ArtifactPath) != "" {
			path := "/api/v1/evidence/" + strconv.FormatInt(values[i].ID, 10) + "/artifact"
			if strings.TrimSpace(s.cfg.PublicBaseURL) != "" {
				values[i].ArtifactURL = s.cfg.PublicBaseURL + path
			} else {
				values[i].ArtifactURL = path
			}
		}
	}
	return values
}

func (s *Server) issueSystemURL(issue domain.IssueSummary) string {
	path := "/issues/" + url.PathEscape(issue.Org) + "/" + url.PathEscape(issue.Repo) + "/" + strconv.FormatInt(issue.Number, 10)
	if strings.TrimSpace(s.cfg.PublicBaseURL) == "" {
		return path
	}
	return s.cfg.PublicBaseURL + path
}

func issueFromRef(s store.Store, ref string) (domain.IssueSummary, bool) {
	parts := strings.Split(ref, "#")
	if len(parts) != 2 {
		return domain.IssueSummary{}, false
	}
	repoParts := strings.Split(parts[0], "/")
	if len(repoParts) != 2 {
		return domain.IssueSummary{}, false
	}
	number, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return domain.IssueSummary{}, false
	}
	return s.FindIssue(repoParts[0], repoParts[1], number)
}

func slicesContains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func issueRefFromParts(org, repo string, number int64) string {
	if strings.TrimSpace(org) == "" || strings.TrimSpace(repo) == "" || number <= 0 {
		return ""
	}
	return org + "/" + repo + "#" + strconv.FormatInt(number, 10)
}

func issueReferenceTime(event gh.WebhookEvent) time.Time {
	if strings.TrimSpace(event.IssueCreatedAt) == "" {
		return time.Now()
	}
	parsed, err := time.Parse(time.RFC3339, event.IssueCreatedAt)
	if err != nil {
		return time.Now()
	}
	return parsed
}

func parseReferenceTime(value string) time.Time {
	if strings.TrimSpace(value) == "" {
		return time.Now()
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Now()
	}
	return parsed
}

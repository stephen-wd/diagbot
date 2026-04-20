package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"git.y9i.net/tools/diagbot/internal/auth"
	"git.y9i.net/tools/diagbot/internal/authz"
	"git.y9i.net/tools/diagbot/internal/config"
	"git.y9i.net/tools/diagbot/internal/diagnostics"
	"git.y9i.net/tools/diagbot/internal/domain"
	gh "git.y9i.net/tools/diagbot/internal/github"
	"git.y9i.net/tools/diagbot/internal/parser"
	"git.y9i.net/tools/diagbot/internal/store"
)

type fakeGitHubClient struct {
	lastComment struct {
		marker string
		body   string
		ref    gh.IssueReference
	}
	lastLabel struct {
		label string
		ref   gh.IssueReference
	}
}

type fakeQueryClient struct {
	result diagnostics.QueryResult
	err    error
	plan   diagnostics.Plan
}

type fakeFallbackParser struct {
	result domain.ParseResult
	err    error
}

type fakeWorkspaceAuth struct {
	authURL  string
	identity auth.GoogleIdentity
	err      error
}

type fakeFallbackParserFunc func(context.Context, parser.ParseInput, domain.ParseResult) (domain.ParseResult, error)

func testViewerApp() *config.App {
	return &config.App{
		Global: config.GlobalConfig{
			Security: config.SecurityConfig{
				Viewers: []config.ViewerConfig{
					{
						Username: "admin",
						Password: "admin-secret",
						AllowAll: true,
					},
					{
						Username:        "order-reader",
						Password:        "reader-secret",
						AllowedProjects: []string{"order-service"},
					},
				},
			},
		},
		Repos: []config.RepoConfig{
			{Org: "acme", Repo: "order-service", Enabled: true, DefaultProject: "order-service"},
			{Org: "acme", Repo: "payment-service", Enabled: true, DefaultProject: "payment-service"},
		},
		Projects: []config.ProjectConfig{
			{
				Key:         "order-service",
				DisplayName: "Order Service",
				RepoBindings: []config.RepoBinding{
					{Org: "acme", Repo: "order-service", Mode: "primary"},
				},
				Environments: map[string]config.ProjectEnvironmentRef{
					"prod": {SourceRef: "ssh-order-prod"},
				},
			},
			{
				Key:         "payment-service",
				DisplayName: "Payment Service",
				RepoBindings: []config.RepoBinding{
					{Org: "acme", Repo: "payment-service", Mode: "primary"},
				},
				Environments: map[string]config.ProjectEnvironmentRef{
					"test": {SourceRef: "ssh-payment-test"},
				},
			},
		},
	}
}

func testMatrixViewerApp() *config.App {
	app := testViewerApp()
	app.Global.Security.Viewers = append(app.Global.Security.Viewers, config.ViewerConfig{
		Username: "matrix-reader",
		Password: "matrix-secret",
	})
	app.Global.Security.Roles = []config.SecurityRoleConfig{
		{
			Name:    "payment-reader",
			Actions: authz.ViewerActions(),
			Scopes: []config.SecurityScopeConfig{
				{Projects: []string{"payment-service"}},
			},
		},
	}
	app.Global.Security.Bindings = []config.SecurityBindingConfig{
		{
			Name:     "matrix-reader-binding",
			Subjects: []string{"matrix-reader"},
			Roles:    []string{"payment-reader"},
		},
	}
	return app
}

func enableExampleAuth(t *testing.T) {
	t.Helper()
	t.Setenv("DIAGBOT_ADMIN_PASSWORD", "admin-secret")
	t.Setenv("DIAGBOT_ORDER_READER_PASSWORD", "reader-secret")
	t.Setenv("DIAGBOT_DIAGBOT_READER_PASSWORD", "diagbot-secret")
}

func asAdmin(req *http.Request) {
	req.SetBasicAuth("admin", "admin-secret")
}

func loginAsSystemUser(t *testing.T, srv *Server, username, password string) *http.Cookie {
	t.Helper()

	body, err := json.Marshal(domain.SystemLoginRequest{
		Username: username,
		Password: password,
	})
	if err != nil {
		t.Fatalf("marshal login request: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected system login 200, got %d: %s", rec.Code, rec.Body.String())
	}

	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == "diagbot_session" {
			return cookie
		}
	}
	t.Fatal("expected session cookie after system login")
	return nil
}

func (f *fakeQueryClient) Query(_ context.Context, plan diagnostics.Plan) (diagnostics.QueryResult, error) {
	f.plan = plan
	return f.result, f.err
}

func (f *fakeFallbackParser) Complete(_ context.Context, _ parser.ParseInput, _ domain.ParseResult) (domain.ParseResult, error) {
	return f.result, f.err
}

func (f *fakeWorkspaceAuth) Enabled() bool {
	return true
}

func (f *fakeWorkspaceAuth) AuthCodeURL(_, _ string) string {
	return f.authURL
}

func (f *fakeWorkspaceAuth) Exchange(context.Context, string) (auth.GoogleIdentity, error) {
	return f.identity, f.err
}

func (f fakeFallbackParserFunc) Complete(ctx context.Context, input parser.ParseInput, partial domain.ParseResult) (domain.ParseResult, error) {
	return f(ctx, input, partial)
}

func (f *fakeGitHubClient) UpsertIssueSummaryComment(_ context.Context, ref gh.IssueReference, marker, body string) error {
	f.lastComment.marker = marker
	f.lastComment.body = body
	f.lastComment.ref = ref
	return nil
}

func (f *fakeGitHubClient) SetDiagLabel(_ context.Context, ref gh.IssueReference, _ []string, target string) error {
	f.lastLabel.label = target
	f.lastLabel.ref = ref
	return nil
}

func TestHandleParseIssue(t *testing.T) {
	srv := NewServer(config.Runtime{}, nil, store.NewMemoryStore(), nil)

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

func TestHandleIssuesHydratesEvidenceCount(t *testing.T) {
	srv := NewServer(config.Runtime{}, nil, store.NewMemoryStore(), nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/issues", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var issues []domain.IssueSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &issues); err != nil {
		t.Fatalf("decode: %v", err)
	}

	counts := map[string]int{}
	for _, issue := range issues {
		counts[issue.Reference()] = issue.EvidenceCount
	}

	// Seed data: order-service#142 has 0 evidence, payment-service#88 has 1
	if counts["acme/order-service#142"] != 0 {
		t.Fatalf("expected 0 evidence for order-service#142, got %d", counts["acme/order-service#142"])
	}
	if counts["acme/payment-service#88"] != 1 {
		t.Fatalf("expected 1 evidence for payment-service#88, got %d", counts["acme/payment-service#88"])
	}
}

func TestHandleIssuesRequiresAuthenticationWhenViewersConfigured(t *testing.T) {
	srv := NewServer(config.Runtime{}, testViewerApp(), store.NewMemoryStore(), nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/issues", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestHandleFrontendRedirectsToLoginPageWhenConfigured(t *testing.T) {
	srv := NewServer(config.Runtime{AuthSessionSecret: "session-secret"}, testViewerApp(), store.NewMemoryStore(), nil)
	srv.googleAuth = &fakeWorkspaceAuth{authURL: "https://accounts.google.com/o/oauth2/v2/auth?state=test"}

	req := httptest.NewRequest(http.MethodGet, "/issues", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("expected 302, got %d", rec.Code)
	}
	if location := rec.Header().Get("Location"); !strings.HasPrefix(location, "/login?next=") {
		t.Fatalf("expected redirect to login page, got %q", location)
	}
}

func TestHandleAuthStatusReportsProviders(t *testing.T) {
	srv := NewServer(config.Runtime{AuthSessionSecret: "session-secret"}, testViewerApp(), store.NewMemoryStore(), nil)
	srv.googleAuth = &fakeWorkspaceAuth{authURL: "https://accounts.google.com/o/oauth2/v2/auth?state=test"}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var payload domain.AuthStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if payload.Authenticated {
		t.Fatal("expected anonymous auth status")
	}
	if !payload.Providers.System || !payload.Providers.Google {
		t.Fatalf("expected both auth providers enabled, got %+v", payload.Providers)
	}
}

func TestHandleSystemLoginCreatesSession(t *testing.T) {
	srv := NewServer(config.Runtime{AuthSessionSecret: "session-secret"}, testViewerApp(), store.NewMemoryStore(), nil)
	sessionCookie := loginAsSystemUser(t, srv, "order-reader", "reader-secret")

	req := httptest.NewRequest(http.MethodGet, "/api/v1/issues", nil)
	req.AddCookie(sessionCookie)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var issues []domain.IssueSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &issues); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(issues) != 1 || issues[0].Reference() != "acme/order-service#142" {
		t.Fatalf("expected session-scoped access to order-service only, got %+v", issues)
	}
}

func TestHandleAuthLoginRedirectsToGoogle(t *testing.T) {
	srv := NewServer(config.Runtime{AuthSessionSecret: "session-secret"}, testViewerApp(), store.NewMemoryStore(), nil)
	srv.googleAuth = &fakeWorkspaceAuth{authURL: "https://accounts.google.com/o/oauth2/v2/auth?state=test"}

	req := httptest.NewRequest(http.MethodGet, "/auth/login?next=/issues", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("expected 302, got %d", rec.Code)
	}
	if location := rec.Header().Get("Location"); location != "https://accounts.google.com/o/oauth2/v2/auth?state=test" {
		t.Fatalf("unexpected google auth redirect: %q", location)
	}
	if len(rec.Result().Cookies()) == 0 {
		t.Fatal("expected oauth state cookie to be set")
	}
}

func TestHandleGoogleCallbackCreatesSessionFromWorkspaceUser(t *testing.T) {
	app := testViewerApp()
	app.Global.Security.Viewers = append(app.Global.Security.Viewers, config.ViewerConfig{
		Username:        "engineer@example.com",
		AllowedProjects: []string{"order-service"},
	})
	srv := NewServer(config.Runtime{AuthSessionSecret: "session-secret"}, app, store.NewMemoryStore(), nil)
	srv.googleAuth = &fakeWorkspaceAuth{
		authURL: "https://accounts.google.com/o/oauth2/v2/auth?state=test",
		identity: auth.GoogleIdentity{
			Email: "engineer@example.com",
			Nonce: "expected-nonce",
		},
	}

	loginReq := httptest.NewRequest(http.MethodGet, "/auth/login?next=/issues", nil)
	loginRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(loginRec, loginReq)

	var stateCookie *http.Cookie
	for _, cookie := range loginRec.Result().Cookies() {
		if cookie.Name == "diagbot_oauth_state" {
			stateCookie = cookie
			break
		}
	}
	if stateCookie == nil {
		t.Fatal("expected oauth state cookie from login redirect")
	}
	statePayload, ok := srv.sessions.OAuthState(httptest.NewRequest(http.MethodGet, "/auth/google/callback", nil))
	if ok {
		t.Fatal("did not expect bare request to carry oauth state")
	}
	callbackReq := httptest.NewRequest(http.MethodGet, "/auth/google/callback?code=test-code", nil)
	callbackReq.AddCookie(stateCookie)
	statePayload, ok = srv.sessions.OAuthState(callbackReq)
	if !ok {
		t.Fatal("expected oauth state to decode from cookie")
	}
	srv.googleAuth = &fakeWorkspaceAuth{
		identity: auth.GoogleIdentity{
			Email: "engineer@example.com",
			Nonce: statePayload.Nonce,
		},
	}
	callbackReq = httptest.NewRequest(http.MethodGet, "/auth/google/callback?code=test-code&state="+statePayload.State, nil)
	callbackReq.AddCookie(stateCookie)
	callbackRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(callbackRec, callbackReq)

	if callbackRec.Code != http.StatusFound {
		t.Fatalf("expected 302, got %d: %s", callbackRec.Code, callbackRec.Body.String())
	}
	if location := callbackRec.Header().Get("Location"); location != "/issues" {
		t.Fatalf("expected redirect to /issues, got %q", location)
	}

	var sessionCookie *http.Cookie
	for _, cookie := range callbackRec.Result().Cookies() {
		if cookie.Name == "diagbot_session" {
			sessionCookie = cookie
			break
		}
	}
	if sessionCookie == nil {
		t.Fatal("expected session cookie after callback")
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/issues", nil)
	req.AddCookie(sessionCookie)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var issues []domain.IssueSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &issues); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(issues) != 1 || issues[0].Reference() != "acme/order-service#142" {
		t.Fatalf("expected session-scoped access to order-service only, got %+v", issues)
	}
}

func TestHandleIssuesFiltersByViewerProjectAccess(t *testing.T) {
	srv := NewServer(config.Runtime{}, testViewerApp(), store.NewMemoryStore(), nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/issues", nil)
	req.SetBasicAuth("order-reader", "reader-secret")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var issues []domain.IssueSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &issues); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(issues) != 1 {
		t.Fatalf("expected 1 visible issue, got %+v", issues)
	}
	if issues[0].Reference() != "acme/order-service#142" {
		t.Fatalf("unexpected visible issue: %+v", issues[0])
	}
}

func TestHandleIssuesAllowsAccessViaRoleBinding(t *testing.T) {
	srv := NewServer(config.Runtime{}, testMatrixViewerApp(), store.NewMemoryStore(), nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/issues", nil)
	req.SetBasicAuth("matrix-reader", "matrix-secret")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var issues []domain.IssueSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &issues); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(issues) != 1 {
		t.Fatalf("expected 1 visible issue, got %+v", issues)
	}
	if issues[0].Reference() != "acme/payment-service#88" {
		t.Fatalf("expected payment-service via role binding, got %+v", issues)
	}
}

func TestHandleDashboardFiltersStatsForViewer(t *testing.T) {
	srv := NewServer(config.Runtime{}, testViewerApp(), store.NewMemoryStore(), nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil)
	req.SetBasicAuth("order-reader", "reader-secret")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var payload domain.DashboardResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if payload.Stats.Repositories != 1 || payload.Stats.OpenIssues != 1 {
		t.Fatalf("expected filtered stats, got %+v", payload.Stats)
	}
	if len(payload.Issues) != 1 || payload.Issues[0].Reference() != "acme/order-service#142" {
		t.Fatalf("expected only order-service issue, got %+v", payload.Issues)
	}
}

func TestHandleIssueDetailRejectsOtherProjectForViewer(t *testing.T) {
	srv := NewServer(config.Runtime{}, testViewerApp(), store.NewMemoryStore(), nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/issues/acme/payment-service/88", nil)
	req.SetBasicAuth("order-reader", "reader-secret")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestHandleEvidenceArtifactRejectsOtherProjectForViewer(t *testing.T) {
	srv := NewServer(config.Runtime{ArtifactDir: t.TempDir()}, testViewerApp(), store.NewMemoryStore(), nil)

	artifactPath, artifactSize, err := srv.artifacts.Save("acme/payment-service#88", "ssh-payment-test", []string{"line 1"}, time.Now())
	if err != nil {
		t.Fatalf("seed artifact file: %v", err)
	}

	saved, err := srv.store.SaveEvidence(domain.EvidenceSummary{
		IssueRef:     "acme/payment-service#88",
		SourceRef:    "ssh-payment-test",
		SourceType:   "ssh_file",
		Query:        "timeout",
		StartAt:      "2026-04-17T10:00:00Z",
		EndAt:        "2026-04-17T10:30:00Z",
		LineCount:    2,
		ArtifactPath: artifactPath,
		ArtifactSize: artifactSize,
		SampleLines:  []string{"line 1"},
		Status:       "success",
		CapturedAt:   "2026-04-17T10:31:00Z",
	})
	if err != nil {
		t.Fatalf("save evidence: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/evidence/"+strconv.FormatInt(saved.ID, 10)+"/artifact", nil)
	req.SetBasicAuth("order-reader", "reader-secret")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestHandleApproveApproval(t *testing.T) {
	srv := NewServer(config.Runtime{}, nil, store.NewMemoryStore(), nil)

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

func TestHandleApproveApprovalSyncsStoredInstallationID(t *testing.T) {
	enableExampleAuth(t)
	appConfig, err := config.Load("../../examples/config/diagbot.example.yaml")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	fake := &fakeGitHubClient{}
	srv := NewServer(config.Runtime{}, appConfig, store.NewMemoryStore(), fake)

	body, err := json.Marshal(domain.ApprovalDecisionRequest{
		Actor: "sre-bot",
		Note:  "approved",
	})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/approvals/501/approve", bytes.NewReader(body))
	asAdmin(req)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if fake.lastComment.ref.InstallationID != 123 {
		t.Fatalf("expected stored installation id 123, got %+v", fake.lastComment.ref)
	}
}

func TestHandleParseIssueUsesRepoAliasesFromConfig(t *testing.T) {
	enableExampleAuth(t)
	appConfig, err := config.Load("../../examples/config/diagbot.example.yaml")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	srv := NewServer(config.Runtime{}, appConfig, store.NewMemoryStore(), nil)

	body, err := json.Marshal(domain.ParseIssueRequest{
		Org:  "acme",
		Repo: "order-service",
		Body: `### Env
prod

### Identifier Type
none

### Severity
sev3

### Symptom
checkout failed`,
	})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/parse/issue", bytes.NewReader(body))
	asAdmin(req)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var payload domain.ParseIssueResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Result.Fields.Environment != "prod" {
		t.Fatalf("expected environment prod, got %q", payload.Result.Fields.Environment)
	}
	if payload.Result.Fields.Project != "order-service" {
		t.Fatalf("expected default project from config, got %q", payload.Result.Fields.Project)
	}
	if payload.Result.Fields.TimeRangeRaw == "" {
		t.Fatal("expected default time range to be inferred when missing")
	}
	if payload.Result.IssueType != "runtime_diagnostic" {
		t.Fatalf("expected runtime_diagnostic issue type, got %q", payload.Result.IssueType)
	}
}

func TestHandleDiagnosticPreview(t *testing.T) {
	enableExampleAuth(t)
	appConfig, err := config.Load("../../examples/config/diagbot.example.yaml")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	srv := NewServer(config.Runtime{}, appConfig, store.NewMemoryStore(), nil)

	body, err := json.Marshal(domain.DiagnosticPreviewRequest{
		Org:  "acme",
		Repo: "order-service",
		Body: `### Environment
prod

### Identifier Type
trace_id

### Identifier Value
abc123

### Severity
sev2

### Symptom
error spike`,
	})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/diagnostics/preview", bytes.NewReader(body))
	asAdmin(req)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var payload domain.DiagnosticPreviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.SourceRef != "ssh-order-prod" {
		t.Fatalf("expected ssh-order-prod source, got %q", payload.SourceRef)
	}
	if payload.SourceType != "ssh_file" {
		t.Fatalf("expected ssh_file source type, got %q", payload.SourceType)
	}
	if len(payload.DefaultsApplied) == 0 {
		t.Fatal("expected defaults to be exposed in preview")
	}
	if len(payload.Targets) != 3 || len(payload.LogPaths) != 2 {
		t.Fatalf("expected targets/log paths in preview, got %+v", payload)
	}
	if payload.Query == "" {
		t.Fatal("expected non-empty ssh search query")
	}
}

func TestHandleDiagnosticQueryPersistsEvidence(t *testing.T) {
	enableExampleAuth(t)
	appConfig, err := config.Load("../../examples/config/diagbot.example.yaml")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	srv := NewServer(config.Runtime{ArtifactDir: t.TempDir(), PublicBaseURL: "https://diagbot.example.com"}, appConfig, store.NewMemoryStore(), nil)
	fakeLogs := &fakeQueryClient{
		result: diagnostics.QueryResult{
			LineCount:   2,
			Lines:       []string{"line 1", "line 2"},
			SampleLines: []string{"line 1", "line 2"},
			Truncated:   false,
		},
	}
	srv.logs = fakeLogs

	body, err := json.Marshal(domain.DiagnosticQueryRequest{
		Org:         "acme",
		Repo:        "order-service",
		IssueNumber: 321,
		Body: `### Environment
prod

### Identifier Type
trace_id

### Identifier Value
abc123

### Severity
sev2

### Symptom
error spike`,
	})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/diagnostics/query", bytes.NewReader(body))
	asAdmin(req)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var payload domain.DiagnosticQueryResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Evidence.LineCount != 2 {
		t.Fatalf("expected 2 lines, got %d", payload.Evidence.LineCount)
	}
	if len(payload.Preview.DefaultsApplied) == 0 {
		t.Fatalf("expected preview defaults applied, got %+v", payload.Preview)
	}
	if payload.Evidence.Summary == "" || len(payload.Evidence.Findings) == 0 {
		t.Fatalf("expected evidence analysis summary, got %+v", payload.Evidence)
	}
	if payload.Evidence.IssueRef != "acme/order-service#321" {
		t.Fatalf("unexpected issue ref: %q", payload.Evidence.IssueRef)
	}
	if payload.Evidence.ArtifactPath == "" || payload.Evidence.ArtifactURL == "" {
		t.Fatalf("expected artifact metadata, got %+v", payload.Evidence)
	}
	evidence := srv.store.Evidence()
	if evidence[0].IssueRef != "acme/order-service#321" {
		t.Fatalf("expected persisted evidence for issue 321, got %+v", evidence[0])
	}
	if fakeLogs.plan.SourceRef != "ssh-order-prod" {
		t.Fatalf("expected ssh-order-prod plan, got %q", fakeLogs.plan.SourceRef)
	}
}

func TestHandleIssueDetailIncludesEvidenceLinks(t *testing.T) {
	enableExampleAuth(t)
	appConfig, err := config.Load("../../examples/config/diagbot.example.yaml")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	srv := NewServer(config.Runtime{ArtifactDir: t.TempDir(), PublicBaseURL: "https://diagbot.example.com"}, appConfig, store.NewMemoryStore(), nil)

	saved, err := srv.store.SaveEvidence(domain.EvidenceSummary{
		IssueRef:     "acme/order-service#142",
		SourceRef:    "ssh-order-prod",
		SourceType:   "ssh_file",
		Query:        "trace_id=abc123",
		StartAt:      "2026-04-17T10:00:00Z",
		EndAt:        "2026-04-17T10:30:00Z",
		LineCount:    3,
		ArtifactPath: "acme_order-service_142/sample.log",
		ArtifactSize: 128,
		SampleLines:  []string{"line 1"},
		Status:       "success",
		CapturedAt:   "2026-04-17T10:31:00Z",
	})
	if err != nil {
		t.Fatalf("save evidence: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/issues/acme/order-service/142", nil)
	asAdmin(req)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var payload domain.IssueDetailResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Issue.Reference() != "acme/order-service#142" {
		t.Fatalf("unexpected issue: %+v", payload.Issue)
	}
	if payload.Issue.Body == "" || payload.Issue.CreatedAt == "" {
		t.Fatalf("expected issue body + createdAt in payload, got %+v", payload.Issue)
	}
	if len(payload.Evidence) == 0 || payload.Evidence[0].ID != saved.ID {
		t.Fatalf("expected saved evidence in payload, got %+v", payload.Evidence)
	}
	if payload.Evidence[0].ArtifactURL != "https://diagbot.example.com/api/v1/evidence/"+strconv.FormatInt(saved.ID, 10)+"/artifact" {
		t.Fatalf("unexpected artifact url: %+v", payload.Evidence[0])
	}
	if payload.SystemURL != "https://diagbot.example.com/issues/acme/order-service/142" {
		t.Fatalf("unexpected system url: %q", payload.SystemURL)
	}
}

func TestHandleIssueDetailReturnsEmptyEvidenceArrayWhenNoneExists(t *testing.T) {
	srv := NewServer(config.Runtime{}, testViewerApp(), store.NewMemoryStore(), nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/issues/acme/order-service/142", nil)
	asAdmin(req)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var payload struct {
		Evidence any `json:"evidence"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	values, ok := payload.Evidence.([]any)
	if !ok {
		t.Fatalf("expected evidence to decode as JSON array, got %T (%v)", payload.Evidence, payload.Evidence)
	}
	if len(values) != 0 {
		t.Fatalf("expected empty evidence array, got %+v", values)
	}
}

func TestHandleGitHubWebhookSyncsIssueStateToGitHub(t *testing.T) {
	appConfig, err := config.Load("../../examples/config/diagbot.example.yaml")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	fake := &fakeGitHubClient{}
	srv := NewServer(config.Runtime{PublicBaseURL: "https://diagbot.example.com"}, appConfig, store.NewMemoryStore(), fake)

	payload := []byte(`{
		"action":"opened",
		"installation":{"id":123},
		"repository":{"name":"order-service","owner":{"login":"acme"}},
		"sender":{"login":"alice"},
		"issue":{"id":99,"number":321,"title":"[diag] bad rollout","body":"### Environment\nprod\n\n### Time Range\nlast 30m\n\n### Identifier Type\nnone\n\n### Severity\nsev2\n\n### Symptom\nerror spike"}
	}`)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/github", bytes.NewReader(payload))
	req.Header.Set("X-GitHub-Event", "issues")
	req.Header.Set("X-GitHub-Delivery", "delivery-1")
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", rec.Code)
	}
	if fake.lastLabel.label != "diag/collecting" {
		t.Fatalf("expected prod issue to map to collecting label, got %q", fake.lastLabel.label)
	}
	if fake.lastComment.ref.Number != 321 {
		t.Fatalf("expected comment sync for issue 321, got %+v", fake.lastComment.ref)
	}
	if !strings.Contains(fake.lastComment.body, "https://diagbot.example.com/issues/acme/order-service/321") {
		t.Fatalf("expected system url in comment body, got %q", fake.lastComment.body)
	}
	if !strings.Contains(fake.lastComment.body, "restricted_access_review: `pending`") {
		t.Fatalf("expected pending restricted access review in comment body, got %q", fake.lastComment.body)
	}
}

func TestHandleGitHubWebhookIgnoresDuplicateDelivery(t *testing.T) {
	appConfig, err := config.Load("../../examples/config/diagbot.example.yaml")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	fake := &fakeGitHubClient{}
	srv := NewServer(config.Runtime{}, appConfig, store.NewMemoryStore(), fake)

	payload := []byte(`{
		"action":"opened",
		"installation":{"id":123},
		"repository":{"name":"order-service","owner":{"login":"acme"}},
		"sender":{"login":"alice"},
		"issue":{"id":99,"number":654,"title":"[diag] duplicate","body":"### Environment\nprod\n\n### Time Range\nlast 30m\n\n### Identifier Type\nnone\n\n### Severity\nsev2\n\n### Symptom\nerror spike"}
	}`)

	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/github", bytes.NewReader(payload))
	req1.Header.Set("X-GitHub-Event", "issues")
	req1.Header.Set("X-GitHub-Delivery", "delivery-dup-1")
	rec1 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusAccepted {
		t.Fatalf("expected first delivery 202, got %d", rec1.Code)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/github", bytes.NewReader(payload))
	req2.Header.Set("X-GitHub-Event", "issues")
	req2.Header.Set("X-GitHub-Delivery", "delivery-dup-1")
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusAccepted {
		t.Fatalf("expected duplicate delivery 202, got %d", rec2.Code)
	}

	var resp map[string]any
	if err := json.Unmarshal(rec2.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode duplicate response: %v", err)
	}
	if resp["status"] != "duplicate_delivery" {
		t.Fatalf("expected duplicate_delivery status, got %#v", resp["status"])
	}
}

func TestHandleGitHubWebhookIgnoresNonDiagnosticIssue(t *testing.T) {
	appConfig, err := config.Load("../../examples/config/diagbot.example.yaml")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	fake := &fakeGitHubClient{}
	srv := NewServer(config.Runtime{}, appConfig, store.NewMemoryStore(), fake)

	payload := []byte(`{
		"action":"opened",
		"installation":{"id":123},
		"repository":{"name":"order-service","owner":{"login":"acme"}},
		"sender":{"login":"alice"},
		"issue":{"id":99,"number":777,"title":"[feature request] export orders","body":"希望新增订单导出功能","created_at":"2026-04-17T10:30:00Z"}
	}`)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/github", bytes.NewReader(payload))
	req.Header.Set("X-GitHub-Event", "issues")
	req.Header.Set("X-GitHub-Delivery", "delivery-non-diag-1")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", rec.Code)
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp["status"] != "ignored_non_diagnostic" {
		t.Fatalf("expected ignored_non_diagnostic status, got %#v", resp["status"])
	}
	if fake.lastComment.ref.Number != 0 {
		t.Fatalf("expected no github sync for non-diagnostic issue, got %+v", fake.lastComment.ref)
	}
}

func TestHandleGitHubWebhookCommentContinuesNeedsInfoIssue(t *testing.T) {
	appConfig, err := config.Load("../../examples/config/diagbot.example.yaml")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	fake := &fakeGitHubClient{}
	srv := NewServer(config.Runtime{}, appConfig, store.NewMemoryStore(), fake)
	srv.fallback = fakeFallbackParserFunc(func(_ context.Context, input parser.ParseInput, partial domain.ParseResult) (domain.ParseResult, error) {
		if len(input.Comments) > 0 {
			return domain.ParseResult{
				IssueType:              "runtime_diagnostic",
				NeedsDiagnosticContext: true,
				Confidence:             0.92,
				Fields: domain.IssueFields{
					Environment: "prod",
					Symptom:     "error spike",
				},
			}, nil
		}
		return partial, nil
	})

	openPayload := []byte(`{
		"action":"opened",
		"installation":{"id":123},
		"repository":{"name":"order-service","owner":{"login":"acme"}},
		"sender":{"login":"alice"},
		"issue":{"id":199,"number":888,"title":"[diag] bad rollout","body":"### Symptom\nerror spike","created_at":"2026-04-17T10:30:00Z"}
	}`)
	openReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/github", bytes.NewReader(openPayload))
	openReq.Header.Set("X-GitHub-Event", "issues")
	openReq.Header.Set("X-GitHub-Delivery", "delivery-comment-open-1")
	openRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(openRec, openReq)
	if openRec.Code != http.StatusAccepted {
		t.Fatalf("expected open 202, got %d", openRec.Code)
	}

	commentPayload := []byte(`{
		"action":"created",
		"installation":{"id":123},
		"repository":{"name":"order-service","owner":{"login":"acme"}},
		"sender":{"login":"alice"},
		"issue":{"id":199,"number":888,"title":"[diag] bad rollout","body":"### Symptom\nerror spike","created_at":"2026-04-17T10:30:00Z"},
		"comment":{"id":3001,"body":"prod 环境，请继续排查"}
	}`)
	commentReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/github", bytes.NewReader(commentPayload))
	commentReq.Header.Set("X-GitHub-Event", "issue_comment")
	commentReq.Header.Set("X-GitHub-Delivery", "delivery-comment-created-1")
	commentRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(commentRec, commentReq)
	if commentRec.Code != http.StatusAccepted {
		t.Fatalf("expected comment 202, got %d", commentRec.Code)
	}

	var resp map[string]any
	if err := json.Unmarshal(commentRec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp["status"] != "accepted" {
		t.Fatalf("expected accepted status, got %#v", resp["status"])
	}

	issue, ok := srv.store.FindIssue("acme", "order-service", 888)
	if !ok {
		t.Fatal("expected issue to exist after comment")
	}
	if issue.Status != "collecting" {
		t.Fatalf("expected issue status collecting, got %q", issue.Status)
	}
	if issue.Environment != "prod" {
		t.Fatalf("expected issue environment prod, got %q", issue.Environment)
	}
}

func TestHandleDiagnosticDryRunSkipsRepoSpecificNonDiagnosticIssue(t *testing.T) {
	enableExampleAuth(t)
	appConfig, err := config.Load("../../examples/config/diagbot.example.yaml")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	srv := NewServer(config.Runtime{}, appConfig, store.NewMemoryStore(), nil)
	srv.fallback = &fakeFallbackParser{
		result: domain.ParseResult{
			IssueType:              "product_issue",
			NeedsDiagnosticContext: false,
			Confidence:             0.92,
			Fields: domain.IssueFields{
				Symptom: "System Markers 显示隐藏没有生效",
			},
		},
	}

	body, err := json.Marshal(domain.DiagnosticDryRunRequest{
		Org:       "WeDevote",
		Repo:      "rhema",
		Title:     "【翻译校对】System Markers系统标记的显示隐藏针对术语及经文标记，目前看起来都没有生效",
		CreatedAt: "2026-04-13T01:20:54Z",
	})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/diagnostics/dry-run", bytes.NewReader(body))
	asAdmin(req)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var payload domain.DiagnosticDryRunResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Action != "skip_diagnostics" {
		t.Fatalf("expected skip_diagnostics action, got %q", payload.Action)
	}
	if payload.Writeback {
		t.Fatal("expected dry-run to disable writeback")
	}
	if payload.Preview.IssueType != "product_issue" {
		t.Fatalf("expected product_issue issue type, got %q", payload.Preview.IssueType)
	}
}

func TestHandleDiagnosticDryRunNeedsInfoWhenEnvironmentMissing(t *testing.T) {
	enableExampleAuth(t)
	appConfig, err := config.Load("../../examples/config/diagbot.example.yaml")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	srv := NewServer(config.Runtime{}, appConfig, store.NewMemoryStore(), nil)

	body, err := json.Marshal(domain.DiagnosticDryRunRequest{
		Org:       "acme",
		Repo:      "order-service",
		Title:     "[diag] bad rollout",
		Body:      "订单创建失败，trace_id=trace-xyz",
		CreatedAt: "2026-04-17T10:30:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/diagnostics/dry-run", bytes.NewReader(body))
	asAdmin(req)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var payload domain.DiagnosticDryRunResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Action != "needs_info" {
		t.Fatalf("expected needs_info action, got %q", payload.Action)
	}
	if payload.Preview.Environment != "" {
		t.Fatalf("expected missing environment, got %q", payload.Preview.Environment)
	}
	if len(payload.Preview.DefaultsApplied) == 0 {
		t.Fatal("expected time_range/severity defaults to be visible")
	}
	if len(payload.Preview.FollowUp) == 0 {
		t.Fatal("expected follow-up prompts for missing environment")
	}
}

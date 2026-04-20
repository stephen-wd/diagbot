package config

import (
	"testing"

	"git.y9i.net/tools/diagbot/internal/authz"
)

func TestLoadExampleConfig(t *testing.T) {
	cfg, err := Load("../../examples/config/diagbot.example.yaml")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	repo, ok := cfg.FindRepo("acme", "order-service")
	if !ok {
		t.Fatal("expected repo config for acme/order-service")
	}
	if repo.DefaultProject != "order-service" {
		t.Fatalf("expected default project order-service, got %q", repo.DefaultProject)
	}

	envs := cfg.AllowedEnvironments("order-service")
	if len(envs) != 3 {
		t.Fatalf("expected 3 environments, got %d", len(envs))
	}
	if envs[0] != "dev" || envs[1] != "prod" || envs[2] != "test" {
		t.Fatalf("unexpected environments order: %v", envs)
	}

	source, ok := cfg.ResolveLogSource("order-service", "prod")
	if !ok {
		t.Fatal("expected prod log source for order-service")
	}
	if source.Ref != "ssh-order-prod" {
		t.Fatalf("expected ssh-order-prod, got %q", source.Ref)
	}
	if source.Type != "ssh_file" {
		t.Fatalf("expected ssh_file source, got %q", source.Type)
	}
	if len(source.Hosts) != 3 || len(source.LogPaths) != 2 {
		t.Fatalf("expected hosts/log paths to be populated, got %+v", source)
	}

	defaults, requirements, ok := cfg.ProjectParseConfig("order-service")
	if !ok {
		t.Fatal("expected parse config for order-service")
	}
	if defaults.Severity != "sev3" {
		t.Fatalf("expected default severity sev3, got %q", defaults.Severity)
	}
	if defaults.TimeRanges["prod"] != "30m" {
		t.Fatalf("expected prod default time range 30m, got %q", defaults.TimeRanges["prod"])
	}
	if !requirements.RequireEnvironment || !requirements.RequireIdentifierOrSymptom {
		t.Fatalf("expected environment and identifier/symptom requirements, got %+v", requirements)
	}

	diagRepo, ok := cfg.FindRepo("stephen-wd", "diagbot")
	if !ok {
		t.Fatal("expected repo config for stephen-wd/diagbot")
	}
	if diagRepo.DefaultProject != "diagbot" {
		t.Fatalf("expected default project diagbot, got %q", diagRepo.DefaultProject)
	}

	diagSource, ok := cfg.ResolveLogSource("diagbot", "dev")
	if !ok {
		t.Fatal("expected dev log source for diagbot")
	}
	if diagSource.Ref != "ssh-diagbot-dev" {
		t.Fatalf("expected ssh-diagbot-dev, got %q", diagSource.Ref)
	}
	if diagSource.Type != "ssh_file" {
		t.Fatalf("expected ssh_file source type, got %q", diagSource.Type)
	}
	if diagSource.SSHPort != 2022 {
		t.Fatalf("expected ssh port 2022 for diagbot dev source, got %d", diagSource.SSHPort)
	}

	if cfg.Policies.Retention.RawArtifactDays != 7 {
		t.Fatalf("expected raw artifact retention 7 days, got %d", cfg.Policies.Retention.RawArtifactDays)
	}
	if len(cfg.Global.Security.GoogleWorkspace.HostedDomains) != 1 || cfg.Global.Security.GoogleWorkspace.HostedDomains[0] != "example.com" {
		t.Fatalf("expected google workspace hosted domain example.com, got %+v", cfg.Global.Security.GoogleWorkspace.HostedDomains)
	}
	if len(cfg.Global.Security.Roles) != 3 {
		t.Fatalf("expected 3 security roles, got %d", len(cfg.Global.Security.Roles))
	}
	if len(cfg.Global.Security.Bindings) != 3 {
		t.Fatalf("expected 3 security bindings, got %d", len(cfg.Global.Security.Bindings))
	}
}

func TestViewerAuthenticationAndAccess(t *testing.T) {
	t.Setenv("DIAGBOT_TEST_READER_PASSWORD", "reader-secret")

	cfg := &App{
		Global: GlobalConfig{
			Security: SecurityConfig{
				Viewers: []ViewerConfig{
					{
						Username:        "reader",
						PasswordEnv:     "DIAGBOT_TEST_READER_PASSWORD",
						AllowedProjects: []string{"order-service"},
					},
				},
			},
		},
		Repos: []RepoConfig{
			{Org: "acme", Repo: "order-service", Enabled: true, DefaultProject: "order-service"},
			{Org: "acme", Repo: "diagbot", Enabled: true, DefaultProject: "diagbot"},
		},
	}

	viewer, ok := cfg.AuthenticateViewer("reader", "reader-secret")
	if !ok {
		t.Fatal("expected viewer to authenticate")
	}
	if !cfg.ViewerCanAccessIssue(viewer, "acme", "order-service", "order-service") {
		t.Fatal("expected viewer to access order-service")
	}
	if cfg.ViewerCanAccessIssue(viewer, "acme", "diagbot", "diagbot") {
		t.Fatal("did not expect viewer to access diagbot")
	}
}

func TestFindViewerIgnoresCase(t *testing.T) {
	cfg := &App{
		Global: GlobalConfig{
			Security: SecurityConfig{
				Viewers: []ViewerConfig{
					{Username: "Engineer@Example.com", AllowedProjects: []string{"order-service"}},
				},
			},
		},
	}

	viewer, ok := cfg.FindViewer("engineer@example.com")
	if !ok {
		t.Fatal("expected viewer lookup to succeed")
	}
	if viewer.Username != "Engineer@Example.com" {
		t.Fatalf("expected original username casing, got %q", viewer.Username)
	}
}

func TestRoleBindingsGrantAccessForViewer(t *testing.T) {
	cfg := &App{
		Global: GlobalConfig{
			Security: SecurityConfig{
				Viewers: []ViewerConfig{
					{
						Username: "matrix-reader",
						Password: "matrix-secret",
					},
				},
				Roles: []SecurityRoleConfig{
					{
						Name:    "payment-reader",
						Actions: authz.ViewerActions(),
						Scopes: []SecurityScopeConfig{
							{Projects: []string{"payment-service"}},
						},
					},
				},
				Bindings: []SecurityBindingConfig{
					{
						Name:     "matrix-reader-binding",
						Subjects: []string{"matrix-reader"},
						Roles:    []string{"payment-reader"},
					},
				},
			},
		},
		Repos: []RepoConfig{
			{Org: "acme", Repo: "order-service", Enabled: true, DefaultProject: "order-service"},
			{Org: "acme", Repo: "payment-service", Enabled: true, DefaultProject: "payment-service"},
		},
		Projects: []ProjectConfig{
			{
				Key:         "payment-service",
				DisplayName: "Payment Service",
				RepoBindings: []RepoBinding{
					{Org: "acme", Repo: "payment-service", Mode: "primary"},
				},
				Environments: map[string]ProjectEnvironmentRef{
					"prod": {SourceRef: "ssh-payment-prod"},
				},
			},
		},
	}

	viewer, ok := cfg.AuthenticateViewer("matrix-reader", "matrix-secret")
	if !ok {
		t.Fatal("expected matrix reader to authenticate")
	}
	if !cfg.ViewerCanAccessIssue(viewer, "acme", "payment-service", "payment-service") {
		t.Fatal("expected role binding to grant payment-service access")
	}
	if cfg.ViewerCanAccessIssue(viewer, "acme", "order-service", "order-service") {
		t.Fatal("did not expect binding to grant order-service access")
	}

	summary := cfg.VisibleSummary(viewer)
	if summary.Repositories != 1 || summary.Projects != 1 || summary.LogSources != 1 {
		t.Fatalf("expected scoped summary from role binding, got %+v", summary)
	}
}

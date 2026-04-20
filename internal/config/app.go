package config

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"git.y9i.net/tools/diagbot/internal/authz"
	"gopkg.in/yaml.v3"
)

type App struct {
	Version   int             `yaml:"version"`
	Global    GlobalConfig    `yaml:"global"`
	Repos     []RepoConfig    `yaml:"repos"`
	Projects  []ProjectConfig `yaml:"projects"`
	LogSource []LogSource     `yaml:"log_sources"`
	Policies  PoliciesConfig  `yaml:"policies"`
}

type PoliciesConfig struct {
	Retention RetentionConfig `yaml:"retention"`
}

type RetentionConfig struct {
	RawArtifactDays      int `yaml:"raw_artifact_days"`
	RedactedArtifactDays int `yaml:"redacted_artifact_days"`
}

type GlobalConfig struct {
	GitHub   GitHubConfig   `yaml:"github"`
	Parsing  ParsingConfig  `yaml:"parsing"`
	Security SecurityConfig `yaml:"security"`
}

type SecurityConfig struct {
	AllowedCommands []string                `yaml:"allowed_commands"`
	AuditLogEnabled bool                    `yaml:"audit_log_enabled"`
	Roles           []SecurityRoleConfig    `yaml:"roles"`
	Bindings        []SecurityBindingConfig `yaml:"bindings"`
	Viewers         []ViewerConfig          `yaml:"viewers"`
	GoogleWorkspace GoogleWorkspaceConfig   `yaml:"google_workspace"`
}

type SecurityRoleConfig struct {
	Name    string                `yaml:"name"`
	Actions []string              `yaml:"actions"`
	Scopes  []SecurityScopeConfig `yaml:"scopes"`
}

type SecurityBindingConfig struct {
	Name     string   `yaml:"name"`
	Subjects []string `yaml:"subjects"`
	Roles    []string `yaml:"roles"`
}

type SecurityScopeConfig struct {
	All      bool              `yaml:"all"`
	Projects []string          `yaml:"projects"`
	Repos    []ViewerRepoGrant `yaml:"repos"`
}

type ViewerConfig struct {
	Username        string            `yaml:"username"`
	Password        string            `yaml:"password"`
	PasswordEnv     string            `yaml:"password_env"`
	AllowAll        bool              `yaml:"allow_all"`
	AllowedProjects []string          `yaml:"allowed_projects"`
	AllowedRepos    []ViewerRepoGrant `yaml:"allowed_repos"`
}

type ViewerRepoGrant struct {
	Org  string `yaml:"org"`
	Repo string `yaml:"repo"`
}

type GoogleWorkspaceConfig struct {
	HostedDomains []string `yaml:"hosted_domains"`
}

type GitHubConfig struct {
	AppID            int64        `yaml:"app_id"`
	BotCommentMarker string       `yaml:"bot_comment_marker"`
	Labels           GitHubLabels `yaml:"labels"`
}

type GitHubLabels struct {
	Pending      string `yaml:"pending"`
	NeedsInfo    string `yaml:"needs_info"`
	Collecting   string `yaml:"collecting"`
	Analyzed     string `yaml:"analyzed"`
	ManualReview string `yaml:"manual_review"`
	Failed       string `yaml:"failed"`
}

type ParsingConfig struct {
	Mode                          string  `yaml:"mode"`
	AIFallbackEnabled             bool    `yaml:"ai_fallback_enabled"`
	AIConfidenceThreshold         float64 `yaml:"ai_confidence_threshold"`
	MaxLookbackDays               int     `yaml:"max_lookback_days"`
	AllowAIToDecideProdCollection bool    `yaml:"allow_ai_to_decide_prod_collection"`
}

type RepoConfig struct {
	Org            string                 `yaml:"org"`
	Repo           string                 `yaml:"repo"`
	Enabled        bool                   `yaml:"enabled"`
	DefaultProject string                 `yaml:"default_project"`
	ParserContract string                 `yaml:"parser_contract"`
	IssueRouting   RepoIssueRoutingConfig `yaml:"issue_routing"`
	IssueForm      RepoIssueFormConfig    `yaml:"issue_form"`
}

type RepoIssueRoutingConfig struct {
	NonDiagnosticTitlePrefixes []string `yaml:"non_diagnostic_title_prefixes"`
	NonDiagnosticKeywords      []string `yaml:"non_diagnostic_keywords"`
}

type RepoIssueFormConfig struct {
	AcceptedTitles []string            `yaml:"accepted_titles"`
	FieldAliases   map[string][]string `yaml:"field_aliases"`
}

type ProjectConfig struct {
	Key          string                           `yaml:"key"`
	DisplayName  string                           `yaml:"display_name"`
	RepoBindings []RepoBinding                    `yaml:"repo_bindings"`
	Defaults     ProjectDefaults                  `yaml:"defaults"`
	Requirements ProjectRequirements              `yaml:"requirements"`
	Environments map[string]ProjectEnvironmentRef `yaml:"environments"`
}

type ProjectDefaults struct {
	Severity   string            `yaml:"severity"`
	TimeRanges map[string]string `yaml:"time_ranges"`
}

type ProjectRequirements struct {
	RequireEnvironment         bool `yaml:"require_environment"`
	RequireTimeRange           bool `yaml:"require_time_range"`
	RequireIdentifierOrSymptom bool `yaml:"require_identifier_or_symptom"`
}

type RepoBinding struct {
	Org  string `yaml:"org"`
	Repo string `yaml:"repo"`
	Mode string `yaml:"mode"`
}

type ProjectEnvironmentRef struct {
	SourceRef      string `yaml:"source_ref"`
	ApprovalPolicy string `yaml:"approval_policy"`
	LLMAllowed     bool   `yaml:"llm_allowed"`
}

type LogSource struct {
	Ref              string   `yaml:"ref"`
	Type             string   `yaml:"type"`
	SelectorTemplate string   `yaml:"selector_template"`
	Bastion          string   `yaml:"bastion"`
	SSHPort          int      `yaml:"ssh_port"`
	Hosts            []string `yaml:"hosts"`
	LogPaths         []string `yaml:"log_paths"`
	TimeoutSeconds   int      `yaml:"timeout_seconds"`
	MaxLines         int      `yaml:"max_lines"`
}

type Summary struct {
	Organizations int
	Repositories  int
	Projects      int
	LogSources    int
}

func Load(path string) (*App, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cfg App
	if err := yaml.Unmarshal(body, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (a *App) FindRepo(org, repo string) (RepoConfig, bool) {
	if a == nil {
		return RepoConfig{}, false
	}
	for _, cfg := range a.Repos {
		if !cfg.Enabled {
			continue
		}
		if strings.EqualFold(cfg.Org, org) && strings.EqualFold(cfg.Repo, repo) {
			return cfg, true
		}
	}
	return RepoConfig{}, false
}

func (a *App) AllowedEnvironments(project string) []string {
	if a == nil {
		return nil
	}
	for _, cfg := range a.Projects {
		if !strings.EqualFold(cfg.Key, project) {
			continue
		}
		keys := make([]string, 0, len(cfg.Environments))
		for key := range cfg.Environments {
			keys = append(keys, strings.ToLower(key))
		}
		slices.Sort(keys)
		return keys
	}
	return nil
}

func (a *App) FindProject(project string) (ProjectConfig, bool) {
	if a == nil {
		return ProjectConfig{}, false
	}
	for _, cfg := range a.Projects {
		if strings.EqualFold(cfg.Key, project) {
			return cfg, true
		}
	}
	return ProjectConfig{}, false
}

func (a *App) ProjectParseConfig(project string) (ProjectDefaults, ProjectRequirements, bool) {
	cfg, ok := a.FindProject(project)
	if !ok {
		return ProjectDefaults{}, ProjectRequirements{}, false
	}
	return cfg.Defaults, cfg.Requirements, true
}

func (a *App) ResolveLogSource(project, environment string) (LogSource, bool) {
	projectCfg, ok := a.FindProject(project)
	if !ok {
		return LogSource{}, false
	}

	envCfg, ok := projectCfg.Environments[strings.ToLower(environment)]
	if !ok {
		for key, candidate := range projectCfg.Environments {
			if strings.EqualFold(key, environment) {
				envCfg = candidate
				ok = true
				break
			}
		}
	}
	if !ok {
		return LogSource{}, false
	}

	for _, source := range a.LogSource {
		if strings.EqualFold(source.Ref, envCfg.SourceRef) {
			return source, true
		}
	}
	return LogSource{}, false
}

func (a *App) Summary() Summary {
	if a == nil {
		return Summary{}
	}
	orgs := make([]string, 0, len(a.Repos))
	for _, repo := range a.Repos {
		if repo.Enabled && !slices.Contains(orgs, strings.ToLower(repo.Org)) {
			orgs = append(orgs, strings.ToLower(repo.Org))
		}
	}
	return Summary{
		Organizations: len(orgs),
		Repositories:  len(a.Repos),
		Projects:      len(a.Projects),
		LogSources:    len(a.LogSource),
	}
}

func (a *App) AuthEnabled() bool {
	return a != nil && len(a.Global.Security.Viewers) > 0
}

func (a *App) LocalLoginEnabled() bool {
	if a == nil {
		return false
	}
	for _, viewer := range a.Global.Security.Viewers {
		if strings.TrimSpace(viewer.Password) != "" || strings.TrimSpace(viewer.PasswordEnv) != "" {
			return true
		}
	}
	return false
}

func (a *App) Authorizer() *authz.Authorizer {
	if a == nil {
		return authz.New(nil, nil)
	}

	roles := make([]authz.Role, 0, len(a.Global.Security.Roles)+len(a.Global.Security.Viewers))
	bindings := make([]authz.Binding, 0, len(a.Global.Security.Bindings)+len(a.Global.Security.Viewers))

	for _, roleCfg := range a.Global.Security.Roles {
		role := authz.Role{
			Name:    roleCfg.Name,
			Actions: append([]string(nil), roleCfg.Actions...),
			Scopes:  make([]authz.Scope, 0, len(roleCfg.Scopes)),
		}
		for _, scopeCfg := range roleCfg.Scopes {
			role.Scopes = append(role.Scopes, scopeCfg.toAuthzScopes()...)
		}
		roles = append(roles, role)
	}

	for _, bindingCfg := range a.Global.Security.Bindings {
		bindings = append(bindings, authz.Binding{
			Name:     bindingCfg.Name,
			Subjects: append([]string(nil), bindingCfg.Subjects...),
			Roles:    append([]string(nil), bindingCfg.Roles...),
		})
	}

	for idx, viewer := range a.Global.Security.Viewers {
		role, binding, ok := legacyViewerBinding(viewer, idx)
		if !ok {
			continue
		}
		roles = append(roles, role)
		bindings = append(bindings, binding)
	}

	return authz.New(roles, bindings)
}

func (a *App) FindViewer(username string) (ViewerConfig, bool) {
	if a == nil {
		return ViewerConfig{}, false
	}
	username = strings.TrimSpace(username)
	if username == "" {
		return ViewerConfig{}, false
	}
	for _, viewer := range a.Global.Security.Viewers {
		if strings.EqualFold(strings.TrimSpace(viewer.Username), username) {
			return viewer, true
		}
	}
	return ViewerConfig{}, false
}

func (a *App) AuthenticateViewer(username, password string) (ViewerConfig, bool) {
	viewer, ok := a.FindViewer(username)
	if !ok {
		return ViewerConfig{}, false
	}
	secret := strings.TrimSpace(viewer.Password)
	if envName := strings.TrimSpace(viewer.PasswordEnv); envName != "" {
		if value := strings.TrimSpace(os.Getenv(envName)); value != "" {
			secret = value
		}
	}
	if secret == "" || secret != password {
		return ViewerConfig{}, false
	}
	return viewer, true
}

func (a *App) AccessResource(org, repo, project string) authz.Resource {
	if a == nil {
		return authz.Resource{
			Project: strings.TrimSpace(project),
			Org:     strings.TrimSpace(org),
			Repo:    strings.TrimSpace(repo),
		}
	}
	project = strings.TrimSpace(project)
	if project == "" {
		if repoCfg, ok := a.FindRepo(org, repo); ok {
			project = strings.TrimSpace(repoCfg.DefaultProject)
		}
	}
	return authz.Resource{
		Project: project,
		Org:     strings.TrimSpace(org),
		Repo:    strings.TrimSpace(repo),
	}
}

func (a *App) AllowsSubject(subject, action, org, repo, project string) bool {
	subject = strings.TrimSpace(subject)
	if a == nil || subject == "" {
		return false
	}
	return a.Authorizer().Allows(subject, action, a.AccessResource(org, repo, project))
}

func (a *App) ViewerCanAccessIssue(viewer ViewerConfig, org, repo, project string) bool {
	if a == nil || viewer.AllowAll {
		return true
	}
	return a.AllowsSubject(viewer.Username, authz.ActionIssueRead, org, repo, project)
}

func (a *App) ViewerCanAccessProject(viewer ViewerConfig, project string) bool {
	if viewer.AllowAll {
		return true
	}
	return a.AllowsSubject(viewer.Username, authz.ActionIssueRead, "", "", project)
}

func (a *App) ViewerCanAccessRepo(viewer ViewerConfig, org, repo string) bool {
	if viewer.AllowAll {
		return true
	}
	return a.AllowsSubject(viewer.Username, authz.ActionIssueRead, org, repo, "")
}

func (a *App) VisibleSummary(viewer ViewerConfig) Summary {
	if a == nil {
		return Summary{}
	}
	if viewer.AllowAll {
		return a.Summary()
	}
	return a.VisibleSummaryForSubject(viewer.Username)
}

func (a *App) VisibleSummaryForSubject(subject string) Summary {
	if a == nil {
		return Summary{}
	}
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return Summary{}
	}

	authorizer := a.Authorizer()
	orgs := make(map[string]struct{})
	repos := make(map[string]struct{})
	projects := make(map[string]struct{})
	logSources := make(map[string]struct{})

	for _, projectCfg := range a.Projects {
		project := strings.TrimSpace(projectCfg.Key)
		if project == "" || !authorizer.Allows(subject, authz.ActionIssueRead, a.AccessResource("", "", project)) {
			continue
		}
		projects[strings.ToLower(project)] = struct{}{}
		for _, binding := range projectCfg.RepoBindings {
			org := strings.TrimSpace(binding.Org)
			repo := strings.TrimSpace(binding.Repo)
			if org == "" || repo == "" {
				continue
			}
			repos[strings.ToLower(org+"/"+repo)] = struct{}{}
			orgs[strings.ToLower(org)] = struct{}{}
		}
		for _, env := range projectCfg.Environments {
			if ref := strings.ToLower(strings.TrimSpace(env.SourceRef)); ref != "" {
				logSources[ref] = struct{}{}
			}
		}
	}

	for _, repoCfg := range a.Repos {
		resource := a.AccessResource(repoCfg.Org, repoCfg.Repo, repoCfg.DefaultProject)
		if !authorizer.Allows(subject, authz.ActionIssueRead, resource) {
			continue
		}
		org := strings.TrimSpace(repoCfg.Org)
		repo := strings.TrimSpace(repoCfg.Repo)
		repos[strings.ToLower(org+"/"+repo)] = struct{}{}
		orgs[strings.ToLower(org)] = struct{}{}
		if project := strings.TrimSpace(repoCfg.DefaultProject); project != "" {
			projects[strings.ToLower(project)] = struct{}{}
			if cfg, ok := a.FindProject(project); ok {
				for _, env := range cfg.Environments {
					if ref := strings.ToLower(strings.TrimSpace(env.SourceRef)); ref != "" {
						logSources[ref] = struct{}{}
					}
				}
			}
		}
	}

	return Summary{
		Organizations: len(orgs),
		Repositories:  len(repos),
		Projects:      len(projects),
		LogSources:    len(logSources),
	}
}

func (s SecurityScopeConfig) toAuthzScopes() []authz.Scope {
	scopes := make([]authz.Scope, 0, 1+len(s.Projects)+len(s.Repos))
	if s.All {
		scopes = append(scopes, authz.AllScope())
	}
	for _, project := range s.Projects {
		project = strings.TrimSpace(project)
		if project != "" {
			scopes = append(scopes, authz.ProjectScope(project))
		}
	}
	for _, repo := range s.Repos {
		if strings.TrimSpace(repo.Org) == "" || strings.TrimSpace(repo.Repo) == "" {
			continue
		}
		scopes = append(scopes, authz.RepoScope(repo.Org, repo.Repo))
	}
	return scopes
}

func legacyViewerBinding(viewer ViewerConfig, index int) (authz.Role, authz.Binding, bool) {
	subject := strings.TrimSpace(viewer.Username)
	if subject == "" {
		return authz.Role{}, authz.Binding{}, false
	}

	scopes := make([]authz.Scope, 0, 1+len(viewer.AllowedProjects)+len(viewer.AllowedRepos))
	if viewer.AllowAll {
		scopes = append(scopes, authz.AllScope())
	}
	for _, project := range viewer.AllowedProjects {
		project = strings.TrimSpace(project)
		if project != "" {
			scopes = append(scopes, authz.ProjectScope(project))
		}
	}
	for _, repo := range viewer.AllowedRepos {
		if strings.TrimSpace(repo.Org) == "" || strings.TrimSpace(repo.Repo) == "" {
			continue
		}
		scopes = append(scopes, authz.RepoScope(repo.Org, repo.Repo))
	}
	if len(scopes) == 0 {
		return authz.Role{}, authz.Binding{}, false
	}

	roleName := fmt.Sprintf("__legacy_viewer_%d", index)
	return authz.Role{
			Name:    roleName,
			Actions: authz.ViewerActions(),
			Scopes:  scopes,
		}, authz.Binding{
			Name:     roleName,
			Subjects: []string{subject},
			Roles:    []string{roleName},
		}, true
}

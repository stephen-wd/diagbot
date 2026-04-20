package authz

import "strings"

const AllActions = "*"

const (
	ActionIssueRead     = "issue.read"
	ActionRunRead       = "run.read"
	ActionApprovalRead  = "approval.read"
	ActionEvidenceRead  = "evidence.read"
	ActionArtifactRead  = "artifact.read"
	ActionDiagnosticRun = "diagnostic.run"
)

var defaultViewerActions = []string{
	ActionIssueRead,
	ActionRunRead,
	ActionApprovalRead,
	ActionEvidenceRead,
	ActionArtifactRead,
	ActionDiagnosticRun,
}

type Resource struct {
	Project string
	Org     string
	Repo    string
}

type Scope struct {
	All     bool
	Project string
	Org     string
	Repo    string
}

type Role struct {
	Name    string
	Actions []string
	Scopes  []Scope
}

type Binding struct {
	Name     string
	Subjects []string
	Roles    []string
}

type grant struct {
	actions map[string]struct{}
	scope   Scope
}

type Authorizer struct {
	grantsBySubject map[string][]grant
}

func ViewerActions() []string {
	return append([]string(nil), defaultViewerActions...)
}

func AllScope() Scope {
	return Scope{All: true}
}

func ProjectScope(project string) Scope {
	return Scope{Project: strings.TrimSpace(project)}
}

func RepoScope(org, repo string) Scope {
	return Scope{
		Org:  strings.TrimSpace(org),
		Repo: strings.TrimSpace(repo),
	}
}

func New(roles []Role, bindings []Binding) *Authorizer {
	roleIndex := make(map[string]Role, len(roles))
	for _, role := range roles {
		name := normalize(role.Name)
		if name == "" {
			continue
		}
		role.Name = name
		roleIndex[name] = role
	}

	authorizer := &Authorizer{grantsBySubject: make(map[string][]grant)}
	for _, binding := range bindings {
		compiled := compileBinding(roleIndex, binding)
		for subject, grants := range compiled {
			authorizer.grantsBySubject[subject] = append(authorizer.grantsBySubject[subject], grants...)
		}
	}
	return authorizer
}

func (a *Authorizer) Allows(subject, action string, resource Resource) bool {
	if a == nil {
		return false
	}
	subject = normalize(subject)
	action = normalize(action)
	if subject == "" || action == "" {
		return false
	}
	for _, grant := range a.grantsBySubject[subject] {
		if !grant.scope.matches(resource) {
			continue
		}
		if _, ok := grant.actions[AllActions]; ok {
			return true
		}
		if _, ok := grant.actions[action]; ok {
			return true
		}
	}
	return false
}

func compileBinding(roleIndex map[string]Role, binding Binding) map[string][]grant {
	subjects := make([]string, 0, len(binding.Subjects))
	for _, subject := range binding.Subjects {
		subject = normalize(subject)
		if subject != "" {
			subjects = append(subjects, subject)
		}
	}
	if len(subjects) == 0 {
		return nil
	}

	grants := make([]grant, 0, len(binding.Roles))
	for _, roleName := range binding.Roles {
		role, ok := roleIndex[normalize(roleName)]
		if !ok {
			continue
		}
		roleGrants := compileRole(role)
		grants = append(grants, roleGrants...)
	}
	if len(grants) == 0 {
		return nil
	}

	result := make(map[string][]grant, len(subjects))
	for _, subject := range subjects {
		result[subject] = append(result[subject], grants...)
	}
	return result
}

func compileRole(role Role) []grant {
	actions := make(map[string]struct{}, len(role.Actions))
	for _, action := range role.Actions {
		action = normalize(action)
		if action != "" {
			actions[action] = struct{}{}
		}
	}
	if len(actions) == 0 {
		return nil
	}

	grants := make([]grant, 0, len(role.Scopes))
	for _, scope := range role.Scopes {
		scope = normalizeScope(scope)
		if !scope.valid() {
			continue
		}
		grants = append(grants, grant{
			actions: actions,
			scope:   scope,
		})
	}
	return grants
}

func (s Scope) valid() bool {
	if s.All {
		return true
	}
	if s.Project != "" {
		return true
	}
	return s.Org != "" && s.Repo != ""
}

func (s Scope) matches(resource Resource) bool {
	if s.All {
		return true
	}
	resource = normalizeResource(resource)
	if s.Project != "" && s.Project == resource.Project {
		return true
	}
	return s.Org != "" && s.Repo != "" && s.Org == resource.Org && s.Repo == resource.Repo
}

func normalizeScope(scope Scope) Scope {
	if scope.All {
		return Scope{All: true}
	}
	return Scope{
		Project: normalize(scope.Project),
		Org:     normalize(scope.Org),
		Repo:    normalize(scope.Repo),
	}
}

func normalizeResource(resource Resource) Resource {
	return Resource{
		Project: normalize(resource.Project),
		Org:     normalize(resource.Org),
		Repo:    normalize(resource.Repo),
	}
}

func normalize(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

package authz

import "testing"

func TestAuthorizerAllowsRoleBindingsAcrossProjectAndRepoScopes(t *testing.T) {
	authorizer := New(
		[]Role{
			{
				Name:    "project-reader",
				Actions: []string{ActionIssueRead},
				Scopes:  []Scope{ProjectScope("order-service")},
			},
			{
				Name:    "repo-runner",
				Actions: []string{ActionDiagnosticRun},
				Scopes:  []Scope{RepoScope("acme", "payment-service")},
			},
		},
		[]Binding{
			{
				Name:     "reader-binding",
				Subjects: []string{"engineer@example.com"},
				Roles:    []string{"project-reader", "repo-runner"},
			},
		},
	)

	if !authorizer.Allows("engineer@example.com", ActionIssueRead, Resource{Project: "order-service"}) {
		t.Fatal("expected project scope to allow issue read")
	}
	if authorizer.Allows("engineer@example.com", ActionIssueRead, Resource{Project: "payment-service"}) {
		t.Fatal("did not expect unrelated project access")
	}
	if !authorizer.Allows("engineer@example.com", ActionDiagnosticRun, Resource{Org: "acme", Repo: "payment-service"}) {
		t.Fatal("expected repo scope to allow diagnostic run")
	}
	if authorizer.Allows("engineer@example.com", ActionDiagnosticRun, Resource{Org: "acme", Repo: "order-service"}) {
		t.Fatal("did not expect unrelated repo diagnostic access")
	}
}

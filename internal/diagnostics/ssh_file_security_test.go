package diagnostics

import (
	"context"
	"testing"
)

type mockRunner struct {
	lastArgs []string
}

func (m *mockRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	m.lastArgs = args
	return []byte("output"), nil
}

func TestSSHFileSecurity(t *testing.T) {
	runner := &mockRunner{}
	client := NewSSHFileClient()
	client.runner = runner

	plan := Plan{
		Hosts:       []string{"host-1"},
		LogPaths:    []string{"/var/log/app.log"},
		SourceType:  "ssh_file",
		MaxLines:    10,
	}

	t.Run("DefaultAllowAll", func(t *testing.T) {
		_, err := client.Query(context.Background(), plan)
		if err != nil {
			t.Errorf("expected success with default settings, got %v", err)
		}
	})

	t.Run("BlockedByWhitelist", func(t *testing.T) {
		client.SetAllowedCommands([]string{"cat"}) // Only allow cat
		// DiagBot template starts with "for file in", so it should be blocked unless we explicitly allow it or it matches.
		_, err := client.Query(context.Background(), plan)
		if err == nil {
			t.Error("expected error for non-whitelisted command template, but got nil")
		}
	})

	t.Run("AllowedByWhitelist", func(t *testing.T) {
		client.SetAllowedCommands([]string{"for file in"})
		_, err := client.Query(context.Background(), plan)
		if err != nil {
			t.Errorf("expected success for whitelisted prefix, got %v", err)
		}
	})

	t.Run("Auditing", func(t *testing.T) {
		audited := false
		client.SetAuditor(&testAuditor{callback: func() { audited = true }})
		_, _ = client.Query(context.Background(), plan)
		if !audited {
			t.Error("expected audit log to be called")
		}
	})
}

type testAuditor struct {
	callback func()
}

func (a *testAuditor) Log(ctx context.Context, host, command string, err error) {
	a.callback()
}

package diagnostics

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
)

type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

type AuditLogger interface {
	Log(ctx context.Context, host, command string, err error)
}

type noopAuditor struct{}

func (noopAuditor) Log(context.Context, string, string, error) {}

type LogAuditor struct {
	logger func(format string, v ...any)
}

func NewLogAuditor(logger func(format string, v ...any)) *LogAuditor {
	if logger == nil {
		return nil
	}
	return &LogAuditor{logger: logger}
}

func (a *LogAuditor) Log(_ context.Context, host, command string, err error) {
	status := "success"
	if err != nil {
		status = fmt.Sprintf("failed: %v", err)
	}
	a.logger("[AUDIT] host=%s status=%q cmd=%q", host, status, command)
}

type execRunner struct{}

type SSHFileClient struct {
	binary          string
	runner          CommandRunner
	allowedCommands []string
	auditor         AuditLogger
}

type hostQueryResult struct {
	host  string
	lines []string
	err   error
}

func NewSSHFileClient() *SSHFileClient {
	return &SSHFileClient{
		binary:  "ssh",
		runner:  execRunner{},
		auditor: noopAuditor{},
	}
}

func (c *SSHFileClient) SetAllowedCommands(commands []string) {
	c.allowedCommands = commands
}

func (c *SSHFileClient) SetAuditor(auditor AuditLogger) {
	if auditor == nil {
		auditor = noopAuditor{}
	}
	c.auditor = auditor
}

func (execRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	return cmd.CombinedOutput()
}

func (c *SSHFileClient) Query(ctx context.Context, plan Plan) (QueryResult, error) {
	if len(plan.Hosts) == 0 || len(plan.LogPaths) == 0 {
		return QueryResult{}, fmt.Errorf("ssh_file plan requires hosts and log paths")
	}

	results := make(chan hostQueryResult, len(plan.Hosts))
	var wg sync.WaitGroup
	for _, host := range plan.Hosts {
		host := host
		wg.Add(1)
		go func() {
			defer wg.Done()
			lines, err := c.queryHost(ctx, host, plan)
			results <- hostQueryResult{host: host, lines: lines, err: err}
		}()
	}

	wg.Wait()
	close(results)

	allLines := make([]string, 0, max(1, plan.MaxLines))
	failures := make([]string, 0)
	for result := range results {
		if result.err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", result.host, result.err))
			continue
		}
		for _, line := range result.lines {
			if plan.MaxLines > 0 && len(allLines) >= plan.MaxLines {
				break
			}
			allLines = append(allLines, line)
		}
	}

	if len(allLines) == 0 && len(failures) > 0 {
		return QueryResult{}, fmt.Errorf("ssh query failed: %s", strings.Join(failures, "; "))
	}

	sampleLimit := min(5, len(allLines))
	return QueryResult{
		LineCount:   len(allLines),
		Lines:       append([]string(nil), allLines...),
		SampleLines: append([]string(nil), allLines[:sampleLimit]...),
		Truncated:   len(allLines) > sampleLimit,
	}, nil
}

func (c *SSHFileClient) queryHost(ctx context.Context, host string, plan Plan) ([]string, error) {
	rawCmd := buildSSHFileCommand(plan)
	if !c.isCommandSafe(rawCmd) {
		err := fmt.Errorf("ssh_file: command blocked by security policy")
		c.audit(ctx, host, rawCmd, err)
		return nil, err
	}

	args := make([]string, 0, 6)
	if strings.TrimSpace(plan.Bastion) != "" {
		args = append(args, "-J", plan.Bastion)
	}
	if plan.SSHPort > 0 {
		args = append(args, "-p", fmt.Sprintf("%d", plan.SSHPort))
	}
	args = append(args, host, "sh -c "+shellSingleQuote(rawCmd))

	output, err := c.runner.Run(ctx, c.binary, args...)
	c.audit(ctx, host, rawCmd, err)
	if err != nil {
		trimmed := strings.TrimSpace(string(output))
		if trimmed == "" {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %s", err, trimmed)
	}

	lines := splitLines(output)
	for i := range lines {
		lines[i] = "[" + host + "] " + lines[i]
	}
	return lines, nil
}

func (c *SSHFileClient) audit(ctx context.Context, host, command string, err error) {
	if c.auditor != nil {
		c.auditor.Log(ctx, host, command, err)
	}
}

func (c *SSHFileClient) isCommandSafe(cmd string) bool {
	if len(c.allowedCommands) == 0 {
		return true // Default allow if no whitelist configured
	}

	trimmed := strings.TrimSpace(cmd)
	for _, allowed := range c.allowedCommands {
		if strings.HasPrefix(trimmed, allowed) {
			return true
		}
	}
	return false
}

func buildSSHFileCommand(plan Plan) string {
	pathSpec := strings.Join(plan.LogPaths, " ")
	maxLines := max(1, plan.MaxLines)
	if len(plan.SearchTerms) == 0 {
		return fmt.Sprintf(`for file in %s; do
  [ -r "$file" ] || continue
  tail -n %d "$file"
done | tail -n %d`, pathSpec, maxLines, maxLines)
	}

	grepTerms := make([]string, 0, len(plan.SearchTerms))
	for _, term := range plan.SearchTerms {
		grepTerms = append(grepTerms, "-e "+shellSingleQuote(term))
	}

	return fmt.Sprintf(`for file in %s; do
  [ -r "$file" ] || continue
  grep -h -F %s -- "$file" 2>/dev/null || true
done | tail -n %d`, pathSpec, strings.Join(grepTerms, " "), maxLines)
}

func splitLines(output []byte) []string {
	raw := bytes.Split(output, []byte("\n"))
	lines := make([]string, 0, len(raw))
	for _, line := range raw {
		value := strings.TrimSpace(string(line))
		if value == "" {
			continue
		}
		lines = append(lines, compactLogLine(value))
	}
	return lines
}

func shellSingleQuote(value string) string {
	return "'" + strings.ReplaceAll(value, `'`, `'"'"'`) + "'"
}

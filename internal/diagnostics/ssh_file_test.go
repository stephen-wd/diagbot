package diagnostics

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeRunner struct {
	outputs map[string][]byte
	errs    map[string]error
	calls   [][]string
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	call := append([]string{name}, args...)
	f.calls = append(f.calls, call)
	host := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "-J" || args[i] == "-p" {
			i++
			continue
		}
		if args[i] == "sh" || args[i] == "-c" || strings.HasPrefix(args[i], "-") {
			continue
		}
		host = args[i]
		break
	}
	return f.outputs[host], f.errs[host]
}

func TestSSHFileClientQueryAggregatesHosts(t *testing.T) {
	runner := &fakeRunner{
		outputs: map[string][]byte{
			"deploy@app-1": []byte("first line\nsecond line\n"),
			"deploy@app-2": []byte("third line\n"),
		},
		errs: map[string]error{},
	}
	client := &SSHFileClient{binary: "ssh", runner: runner}

	result, err := client.Query(context.Background(), Plan{
		SourceType:  "ssh_file",
		Bastion:     "bastion.internal",
		SSHPort:     2022,
		Hosts:       []string{"deploy@app-1", "deploy@app-2"},
		LogPaths:    []string{"/var/log/app.log", "/data/logs/*.log"},
		SearchTerms: []string{"abc123"},
		MaxLines:    10,
		Timeout:     5 * time.Second,
	})
	if err != nil {
		t.Fatalf("query ssh file client: %v", err)
	}

	if result.LineCount != 3 {
		t.Fatalf("expected 3 lines, got %d", result.LineCount)
	}
	if len(runner.calls) != 2 {
		t.Fatalf("expected 2 ssh calls, got %d", len(runner.calls))
	}
	if !strings.Contains(strings.Join(runner.calls[0], " "), "-J bastion.internal") {
		t.Fatalf("expected jump host in ssh command, got %v", runner.calls[0])
	}
	if !strings.Contains(strings.Join(runner.calls[0], " "), "-p 2022") {
		t.Fatalf("expected ssh port in ssh command, got %v", runner.calls[0])
	}
	if !strings.HasPrefix(result.SampleLines[0], "[deploy@app-") {
		t.Fatalf("expected host-prefixed sample lines, got %v", result.SampleLines)
	}
}

func TestSSHFileClientQueryReturnsErrorWhenAllHostsFail(t *testing.T) {
	runner := &fakeRunner{
		outputs: map[string][]byte{},
		errs: map[string]error{
			"deploy@app-1": errors.New("ssh failed"),
		},
	}
	client := &SSHFileClient{binary: "ssh", runner: runner}

	_, err := client.Query(context.Background(), Plan{
		SourceType: "ssh_file",
		Hosts:      []string{"deploy@app-1"},
		LogPaths:   []string{"/var/log/app.log"},
		MaxLines:   10,
	})
	if err == nil {
		t.Fatal("expected ssh query error")
	}
}

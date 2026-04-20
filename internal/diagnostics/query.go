package diagnostics

import (
	"context"
	"fmt"
	"strings"
)

type RoutingClient struct {
	loki    QueryClient
	sshFile QueryClient
}

func NewRoutingClient(loki QueryClient, sshFile QueryClient) QueryClient {
	if loki == nil {
		loki = NoopQueryClient{}
	}
	if sshFile == nil {
		sshFile = NoopQueryClient{}
	}
	return RoutingClient{
		loki:    loki,
		sshFile: sshFile,
	}
}

func (c RoutingClient) Query(ctx context.Context, plan Plan) (QueryResult, error) {
	switch strings.ToLower(plan.SourceType) {
	case "loki":
		return c.loki.Query(ctx, plan)
	case "ssh_file":
		return c.sshFile.Query(ctx, plan)
	default:
		return QueryResult{}, fmt.Errorf("unsupported diagnostic source type %q", plan.SourceType)
	}
}

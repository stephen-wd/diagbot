package diagnostics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var ErrQueryClientNotConfigured = errors.New("diagnostic query client not configured")

type QueryClient interface {
	Query(ctx context.Context, plan Plan) (QueryResult, error)
}

type QueryResult struct {
	LineCount   int
	Lines       []string
	SampleLines []string
	Truncated   bool
}

type NoopQueryClient struct{}

type LokiClient struct {
	baseURL    *url.URL
	httpClient *http.Client
	tenantID   string
	token      string
}

type lokiQueryResponse struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Stream map[string]string `json:"stream"`
			Values [][]string        `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

func NewLokiClient(baseURL, tenantID, token string) (*LokiClient, error) {
	if strings.TrimSpace(baseURL) == "" {
		return nil, ErrQueryClientNotConfigured
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, err
	}
	return &LokiClient{
		baseURL: parsed,
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
		tenantID: strings.TrimSpace(tenantID),
		token:    strings.TrimSpace(token),
	}, nil
}

func (NoopQueryClient) Query(context.Context, Plan) (QueryResult, error) {
	return QueryResult{}, ErrQueryClientNotConfigured
}

func (c *LokiClient) Query(ctx context.Context, plan Plan) (QueryResult, error) {
	ref := *c.baseURL
	ref.Path = strings.TrimRight(ref.Path, "/") + "/loki/api/v1/query_range"

	query := ref.Query()
	query.Set("query", plan.Query)
	query.Set("start", strconv.FormatInt(plan.StartAt.UnixNano(), 10))
	query.Set("end", strconv.FormatInt(plan.EndAt.UnixNano(), 10))
	query.Set("limit", strconv.Itoa(max(1, plan.MaxLines)))
	query.Set("direction", "backward")
	ref.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ref.String(), nil)
	if err != nil {
		return QueryResult{}, err
	}
	if c.tenantID != "" {
		req.Header.Set("X-Scope-OrgID", c.tenantID)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return QueryResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return QueryResult{}, fmt.Errorf("loki returned %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}

	var payload lokiQueryResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return QueryResult{}, err
	}

	lines := make([]string, 0, plan.MaxLines)
	for _, stream := range payload.Data.Result {
		for _, pair := range stream.Values {
			if len(pair) < 2 {
				continue
			}
			lines = append(lines, compactLogLine(pair[1]))
		}
	}

	sampleLimit := min(5, len(lines))
	samples := append([]string(nil), lines[:sampleLimit]...)
	return QueryResult{
		LineCount:   len(lines),
		Lines:       append([]string(nil), lines...),
		SampleLines: samples,
		Truncated:   len(lines) > sampleLimit || (plan.MaxLines > 0 && len(lines) >= plan.MaxLines),
	}, nil
}

func compactLogLine(line string) string {
	line = strings.TrimSpace(line)
	if len(line) <= 240 {
		return line
	}
	return line[:237] + "..."
}

package parser

import (
	"context"
	"testing"
	"time"

	"git.y9i.net/tools/diagbot/internal/domain"
)

func TestParseMarkdownStructuredIssue(t *testing.T) {
	result := ParseMarkdown(ParseInput{
		Body: `### Environment
prod

### Time Range
2026-04-17 10:20 ~ 10:35 UTC+7

### Identifier Type
trace_id

### Identifier Value
abc123

### Severity
sev2

### Symptom
POST /api/orders returned 500`,
		DefaultProject:             "order-service",
		DefaultSeverity:            "sev3",
		DefaultTimeRanges:          map[string]string{"default": "2h", "prod": "30m"},
		ReferenceTime:              mustParseTime(t, "2026-04-17T10:30:00Z"),
		RequireEnvironment:         true,
		RequireIdentifierOrSymptom: true,
		Aliases:                    defaultAliases(),
		AllowedEnvironments:        []string{"dev", "test", "prod"},
		AllowedIdentifierTypes:     []string{"trace_id", "request_id", "user_id", "order_id", "none"},
	})

	if len(result.MissingFields) != 0 {
		t.Fatalf("expected no missing fields, got %v", result.MissingFields)
	}
	if result.Fields.Environment != "prod" {
		t.Fatalf("expected prod environment, got %q", result.Fields.Environment)
	}
	if result.Fields.IdentifierValue != "abc123" {
		t.Fatalf("expected identifier value abc123, got %q", result.Fields.IdentifierValue)
	}
	if result.NeedsAIFallback {
		t.Fatal("expected parser to avoid AI fallback")
	}
}

func TestParseMarkdownAliasAndInference(t *testing.T) {
	result := ParseMarkdown(ParseInput{
		Body: `### 环境
test

### 时间范围
last 30m

### 现象描述
checkout failed, trace_id=trace-xyz`,
		DefaultProject:             "checkout-service",
		DefaultSeverity:            "sev3",
		DefaultTimeRanges:          map[string]string{"default": "2h"},
		ReferenceTime:              mustParseTime(t, "2026-04-17T10:30:00Z"),
		RequireEnvironment:         true,
		RequireIdentifierOrSymptom: true,
		Aliases: FieldAliases{
			"environment":      {"Environment", "环境"},
			"time_range":       {"Time Range", "时间范围"},
			"identifier_type":  {"Identifier Type"},
			"identifier_value": {"Identifier Value"},
			"symptom":          {"Symptom", "现象描述"},
		},
		AllowedEnvironments:    []string{"dev", "test", "prod"},
		AllowedIdentifierTypes: []string{"trace_id", "request_id", "user_id", "order_id", "none"},
	})

	if result.Fields.Environment != "test" {
		t.Fatalf("expected test environment, got %q", result.Fields.Environment)
	}
	if result.Fields.IdentifierType != "trace_id" {
		t.Fatalf("expected inferred trace_id, got %q", result.Fields.IdentifierType)
	}
	if result.Fields.IdentifierValue != "trace-xyz" {
		t.Fatalf("expected inferred identifier value, got %q", result.Fields.IdentifierValue)
	}
}

func TestResolveUsesFallbackToFillEnvironment(t *testing.T) {
	result := Resolve(context.Background(), ParseInput{
		Body:                       `昨天下午订单创建失败，trace_id=trace-xyz`,
		DefaultProject:             "order-service",
		DefaultSeverity:            "sev3",
		DefaultTimeRanges:          map[string]string{"default": "2h", "test": "2h"},
		ReferenceTime:              mustParseTime(t, "2026-04-17T10:30:00Z"),
		RequireEnvironment:         true,
		RequireIdentifierOrSymptom: true,
		Aliases:                    defaultAliases(),
		AllowedEnvironments:        []string{"dev", "test", "prod"},
		AllowedIdentifierTypes:     []string{"trace_id", "request_id", "user_id", "order_id", "none"},
	}, fallbackParserFunc(func(_ context.Context, _ ParseInput, partial domain.ParseResult) (domain.ParseResult, error) {
		return domain.ParseResult{
			Fields: domain.IssueFields{
				Environment:  "test",
				TimeRangeRaw: "last 24h",
				Symptom:      "订单创建失败",
			},
		}, nil
	}))

	if result.Fields.Environment != "test" {
		t.Fatalf("expected fallback to fill environment, got %q", result.Fields.Environment)
	}
	if len(result.MissingFields) != 0 {
		t.Fatalf("expected fallback to remove missing fields, got %v", result.MissingFields)
	}
	if result.NeedsAIFallback {
		t.Fatal("expected completed result to stop requiring AI fallback")
	}
}

func TestMissingFieldPrompts(t *testing.T) {
	prompts := MissingFieldPrompts([]string{"environment", "identifier_or_symptom"})
	if len(prompts) != 2 {
		t.Fatalf("expected 2 prompts, got %v", prompts)
	}
}

func TestParseMarkdownDefaultsTimeRangeAndSeverity(t *testing.T) {
	result := ParseMarkdown(ParseInput{
		Title:                      "[diag] 订单创建失败",
		Body:                       "订单创建失败，trace_id=trace-xyz",
		DefaultProject:             "order-service",
		DefaultSeverity:            "sev3",
		DefaultTimeRanges:          map[string]string{"default": "2h", "test": "2h"},
		ReferenceTime:              mustParseTime(t, "2026-04-17T10:30:00Z"),
		RequireEnvironment:         true,
		RequireIdentifierOrSymptom: true,
		Aliases:                    defaultAliases(),
		AllowedEnvironments:        []string{"dev", "test", "prod"},
		AllowedIdentifierTypes:     []string{"trace_id", "request_id", "user_id", "order_id", "none"},
	})

	if !result.NeedsAIFallback {
		t.Fatal("expected missing environment to still require follow-up")
	}
	if result.Fields.TimeRangeRaw == "" {
		t.Fatal("expected time_range default to be applied")
	}
	if result.Fields.Severity != "sev3" {
		t.Fatalf("expected default severity sev3, got %q", result.Fields.Severity)
	}
	if len(result.DefaultsApplied) < 2 {
		t.Fatalf("expected defaults applied, got %v", result.DefaultsApplied)
	}
}

func TestParseMarkdownIgnoresNonDiagnosticIssue(t *testing.T) {
	result := ParseMarkdown(ParseInput{
		Title:                      "[feature request] 新增订单导出能力",
		Body:                       "希望新增一个订单导出功能，方便运营使用",
		DefaultProject:             "order-service",
		DefaultTimeRanges:          map[string]string{"default": "2h"},
		ReferenceTime:              mustParseTime(t, "2026-04-17T10:30:00Z"),
		RequireEnvironment:         true,
		RequireIdentifierOrSymptom: true,
		Aliases:                    defaultAliases(),
		AllowedEnvironments:        []string{"dev", "test", "prod"},
		AllowedIdentifierTypes:     []string{"trace_id", "request_id", "user_id", "order_id", "none"},
	})

	if result.NeedsDiagnosticContext {
		t.Fatal("expected feature request to skip diagnostic context")
	}
	if result.IssueType != "change_request" {
		t.Fatalf("expected change_request issue type, got %q", result.IssueType)
	}
	if len(result.MissingFields) != 0 {
		t.Fatalf("expected no follow-up prompts for non-diagnostic issue, got %v", result.MissingFields)
	}
}

func TestExtractImageURLs(t *testing.T) {
	urls := ExtractImageURLs(`![shot](https://example.com/a.png)
<img src="https://example.com/b.jpg" alt="screenshot" />
![dup](https://example.com/a.png)`)

	if len(urls) != 2 {
		t.Fatalf("expected 2 unique image urls, got %v", urls)
	}
	if urls[0] != "https://example.com/a.png" || urls[1] != "https://example.com/b.jpg" {
		t.Fatalf("unexpected image urls: %v", urls)
	}
}

func TestParseMarkdownInfersIdentifierFromComments(t *testing.T) {
	result := ParseMarkdown(ParseInput{
		Title:                      "[diag] 任务失败",
		Body:                       "请帮忙排查",
		Comments:                   []domain.IssueCommentInput{{Body: "补充线索：trace_id=trace-from-comment"}},
		DefaultProject:             "order-service",
		DefaultSeverity:            "sev3",
		DefaultTimeRanges:          map[string]string{"default": "2h"},
		ReferenceTime:              mustParseTime(t, "2026-04-17T10:30:00Z"),
		RequireEnvironment:         true,
		RequireIdentifierOrSymptom: true,
		Aliases:                    defaultAliases(),
		AllowedEnvironments:        []string{"dev", "test", "prod"},
		AllowedIdentifierTypes:     []string{"trace_id", "request_id", "user_id", "order_id", "none"},
	})

	if result.Fields.IdentifierType != "trace_id" {
		t.Fatalf("expected trace_id from comments, got %q", result.Fields.IdentifierType)
	}
	if result.Fields.IdentifierValue != "trace-from-comment" {
		t.Fatalf("expected identifier from comments, got %q", result.Fields.IdentifierValue)
	}
}

func TestParseMarkdownInfersEnvironmentFromLatestComment(t *testing.T) {
	result := ParseMarkdown(ParseInput{
		Title:                      "【tasks】任务进度为100%，状态显示为失败，原因待查",
		Body:                       "项目ID：94216080445441",
		Comments:                   []domain.IssueCommentInput{{Body: "先补充背景"}, {Body: "dev env", AuthorLogin: "stephen-wd", CreatedAt: "2026-04-17T10:10:30Z"}},
		DefaultProject:             "diagbot",
		DefaultSeverity:            "sev3",
		DefaultTimeRanges:          map[string]string{"default": "2h"},
		ReferenceTime:              mustParseTime(t, "2026-04-17T10:30:00Z"),
		RequireEnvironment:         true,
		RequireIdentifierOrSymptom: true,
		Aliases:                    defaultAliases(),
		AllowedEnvironments:        []string{"dev", "test", "prod"},
		AllowedIdentifierTypes:     []string{"trace_id", "request_id", "user_id", "order_id", "none"},
	})

	if result.Fields.Environment != "dev" {
		t.Fatalf("expected environment dev from latest comment, got %q", result.Fields.Environment)
	}
	if result.Fields.Symptom != "任务进度为100%，状态显示为失败，原因待查" {
		t.Fatalf("expected symptom fallback from title, got %q", result.Fields.Symptom)
	}
}

func TestResolveAllowsAIToOverrideIssueType(t *testing.T) {
	result := Resolve(context.Background(), ParseInput{
		Org:                        "WeDevote",
		Repo:                       "rhema",
		Title:                      "【翻译校对】System Markers系统标记的显示隐藏目前没有生效",
		Body:                       "",
		DefaultProject:             "rhema",
		DefaultTimeRanges:          map[string]string{"default": "2h"},
		ReferenceTime:              mustParseTime(t, "2026-04-13T01:20:54Z"),
		PreferAIFirst:              true,
		RequireEnvironment:         true,
		RequireIdentifierOrSymptom: true,
		Aliases:                    defaultAliases(),
		AllowedEnvironments:        []string{"dev", "test", "prod"},
		AllowedIdentifierTypes:     []string{"trace_id", "request_id", "user_id", "order_id", "none"},
	}, fallbackParserFunc(func(_ context.Context, _ ParseInput, _ domain.ParseResult) (domain.ParseResult, error) {
		return domain.ParseResult{
			IssueType:              "product_issue",
			NeedsDiagnosticContext: false,
			Confidence:             0.91,
			Fields: domain.IssueFields{
				Symptom: "System Markers 显示隐藏没有生效",
			},
		}, nil
	}))

	if result.IssueType != "product_issue" {
		t.Fatalf("expected product_issue, got %q", result.IssueType)
	}
	if result.NeedsDiagnosticContext {
		t.Fatal("expected AI override to skip runtime diagnostics")
	}
	if len(result.MissingFields) != 0 {
		t.Fatalf("expected no missing fields for product_issue, got %v", result.MissingFields)
	}
	if result.Confidence != 0.91 {
		t.Fatalf("expected AI confidence 0.91, got %v", result.Confidence)
	}
}

type fallbackParserFunc func(context.Context, ParseInput, domain.ParseResult) (domain.ParseResult, error)

func (f fallbackParserFunc) Complete(ctx context.Context, input ParseInput, partial domain.ParseResult) (domain.ParseResult, error) {
	return f(ctx, input, partial)
}

func mustParseTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("parse time: %v", err)
	}
	return parsed
}

func defaultAliases() FieldAliases {
	return FieldAliases{
		"environment":      {"Environment"},
		"time_range":       {"Time Range"},
		"identifier_type":  {"Identifier Type"},
		"identifier_value": {"Identifier Value"},
		"severity":         {"Severity"},
		"symptom":          {"Symptom"},
	}
}

package parser

import "testing"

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
		DefaultProject:         "order-service",
		Aliases:                defaultAliases(),
		AllowedEnvironments:    []string{"dev", "test", "prod"},
		AllowedIdentifierTypes: []string{"trace_id", "request_id", "user_id", "order_id", "none"},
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
		DefaultProject: "checkout-service",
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

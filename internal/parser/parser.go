package parser

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"git.y9i.net/tools/diagbot/internal/domain"
)

type FieldAliases map[string][]string

type ParseInput struct {
	Title                  string
	Body                   string
	DefaultProject         string
	Aliases                FieldAliases
	AllowedEnvironments    []string
	AllowedIdentifierTypes []string
}

type FallbackParser interface {
	Complete(ctx context.Context, input ParseInput, partial domain.ParseResult) (domain.ParseResult, error)
}

var identifierPatterns = map[string]*regexp.Regexp{
	"trace_id":   regexp.MustCompile(`(?i)\btrace[_-]?id\b[\s:=]+([a-zA-Z0-9._:-]+)`),
	"request_id": regexp.MustCompile(`(?i)\brequest[_-]?id\b[\s:=]+([a-zA-Z0-9._:-]+)`),
	"user_id":    regexp.MustCompile(`(?i)\buser[_-]?id\b[\s:=]+([a-zA-Z0-9._:-]+)`),
	"order_id":   regexp.MustCompile(`(?i)\border[_-]?id\b[\s:=]+([a-zA-Z0-9._:-]+)`),
}

func ParseMarkdown(input ParseInput) domain.ParseResult {
	sections := splitSections(input.Body)
	fields := domain.IssueFields{
		Project: input.DefaultProject,
	}

	for field, aliases := range input.Aliases {
		value, ok := lookupSection(sections, aliases)
		if !ok {
			continue
		}

		switch field {
		case "project":
			fields.Project = value
		case "environment":
			fields.Environment = strings.ToLower(value)
		case "time_range":
			fields.TimeRangeRaw = value
		case "identifier_type":
			fields.IdentifierType = strings.ToLower(value)
		case "identifier_value":
			fields.IdentifierValue = value
		case "severity":
			fields.Severity = strings.ToLower(value)
		case "symptom":
			fields.Symptom = value
		case "extra_context":
			fields.ExtraContext = value
		}
	}

	if fields.IdentifierType == "" || fields.IdentifierType == "none" {
		inferredType, inferredValue := inferIdentifier(fields.Symptom + "\n" + fields.ExtraContext + "\n" + input.Body)
		if fields.IdentifierType == "" && inferredType != "" {
			fields.IdentifierType = inferredType
		}
		if fields.IdentifierValue == "" && inferredValue != "" {
			fields.IdentifierValue = inferredValue
		}
	}

	missing := make([]string, 0, 4)
	if fields.Project == "" {
		missing = append(missing, "project")
	}
	if !containsFold(input.AllowedEnvironments, fields.Environment) {
		missing = append(missing, "environment")
	}
	if strings.TrimSpace(fields.TimeRangeRaw) == "" {
		missing = append(missing, "time_range")
	}
	if strings.TrimSpace(fields.Symptom) == "" {
		missing = append(missing, "symptom")
	}
	if fields.IdentifierType == "" {
		missing = append(missing, "identifier_type")
	}
	if fields.IdentifierType != "" && fields.IdentifierType != "none" && !containsFold(input.AllowedIdentifierTypes, fields.IdentifierType) {
		missing = append(missing, "identifier_type")
	}
	if fields.IdentifierType != "" && fields.IdentifierType != "none" && strings.TrimSpace(fields.IdentifierValue) == "" {
		missing = append(missing, "identifier_value")
	}

	return domain.ParseResult{
		Fields:          fields,
		MissingFields:   dedupe(missing),
		Confidence:      confidenceFor(fields, missing),
		NeedsAIFallback: len(missing) > 0 || len(sections) == 0,
	}
}

func splitSections(body string) map[string]string {
	sections := make(map[string]string)
	lines := strings.Split(body, "\n")
	current := ""
	var buf []string

	flush := func() {
		if current == "" {
			return
		}
		sections[current] = cleanValue(strings.Join(buf, "\n"))
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "### ") {
			flush()
			current = normalizeHeading(strings.TrimPrefix(trimmed, "### "))
			buf = buf[:0]
			continue
		}
		if current != "" {
			buf = append(buf, line)
		}
	}

	flush()
	return sections
}

func lookupSection(sections map[string]string, aliases []string) (string, bool) {
	for _, alias := range aliases {
		if value, ok := sections[normalizeHeading(alias)]; ok && value != "" {
			return value, true
		}
	}
	return "", false
}

func normalizeHeading(value string) string {
	value = strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(value, ":"), "："))
	value = strings.ToLower(value)
	value = strings.Join(strings.Fields(value), " ")
	return value
}

func cleanValue(value string) string {
	value = strings.TrimSpace(value)
	switch value {
	case "", "_No response_", "```", "```\n```":
		return ""
	}
	return strings.TrimSpace(strings.Trim(value, "`"))
}

func inferIdentifier(value string) (string, string) {
	for kind, pattern := range identifierPatterns {
		match := pattern.FindStringSubmatch(value)
		if len(match) == 2 {
			return kind, match[1]
		}
	}
	return "", ""
}

func containsFold(values []string, target string) bool {
	for _, value := range values {
		if strings.EqualFold(value, target) {
			return true
		}
	}
	return false
}

func dedupe(values []string) []string {
	if len(values) == 0 {
		return nil
	}

	seen := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || slices.Contains(seen, value) {
			continue
		}
		seen = append(seen, value)
	}
	return seen
}

func confidenceFor(fields domain.IssueFields, missing []string) float64 {
	score := 0.2
	if fields.Project != "" {
		score += 0.15
	}
	if fields.Environment != "" {
		score += 0.2
	}
	if fields.TimeRangeRaw != "" {
		score += 0.2
	}
	if fields.Symptom != "" {
		score += 0.15
	}
	if fields.IdentifierType != "" {
		score += 0.1
	}
	if fields.IdentifierValue != "" || fields.IdentifierType == "none" {
		score += 0.1
	}
	if len(missing) > 0 {
		score -= float64(len(missing)) * 0.1
	}
	if score < 0 {
		return 0
	}
	if score > 1 {
		return 1
	}
	return score
}

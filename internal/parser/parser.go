package parser

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"git.y9i.net/tools/diagbot/internal/domain"
)

type FieldAliases map[string][]string

type ParseInput struct {
	Org                        string
	Repo                       string
	Title                      string
	Body                       string
	Comments                   []domain.IssueCommentInput
	ImageURLs                  []string
	DefaultProject             string
	DefaultSeverity            string
	DefaultTimeRanges          map[string]string
	ReferenceTime              time.Time
	PreferAIFirst              bool
	RequireEnvironment         bool
	RequireTimeRange           bool
	RequireIdentifierOrSymptom bool
	Aliases                    FieldAliases
	NonDiagnosticTitlePrefixes []string
	NonDiagnosticKeywords      []string
	AllowedEnvironments        []string
	AllowedIdentifierTypes     []string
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

var markdownImagePattern = regexp.MustCompile(`!\[[^\]]*\]\(([^)\s]+)`)
var htmlImagePattern = regexp.MustCompile(`(?i)<img[^>]+src=["']([^"']+)["']`)
var leadingModulePrefixPattern = regexp.MustCompile(`^\s*[\[\(【][^]\)】]{1,40}[\]\)】]\s*`)

var diagnosticKeywords = []string{
	"error", "bug", "failure", "failed", "timeout", "exception", "panic", "fatal",
	"报错", "错误", "异常", "失败", "超时", "故障", "无法", "500", "502", "503", "504",
}

var nonDiagnosticKeywords = []string{
	"feature request", "enhancement", "improvement", "optimize", "optimization", "refactor",
	"需求", "优化", "新增", "增强", "改进", "重构", "方案", "设计",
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

	commentText := flattenCommentBodies(input.Comments)
	if fields.Environment == "" {
		fields.Environment = inferEnvironment(input.AllowedEnvironments, input.Title, input.Body, input.Comments)
	}
	if fields.Symptom == "" {
		fields.Symptom = inferSymptom(input.Title, input.Comments)
	}

	if fields.IdentifierType == "" || fields.IdentifierType == "none" {
		inferredType, inferredValue := inferIdentifier(fields.Symptom + "\n" + fields.ExtraContext + "\n" + input.Body + "\n" + commentText)
		if fields.IdentifierType == "" && inferredType != "" {
			fields.IdentifierType = inferredType
		}
		if fields.IdentifierValue == "" && inferredValue != "" {
			fields.IdentifierValue = inferredValue
		}
	}

	return finalizeResult(input, fields, len(sections) == 0)
}

func Resolve(ctx context.Context, input ParseInput, fallback FallbackParser) domain.ParseResult {
	result := ParseMarkdown(input)
	if fallback == nil || (!input.PreferAIFirst && !result.NeedsAIFallback) {
		return result
	}

	completed, err := fallback.Complete(ctx, input, result)
	if err != nil {
		return result
	}

	fields := mergeFields(result.Fields, completed.Fields)
	final := finalizeResult(input, fields, false)
	if completed.IssueType != "" {
		final.IssueType = completed.IssueType
		final.NeedsDiagnosticContext = completed.NeedsDiagnosticContext
		if !completed.NeedsDiagnosticContext {
			final.MissingFields = nil
			final.NeedsAIFallback = false
		}
	}
	if completed.Confidence > 0 {
		final.Confidence = completed.Confidence
	}
	return final
}

func MissingFieldPrompts(missing []string) []string {
	prompts := make([]string, 0, len(missing))
	for _, field := range dedupe(missing) {
		switch field {
		case "environment":
			prompts = append(prompts, "请补充环境，例如 dev、test 或 prod")
		case "time_range":
			prompts = append(prompts, "请补充问题发生时间范围，例如 last 30m 或 2026-04-17 10:20 ~ 10:35 UTC+7")
		case "identifier_or_symptom":
			prompts = append(prompts, "请补充至少一个定位线索：trace_id、request_id、user_id，或更具体的错误现象")
		case "identifier_type":
			prompts = append(prompts, "请补充可用于检索日志的标识类型，例如 trace_id、request_id、user_id 或 none")
		case "identifier_value":
			prompts = append(prompts, "请补充标识值，例如 trace_id 或 request_id")
		case "symptom":
			prompts = append(prompts, "请补充具体现象，例如接口、报错信息或受影响操作")
		case "project":
			prompts = append(prompts, "请确认对应项目；如果 issue 已在正确 repo 中，系统会优先使用 repo 绑定的项目配置")
		}
	}
	return prompts
}

func finalizeResult(input ParseInput, fields domain.IssueFields, noStructuredSections bool) domain.ParseResult {
	fields.Project = strings.TrimSpace(fields.Project)
	fields.Environment = strings.ToLower(strings.TrimSpace(fields.Environment))
	fields.IdentifierType = strings.ToLower(strings.TrimSpace(fields.IdentifierType))
	fields.IdentifierValue = strings.TrimSpace(fields.IdentifierValue)
	fields.Severity = strings.ToLower(strings.TrimSpace(fields.Severity))
	fields.TimeRangeRaw = strings.TrimSpace(fields.TimeRangeRaw)
	fields.Symptom = strings.TrimSpace(fields.Symptom)
	fields.ExtraContext = strings.TrimSpace(fields.ExtraContext)

	defaultsApplied := make([]string, 0, 2)
	if fields.Severity == "" && strings.TrimSpace(input.DefaultSeverity) != "" {
		fields.Severity = strings.ToLower(strings.TrimSpace(input.DefaultSeverity))
		defaultsApplied = append(defaultsApplied, "severity")
	}
	if fields.TimeRangeRaw == "" {
		if estimated, ok := estimateTimeRange(input.ReferenceTime, defaultTimeRangeSpec(input.DefaultTimeRanges, fields.Environment)); ok {
			fields.TimeRangeRaw = estimated
			defaultsApplied = append(defaultsApplied, "time_range")
		}
	}

	issueType, needsDiagnosticContext := classifyIssue(input)
	if !needsDiagnosticContext {
		return domain.ParseResult{
			Fields:                 fields,
			IssueType:              issueType,
			NeedsDiagnosticContext: false,
			DefaultsApplied:        dedupe(defaultsApplied),
			Confidence:             0.95,
			NeedsAIFallback:        false,
		}
	}

	missing := make([]string, 0, 4)
	if fields.Project == "" {
		missing = append(missing, "project")
	}
	if input.RequireEnvironment && !containsFold(input.AllowedEnvironments, fields.Environment) {
		missing = append(missing, "environment")
	}
	if input.RequireTimeRange && strings.TrimSpace(fields.TimeRangeRaw) == "" {
		missing = append(missing, "time_range")
	}
	hasSymptom := strings.TrimSpace(fields.Symptom) != ""
	hasIdentifier := fields.IdentifierType == "none" || (fields.IdentifierType != "" && strings.TrimSpace(fields.IdentifierValue) != "")
	if input.RequireIdentifierOrSymptom && !hasSymptom && !hasIdentifier {
		missing = append(missing, "identifier_or_symptom")
	}
	if fields.IdentifierType != "" && fields.IdentifierType != "none" && !containsFold(input.AllowedIdentifierTypes, fields.IdentifierType) {
		missing = append(missing, "identifier_type")
	}
	if fields.IdentifierType != "" && fields.IdentifierType != "none" && strings.TrimSpace(fields.IdentifierValue) == "" {
		missing = append(missing, "identifier_value")
	}

	return domain.ParseResult{
		Fields:                 fields,
		IssueType:              issueType,
		NeedsDiagnosticContext: true,
		MissingFields:          dedupe(missing),
		DefaultsApplied:        dedupe(defaultsApplied),
		Confidence:             confidenceFor(fields, missing),
		NeedsAIFallback:        len(missing) > 0 || noStructuredSections,
	}
}

func mergeFields(base, overlay domain.IssueFields) domain.IssueFields {
	if strings.TrimSpace(overlay.Project) != "" {
		base.Project = overlay.Project
	}
	if strings.TrimSpace(overlay.Environment) != "" {
		base.Environment = overlay.Environment
	}
	if strings.TrimSpace(overlay.TimeRangeRaw) != "" {
		base.TimeRangeRaw = overlay.TimeRangeRaw
	}
	if strings.TrimSpace(overlay.IdentifierType) != "" {
		base.IdentifierType = overlay.IdentifierType
	}
	if strings.TrimSpace(overlay.IdentifierValue) != "" {
		base.IdentifierValue = overlay.IdentifierValue
	}
	if strings.TrimSpace(overlay.Severity) != "" {
		base.Severity = overlay.Severity
	}
	if strings.TrimSpace(overlay.Symptom) != "" {
		base.Symptom = overlay.Symptom
	}
	if strings.TrimSpace(overlay.ExtraContext) != "" {
		base.ExtraContext = overlay.ExtraContext
	}
	return base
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

func defaultTimeRangeSpec(values map[string]string, environment string) string {
	if len(values) == 0 {
		return ""
	}
	if environment != "" {
		for key, value := range values {
			if strings.EqualFold(key, environment) {
				return strings.TrimSpace(value)
			}
		}
	}
	for _, key := range []string{"default", "*"} {
		if value := strings.TrimSpace(values[key]); value != "" {
			return value
		}
	}
	return ""
}

func estimateTimeRange(reference time.Time, lookback string) (string, bool) {
	lookback = strings.TrimSpace(strings.ToLower(lookback))
	if lookback == "" {
		return "", false
	}
	duration, ok := parseDurationWithDays(lookback)
	if !ok {
		return "", false
	}
	if reference.IsZero() {
		reference = time.Now()
	}
	end := reference.Add(10 * time.Minute)
	start := reference.Add(-duration)
	return start.Format(time.RFC3339) + " ~ " + end.Format(time.RFC3339), true
}

func parseDurationWithDays(value string) (time.Duration, bool) {
	if strings.HasSuffix(value, "d") {
		days := strings.TrimSpace(strings.TrimSuffix(value, "d"))
		if days == "" {
			return 0, false
		}
		var total int
		for _, r := range days {
			if r < '0' || r > '9' {
				return 0, false
			}
			total = total*10 + int(r-'0')
		}
		if total <= 0 {
			return 0, false
		}
		return time.Duration(total) * 24 * time.Hour, true
	}
	duration, err := time.ParseDuration(value)
	if err != nil || duration <= 0 {
		return 0, false
	}
	return duration, true
}

func classifyIssue(input ParseInput) (string, bool) {
	title := strings.ToLower(strings.TrimSpace(input.Title))
	for _, prefix := range input.NonDiagnosticTitlePrefixes {
		prefix = strings.ToLower(strings.TrimSpace(prefix))
		if prefix != "" && strings.HasPrefix(title, prefix) {
			return "change_request", false
		}
	}

	content := strings.ToLower(strings.TrimSpace(input.Title + "\n" + input.Body + "\n" + flattenCommentBodies(input.Comments)))
	if content == "" {
		return "runtime_diagnostic", true
	}

	if containsAny(content, input.NonDiagnosticKeywords) {
		return "change_request", false
	}

	hasDiagnosticSignal := containsAny(content, diagnosticKeywords)
	hasNonDiagnosticSignal := containsAny(content, nonDiagnosticKeywords)

	switch {
	case hasDiagnosticSignal:
		return "runtime_diagnostic", true
	case hasNonDiagnosticSignal:
		return "change_request", false
	default:
		return "runtime_diagnostic", true
	}
}

func containsAny(content string, keywords []string) bool {
	for _, keyword := range keywords {
		if strings.Contains(content, strings.ToLower(keyword)) {
			return true
		}
	}
	return false
}

func ExtractImageURLs(body string) []string {
	if strings.TrimSpace(body) == "" {
		return nil
	}

	var urls []string
	for _, match := range markdownImagePattern.FindAllStringSubmatch(body, -1) {
		if len(match) == 2 {
			urls = append(urls, strings.TrimSpace(match[1]))
		}
	}
	for _, match := range htmlImagePattern.FindAllStringSubmatch(body, -1) {
		if len(match) == 2 {
			urls = append(urls, strings.TrimSpace(match[1]))
		}
	}

	urls = dedupe(urls)
	if len(urls) > 3 {
		return append([]string(nil), urls[:3]...)
	}
	return urls
}

func flattenCommentBodies(comments []domain.IssueCommentInput) string {
	if len(comments) == 0 {
		return ""
	}
	values := make([]string, 0, len(comments))
	for _, comment := range comments {
		body := strings.TrimSpace(comment.Body)
		if body == "" {
			continue
		}
		values = append(values, body)
	}
	return strings.Join(values, "\n")
}

func inferEnvironment(allowed []string, title, body string, comments []domain.IssueCommentInput) string {
	canonical := normalizeAllowedEnvironments(allowed)
	if len(canonical) == 0 {
		return ""
	}

	for idx := len(comments) - 1; idx >= 0; idx-- {
		if environment := extractEnvironmentFromText(comments[idx].Body, canonical); environment != "" {
			return environment
		}
	}
	for _, value := range []string{body, title} {
		if environment := extractEnvironmentFromText(value, canonical); environment != "" {
			return environment
		}
	}
	return ""
}

func inferSymptom(title string, comments []domain.IssueCommentInput) string {
	title = cleanTitleForSymptom(title)
	if title != "" {
		return title
	}

	for idx := len(comments) - 1; idx >= 0; idx-- {
		body := strings.TrimSpace(comments[idx].Body)
		if body == "" {
			continue
		}
		body = firstNonEmptyLine(body)
		if body == "" {
			continue
		}
		if clean := cleanTitleForSymptom(body); clean != "" {
			return clean
		}
	}
	return ""
}

func cleanTitleForSymptom(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	value = leadingModulePrefixPattern.ReplaceAllString(value, "")
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	return value
}

func firstNonEmptyLine(value string) string {
	for _, line := range strings.Split(value, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		return line
	}
	return ""
}

func normalizeAllowedEnvironments(values []string) map[string]string {
	normalized := make(map[string]string, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "" {
			continue
		}
		normalized[value] = value
	}
	return normalized
}

func extractEnvironmentFromText(value string, canonical map[string]string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}

	lower := strings.ToLower(value)
	tokens := strings.FieldsFunc(lower, func(r rune) bool {
		return !(r == '_' || r == '-') && (r < '0' || r > '9') && (r < 'a' || r > 'z')
	})
	if len(tokens) == 1 {
		if environment, ok := canonical[tokens[0]]; ok {
			return environment
		}
	}

	for env := range canonical {
		patterns := []string{
			`\b(?:env|environment)\s*[:=]?\s*` + regexp.QuoteMeta(env) + `\b`,
			`\b` + regexp.QuoteMeta(env) + `\s*(?:env|environment)\b`,
			regexp.QuoteMeta(env) + `\s*环境\b`,
			`环境\s*[:：=]?\s*` + regexp.QuoteMeta(env) + `\b`,
		}
		for _, pattern := range patterns {
			if regexp.MustCompile(`(?i)`+pattern).FindStringIndex(value) != nil {
				return env
			}
		}
	}
	return ""
}

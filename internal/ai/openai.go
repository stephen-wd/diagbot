package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"git.y9i.net/tools/diagbot/internal/domain"
	"git.y9i.net/tools/diagbot/internal/parser"
)

var markdownImagePromptPattern = regexp.MustCompile(`!\[([^\]]*)\]\(([^)\s]+)\)`)
var htmlImagePromptPattern = regexp.MustCompile(`(?i)<img[^>]*alt=["']([^"']*)["'][^>]*>`)
var htmlImagePromptFallbackPattern = regexp.MustCompile(`(?i)<img[^>]*>`)

type OpenAIConfig struct {
	BaseURL           string
	APIKey            string
	Model             string
	Timeout           time.Duration
	ImageMaxCount     int
	ImageMaxBytes     int64
	ImageFetchTimeout time.Duration
	GitHubToken       string
}

type OpenAIParser struct {
	baseURL       string
	apiKey        string
	model         string
	client        *http.Client
	imageClient   *http.Client
	imageMaxCount int
	imageMaxBytes int64
	gitHubToken   string
}

type chatCompletionRequest struct {
	Model          string                   `json:"model"`
	Messages       []chatCompletionMessage  `json:"messages"`
	ResponseFormat chatCompletionJSONSchema `json:"response_format"`
	Temperature    float64                  `json:"temperature"`
}

type chatCompletionMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type chatCompletionJSONSchema struct {
	Type       string                     `json:"type"`
	JSONSchema chatCompletionSchemaObject `json:"json_schema"`
}

type chatCompletionSchemaObject struct {
	Name   string         `json:"name"`
	Strict bool           `json:"strict"`
	Schema map[string]any `json:"schema"`
}

type chatCompletionResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

type aiExtraction struct {
	IssueType       string  `json:"issue_type"`
	Environment     string  `json:"environment"`
	TimeRange       string  `json:"time_range"`
	IdentifierType  string  `json:"identifier_type"`
	IdentifierValue string  `json:"identifier_value"`
	Severity        string  `json:"severity"`
	Symptom         string  `json:"symptom"`
	ExtraContext    string  `json:"extra_context"`
	Confidence      float64 `json:"confidence"`
}

func NewOpenAIParser(cfg OpenAIConfig) (*OpenAIParser, error) {
	if strings.TrimSpace(cfg.APIKey) == "" {
		return nil, fmt.Errorf("missing AI_API_KEY")
	}
	if strings.TrimSpace(cfg.Model) == "" {
		return nil, fmt.Errorf("missing AI_MODEL")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	imageTimeout := cfg.ImageFetchTimeout
	if imageTimeout <= 0 {
		imageTimeout = 15 * time.Second
	}
	imageMaxCount := cfg.ImageMaxCount
	if imageMaxCount <= 0 {
		imageMaxCount = 3
	}
	imageMaxBytes := cfg.ImageMaxBytes
	if imageMaxBytes <= 0 {
		imageMaxBytes = 2 << 20
	}
	return &OpenAIParser{
		baseURL:       baseURL,
		apiKey:        cfg.APIKey,
		model:         cfg.Model,
		client:        &http.Client{Timeout: timeout},
		imageClient:   &http.Client{Timeout: imageTimeout},
		imageMaxCount: imageMaxCount,
		imageMaxBytes: imageMaxBytes,
		gitHubToken:   strings.TrimSpace(cfg.GitHubToken),
	}, nil
}

func (p *OpenAIParser) Complete(ctx context.Context, input parser.ParseInput, partial domain.ParseResult) (domain.ParseResult, error) {
	requestBody := chatCompletionRequest{
		Model: p.model,
		Messages: []chatCompletionMessage{
			{Role: "system", Content: systemPrompt()},
			{Role: "user", Content: p.userMessageContent(ctx, input, partial)},
		},
		ResponseFormat: chatCompletionJSONSchema{
			Type: "json_schema",
			JSONSchema: chatCompletionSchemaObject{
				Name:   "diagbot_issue_parse",
				Strict: true,
				Schema: extractionSchema(),
			},
		},
		Temperature: 0,
	}

	body, err := json.Marshal(requestBody)
	if err != nil {
		return domain.ParseResult{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return domain.ParseResult{}, err
	}
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return domain.ParseResult{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return domain.ParseResult{}, fmt.Errorf("ai parser returned status %d", resp.StatusCode)
	}

	var completion chatCompletionResponse
	if err := json.NewDecoder(resp.Body).Decode(&completion); err != nil {
		return domain.ParseResult{}, err
	}
	if len(completion.Choices) == 0 || strings.TrimSpace(completion.Choices[0].Message.Content) == "" {
		return domain.ParseResult{}, fmt.Errorf("ai parser returned empty response")
	}

	var extracted aiExtraction
	if err := json.Unmarshal([]byte(completion.Choices[0].Message.Content), &extracted); err != nil {
		return domain.ParseResult{}, err
	}

	issueType := normalizeIssueType(extracted.IssueType)
	return domain.ParseResult{
		Fields: domain.IssueFields{
			Project:         input.DefaultProject,
			Environment:     normalizeAIValue(strings.ToLower(strings.TrimSpace(extracted.Environment))),
			TimeRangeRaw:    normalizeAIValue(strings.TrimSpace(extracted.TimeRange)),
			IdentifierType:  normalizeAIIdentifierType(strings.ToLower(strings.TrimSpace(extracted.IdentifierType))),
			IdentifierValue: normalizeAIValue(strings.TrimSpace(extracted.IdentifierValue)),
			Severity:        normalizeAIValue(strings.ToLower(strings.TrimSpace(extracted.Severity))),
			Symptom:         normalizeAIValue(strings.TrimSpace(extracted.Symptom)),
			ExtraContext:    normalizeAIValue(strings.TrimSpace(extracted.ExtraContext)),
		},
		IssueType:              issueType,
		NeedsDiagnosticContext: issueType == "runtime_diagnostic",
		Confidence:             clampConfidence(extracted.Confidence),
	}, nil
}

func normalizeIssueType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "runtime_diagnostic", "diagnostic":
		return "runtime_diagnostic"
	case "product_issue", "bug", "functional_bug":
		return "product_issue"
	case "change_request", "non_diagnostic", "feature_request", "enhancement":
		return "change_request"
	default:
		return "runtime_diagnostic"
	}
}

func clampConfidence(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	if value == 0 {
		return 0.5
	}
	return value
}

func normalizeAIValue(value string) string {
	value = strings.TrimSpace(value)
	switch strings.ToLower(value) {
	case "", "<empty>", "empty", "n/a", "na", "null", "none", "not specified", "unspecified", "unknown":
		return ""
	default:
		return value
	}
}

func normalizeAIIdentifierType(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "none" {
		return "none"
	}
	return normalizeAIValue(value)
}

func systemPrompt() string {
	return strings.TrimSpace(`
You are DiagBot's issue parser.
Classify GitHub issues into exactly one of:
- runtime_diagnostic: likely needs runtime/server log investigation and environment context
- product_issue: a real bug or behavior problem, but not enough evidence that server log diagnostics are required
- change_request: feature request, optimization, refactor, or planned change

Important rules:
- Repository context matters.
- Bracketed title prefixes may be module names, not issue types.
- Do not treat module names as feature requests.
- Comments may add, correct, or override earlier issue details.
- Later comments should be treated as newer evidence than earlier comments.
- Explicit environment declarations such as "dev env", "prod 环境", or "environment: test" are valid and should be extracted.
- Prefer environment details stated by the issue author, repository owners, members, or collaborators when available.
- Infer environment only when the issue text or comments imply it clearly.
- If environment is not stated, leave it empty.
- If time range is not stated, leave it empty.
- Do not invent identifiers.
- If no better symptom field is present, use the issue title as a concise symptom summary.
- Return only JSON that matches the schema.
`)
}

func userPrompt(input parser.ParseInput, partial domain.ParseResult) string {
	return userPromptWithNotes(input, partial, nil)
}

func userPromptWithNotes(input parser.ParseInput, partial domain.ParseResult, imageNotes []string) string {
	body := sanitizePromptText(input.Body, input.ImageURLs)
	comments := sanitizePromptComments(input.Comments, input.ImageURLs)

	var b strings.Builder
	b.WriteString("Repository context:\n")
	b.WriteString("- org: " + safePromptValue(input.Org) + "\n")
	b.WriteString("- repo: " + safePromptValue(input.Repo) + "\n")
	b.WriteString("- default_project: " + safePromptValue(input.DefaultProject) + "\n")
	b.WriteString("- allowed_environments: " + strings.Join(input.AllowedEnvironments, ", ") + "\n")
	b.WriteString("- allowed_identifier_types: " + strings.Join(input.AllowedIdentifierTypes, ", ") + "\n")
	b.WriteString("- reference_time: " + input.ReferenceTime.Format(time.RFC3339) + "\n")
	b.WriteString("\nCurrent heuristic parse:\n")
	b.WriteString("- issue_type: " + safePromptValue(partial.IssueType) + "\n")
	b.WriteString("- missing_fields: " + strings.Join(partial.MissingFields, ", ") + "\n")
	b.WriteString("- environment: " + safePromptValue(partial.Fields.Environment) + "\n")
	b.WriteString("- time_range: " + safePromptValue(partial.Fields.TimeRangeRaw) + "\n")
	b.WriteString("- identifier_type: " + safePromptValue(partial.Fields.IdentifierType) + "\n")
	b.WriteString("- identifier_value: " + safePromptValue(partial.Fields.IdentifierValue) + "\n")
	b.WriteString("- symptom: " + safePromptValue(partial.Fields.Symptom) + "\n")
	if len(input.Comments) > 0 {
		b.WriteString("- comment_count: " + fmt.Sprintf("%d", len(input.Comments)) + "\n")
	}
	if len(input.ImageURLs) > 0 {
		b.WriteString("- image_count: " + fmt.Sprintf("%d", len(input.ImageURLs)) + "\n")
	}
	if len(imageNotes) > 0 {
		b.WriteString("- image_notes: " + strings.Join(imageNotes, " | ") + "\n")
	}
	b.WriteString("\nGitHub issue:\n")
	b.WriteString("Title:\n" + input.Title + "\n\n")
	b.WriteString("Body:\n" + body + "\n")
	if len(comments) > 0 {
		b.WriteString("\nComments (oldest to newest; later comments may override earlier details):\n")
		for idx, comment := range comments {
			b.WriteString(fmt.Sprintf("[comment %d]\n%s\n\n", idx+1, comment))
		}
	}
	return b.String()
}

func (p *OpenAIParser) userMessageContent(ctx context.Context, input parser.ParseInput, partial domain.ParseResult) any {
	text := userPrompt(input, partial)
	if len(input.ImageURLs) == 0 {
		return text
	}

	images, notes := p.prepareImages(ctx, input.ImageURLs)
	text = userPromptWithNotes(input, partial, notes)
	parts := []map[string]any{
		{
			"type": "text",
			"text": text,
		},
	}
	for _, resolved := range images {
		parts = append(parts, map[string]any{
			"type": "image_url",
			"image_url": map[string]any{
				"url":    resolved,
				"detail": "high",
			},
		})
	}
	if len(parts) == 1 {
		return text
	}
	return parts
}

func (p *OpenAIParser) prepareImages(ctx context.Context, rawURLs []string) ([]string, []string) {
	var images []string
	var notes []string

	limit := min(p.imageMaxCount, len(rawURLs))
	for idx, rawURL := range rawURLs {
		if idx >= limit {
			notes = append(notes, fmt.Sprintf("only first %d images were considered", limit))
			break
		}

		resolved := strings.TrimSpace(rawURL)
		if resolved == "" {
			continue
		}

		dataURL, err := p.resolveImageURL(ctx, resolved)
		if err == nil && dataURL != "" {
			images = append(images, dataURL)
			continue
		}
		if !p.requiresDataURLs() {
			images = append(images, resolved)
			notes = append(notes, fmt.Sprintf("image kept as remote url: %s", truncateForNote(resolved)))
			continue
		}
		notes = append(notes, fmt.Sprintf("image unavailable: %s (%v)", truncateForNote(resolved), err))
	}

	if len(images) == 0 && len(rawURLs) > 0 && len(notes) == 0 {
		notes = append(notes, "issue referenced images but none could be used")
	}
	return images, dedupeNotes(notes)
}

func safePromptValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "<empty>"
	}
	return value
}

func (p *OpenAIParser) resolveImageURL(ctx context.Context, raw string) (string, error) {
	if strings.HasPrefix(strings.ToLower(raw), "data:") {
		return raw, nil
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("unsupported image url scheme")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "diagbot-image-fetcher")
	req.Header.Set("Accept", "image/*,*/*;q=0.8")
	if shouldAttachGitHubAuth(parsed.Host) && p.gitHubToken != "" {
		req.Header.Set("Authorization", "Bearer "+p.gitHubToken)
	}
	resp, err := p.imageClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("image fetch returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, p.imageMaxBytes+1))
	if err != nil {
		return "", err
	}
	if len(body) == 0 {
		return "", fmt.Errorf("empty image body")
	}
	if int64(len(body)) > p.imageMaxBytes {
		return "", fmt.Errorf("image too large: %d bytes", len(body))
	}
	contentType := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if contentType == "" {
		contentType = mime.TypeByExtension(fileExtensionHint(parsed.Path))
	}
	if contentType == "" {
		contentType = "image/png"
	}
	if idx := strings.Index(contentType, ";"); idx >= 0 {
		contentType = contentType[:idx]
	}
	return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(body), nil
}

func (p *OpenAIParser) requiresDataURLs() bool {
	baseURL := strings.ToLower(strings.TrimSpace(p.baseURL))
	return strings.Contains(baseURL, "localhost") || strings.Contains(baseURL, "127.0.0.1")
}

func shouldAttachGitHubAuth(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	return host == "github.com" || strings.HasSuffix(host, ".github.com") || strings.HasSuffix(host, ".githubusercontent.com")
}

func fileExtensionHint(path string) string {
	lastSlash := strings.LastIndex(path, "/")
	if lastSlash >= 0 {
		path = path[lastSlash+1:]
	}
	if dot := strings.LastIndex(path, "."); dot >= 0 {
		return path[dot:]
	}
	return ""
}

func truncateForNote(value string) string {
	if len(value) <= 80 {
		return value
	}
	return value[:77] + "..."
}

func dedupeNotes(values []string) []string {
	var notes []string
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if slicesContainsString(notes, value) {
			continue
		}
		notes = append(notes, value)
	}
	return notes
}

func sanitizePromptText(value string, imageURLs []string) string {
	value = markdownImagePromptPattern.ReplaceAllStringFunc(value, func(match string) string {
		parts := markdownImagePromptPattern.FindStringSubmatch(match)
		if len(parts) == 3 && strings.TrimSpace(parts[1]) != "" {
			return "[image attached: " + strings.TrimSpace(parts[1]) + "]"
		}
		return "[image attached]"
	})
	value = htmlImagePromptPattern.ReplaceAllStringFunc(value, func(match string) string {
		parts := htmlImagePromptPattern.FindStringSubmatch(match)
		if len(parts) == 2 && strings.TrimSpace(parts[1]) != "" {
			return "[image attached: " + strings.TrimSpace(parts[1]) + "]"
		}
		return "[image attached]"
	})
	value = htmlImagePromptFallbackPattern.ReplaceAllString(value, "[image attached]")
	for _, imageURL := range imageURLs {
		imageURL = strings.TrimSpace(imageURL)
		if imageURL == "" {
			continue
		}
		value = strings.ReplaceAll(value, imageURL, "[image-url-omitted]")
	}
	return value
}

func sanitizePromptComments(values []domain.IssueCommentInput, imageURLs []string) []string {
	var comments []string
	for _, value := range values {
		var lines []string
		if author := strings.TrimSpace(value.AuthorLogin); author != "" {
			lines = append(lines, "author_login: "+author)
		}
		if association := strings.TrimSpace(value.AuthorAssociation); association != "" {
			lines = append(lines, "author_association: "+association)
		}
		if createdAt := strings.TrimSpace(value.CreatedAt); createdAt != "" {
			lines = append(lines, "created_at: "+createdAt)
		}
		if updatedAt := strings.TrimSpace(value.UpdatedAt); updatedAt != "" {
			lines = append(lines, "updated_at: "+updatedAt)
		}
		lines = append(lines, "body:\n"+sanitizePromptText(value.Body, imageURLs))
		comments = append(comments, strings.Join(lines, "\n"))
	}
	return comments
}

func slicesContainsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func extractionSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"issue_type": map[string]any{
				"type": "string",
				"enum": []string{"runtime_diagnostic", "product_issue", "change_request"},
			},
			"environment": map[string]any{
				"type": "string",
			},
			"time_range": map[string]any{
				"type": "string",
			},
			"identifier_type": map[string]any{
				"type": "string",
			},
			"identifier_value": map[string]any{
				"type": "string",
			},
			"severity": map[string]any{
				"type": "string",
			},
			"symptom": map[string]any{
				"type": "string",
			},
			"extra_context": map[string]any{
				"type": "string",
			},
			"confidence": map[string]any{
				"type": "number",
			},
		},
		"required": []string{
			"issue_type",
			"environment",
			"time_range",
			"identifier_type",
			"identifier_value",
			"severity",
			"symptom",
			"extra_context",
			"confidence",
		},
	}
}

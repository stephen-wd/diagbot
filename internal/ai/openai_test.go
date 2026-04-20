package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.y9i.net/tools/diagbot/internal/domain"
	"git.y9i.net/tools/diagbot/internal/parser"
)

func TestOpenAIParserComplete(t *testing.T) {
	var capturedMessages any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		capturedMessages = req["messages"]
		if req["model"] != "gpt-test" {
			t.Fatalf("unexpected model: %#v", req["model"])
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": `{"issue_type":"product_issue","environment":"","time_range":"","identifier_type":"","identifier_value":"","severity":"sev3","symptom":"System Markers 显示隐藏没有生效","extra_context":"","confidence":0.92}`,
					},
				},
			},
		})
	}))
	defer server.Close()

	client, err := NewOpenAIParser(OpenAIConfig{
		BaseURL: server.URL,
		APIKey:  "token",
		Model:   "gpt-test",
		Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("new parser: %v", err)
	}

	result, err := client.Complete(context.Background(), parser.ParseInput{
		Org:                    "WeDevote",
		Repo:                   "rhema",
		Title:                  "【翻译校对】System Markers系统标记的显示隐藏针对术语及经文标记，目前看起来都没有生效",
		DefaultProject:         "rhema",
		AllowedEnvironments:    []string{"dev", "test", "prod"},
		AllowedIdentifierTypes: []string{"trace_id", "request_id", "user_id", "order_id", "none"},
		ReferenceTime:          time.Date(2026, 4, 13, 1, 20, 54, 0, time.UTC),
	}, domain.ParseResult{})
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if result.IssueType != "product_issue" {
		t.Fatalf("expected product_issue, got %q", result.IssueType)
	}
	if result.NeedsDiagnosticContext {
		t.Fatal("expected product_issue to skip runtime diagnostics")
	}
	if result.Fields.Symptom == "" {
		t.Fatal("expected symptom from ai output")
	}
	messages, ok := capturedMessages.([]any)
	if !ok || len(messages) < 2 {
		t.Fatalf("unexpected messages payload: %#v", capturedMessages)
	}
	userMessage, ok := messages[1].(map[string]any)
	if !ok {
		t.Fatalf("unexpected user message: %#v", messages[1])
	}
	content, _ := userMessage["content"].(string)
	if !strings.Contains(content, "Repository context:") {
		t.Fatalf("expected repository context in prompt, got %q", content)
	}
}

func TestOpenAIParserInlinesImageForLocalOllama(t *testing.T) {
	imageServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte{0x89, 0x50, 0x4e, 0x47})
	}))
	defer imageServer.Close()

	var captured any
	aiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		captured = req["messages"]
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": `{"issue_type":"runtime_diagnostic","environment":"prod","time_range":"","identifier_type":"","identifier_value":"","severity":"sev2","symptom":"界面显示失败","extra_context":"","confidence":0.88}`,
					},
				},
			},
		})
	}))
	defer aiServer.Close()

	client, err := NewOpenAIParser(OpenAIConfig{
		BaseURL: aiServer.URL,
		APIKey:  "token",
		Model:   "gemma4:latest",
		Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("new parser: %v", err)
	}

	_, err = client.Complete(context.Background(), parser.ParseInput{
		Org:                    "WeDevote",
		Repo:                   "rhema",
		Title:                  "任务失败截图",
		Comments:               []domain.IssueCommentInput{{Body: "评论补充：这是生产环境截图", AuthorLogin: "alice", AuthorAssociation: "OWNER", CreatedAt: "2026-04-13T01:21:54Z"}},
		DefaultProject:         "rhema",
		Body:                   `<img src="` + imageServer.URL + `/a.png" alt="failure-shot" />`,
		ImageURLs:              []string{imageServer.URL + "/a.png"},
		AllowedEnvironments:    []string{"dev", "test", "prod"},
		AllowedIdentifierTypes: []string{"trace_id", "request_id", "user_id", "order_id", "none"},
		ReferenceTime:          time.Date(2026, 4, 13, 1, 20, 54, 0, time.UTC),
	}, domain.ParseResult{})
	if err != nil {
		t.Fatalf("complete: %v", err)
	}

	messages, ok := captured.([]any)
	if !ok || len(messages) < 2 {
		t.Fatalf("unexpected messages payload: %#v", captured)
	}
	userMessage, ok := messages[1].(map[string]any)
	if !ok {
		t.Fatalf("unexpected user message: %#v", messages[1])
	}
	parts, ok := userMessage["content"].([]any)
	if !ok || len(parts) < 2 {
		t.Fatalf("expected multimodal content parts, got %#v", userMessage["content"])
	}
	imagePart, ok := parts[1].(map[string]any)
	if !ok {
		t.Fatalf("unexpected image part: %#v", parts[1])
	}
	imageURL, ok := imagePart["image_url"].(map[string]any)
	if !ok {
		t.Fatalf("unexpected image url part: %#v", imagePart["image_url"])
	}
	urlValue, _ := imageURL["url"].(string)
	if !strings.HasPrefix(urlValue, "data:image/png;base64,") {
		t.Fatalf("expected data url image, got %q", urlValue)
	}
	textPart, ok := parts[0].(map[string]any)
	if !ok {
		t.Fatalf("unexpected text part: %#v", parts[0])
	}
	textValue, _ := textPart["text"].(string)
	if strings.Contains(textValue, imageServer.URL+"/a.png") {
		t.Fatalf("expected image url to be omitted from prompt text, got %q", textValue)
	}
	if !strings.Contains(textValue, "[image attached: failure-shot]") {
		t.Fatalf("expected sanitized image placeholder in prompt text, got %q", textValue)
	}
	if !strings.Contains(textValue, "author_login: alice") || !strings.Contains(textValue, "author_association: OWNER") {
		t.Fatalf("expected structured comment metadata in prompt text, got %q", textValue)
	}
}

func TestOpenAIParserAddsImageFailureNotesWhenImageUnavailable(t *testing.T) {
	var capturedMessages any
	aiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		capturedMessages = req["messages"]
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": `{"issue_type":"runtime_diagnostic","environment":"","time_range":"","identifier_type":"","identifier_value":"","severity":"sev2","symptom":"界面异常","extra_context":"","confidence":0.8}`,
					},
				},
			},
		})
	}))
	defer aiServer.Close()

	client, err := NewOpenAIParser(OpenAIConfig{
		BaseURL: aiServer.URL,
		APIKey:  "token",
		Model:   "gemma4:latest",
		Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("new parser: %v", err)
	}

	_, err = client.Complete(context.Background(), parser.ParseInput{
		Org:                    "WeDevote",
		Repo:                   "rhema",
		Title:                  "截图不可见",
		DefaultProject:         "rhema",
		ImageURLs:              []string{"https://example.invalid/not-found.png"},
		AllowedEnvironments:    []string{"dev", "test", "prod"},
		AllowedIdentifierTypes: []string{"trace_id", "request_id", "user_id", "order_id", "none"},
		ReferenceTime:          time.Date(2026, 4, 13, 1, 20, 54, 0, time.UTC),
	}, domain.ParseResult{})
	if err != nil {
		t.Fatalf("complete: %v", err)
	}

	messages, ok := capturedMessages.([]any)
	if !ok || len(messages) < 2 {
		t.Fatalf("unexpected messages payload: %#v", capturedMessages)
	}
	userMessage, ok := messages[1].(map[string]any)
	if !ok {
		t.Fatalf("unexpected user message: %#v", messages[1])
	}
	content, ok := userMessage["content"].(string)
	if !ok {
		t.Fatalf("expected text-only prompt when image fetch fails, got %#v", userMessage["content"])
	}
	if !strings.Contains(content, "image unavailable:") {
		t.Fatalf("expected image failure note in prompt, got %q", content)
	}
}

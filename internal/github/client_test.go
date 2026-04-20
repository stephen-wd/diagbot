package github

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRESTClientUpsertIssueSummaryCommentUpdatesExistingMarker(t *testing.T) {
	var patchedBody map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/order-service/issues/42/comments":
			json.NewEncoder(w).Encode([]map[string]any{
				{"id": 11, "body": "<!-- diagbot:summary-comment -->\nold"},
			})
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/order-service/issues/comments/11":
			if err := json.NewDecoder(r.Body).Decode(&patchedBody); err != nil {
				t.Fatalf("decode patch body: %v", err)
			}
			w.WriteHeader(http.StatusOK)
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	client, err := NewRESTClient(server.URL, "token")
	if err != nil {
		t.Fatal(err)
	}

	err = client.UpsertIssueSummaryComment(context.Background(), IssueReference{
		Owner:  "acme",
		Repo:   "order-service",
		Number: 42,
	}, "<!-- diagbot:summary-comment -->", "updated body")
	if err != nil {
		t.Fatalf("upsert summary comment: %v", err)
	}

	if patchedBody["body"] != "<!-- diagbot:summary-comment -->\nupdated body" {
		t.Fatalf("unexpected patched body: %q", patchedBody["body"])
	}
}

func TestRESTClientSetDiagLabelPreservesNonDiagLabels(t *testing.T) {
	var payload map[string][]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/order-service/issues/42/labels":
			json.NewEncoder(w).Encode([]map[string]string{
				{"name": "bug"},
				{"name": "diag/pending"},
			})
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/order-service/issues/42/labels":
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatalf("decode put body: %v", err)
			}
			w.WriteHeader(http.StatusOK)
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	client, err := NewRESTClient(server.URL, "token")
	if err != nil {
		t.Fatal(err)
	}

	err = client.SetDiagLabel(context.Background(), IssueReference{
		Owner:  "acme",
		Repo:   "order-service",
		Number: 42,
	}, []string{"diag/pending", "diag/collecting", "diag/manual-review"}, "diag/collecting")
	if err != nil {
		t.Fatalf("set diag label: %v", err)
	}

	labels := payload["labels"]
	if len(labels) != 2 {
		t.Fatalf("expected 2 labels, got %v", labels)
	}
	if labels[0] != "bug" || labels[1] != "diag/collecting" {
		t.Fatalf("unexpected labels payload: %v", labels)
	}
}

func TestAppTokenSourceExchangesAndCachesInstallationToken(t *testing.T) {
	var requests int
	var authHeader string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		authHeader = r.Header.Get("Authorization")
		if r.Method != http.MethodPost {
			t.Fatalf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/app/installations/123/access_tokens" {
			t.Fatalf("unexpected token path: %s", r.URL.Path)
		}
		json.NewEncoder(w).Encode(map[string]any{
			"token":      "installation-token",
			"expires_at": time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC),
		})
	}))
	defer server.Close()

	source, err := NewAppTokenSource(server.URL, "999", testPrivateKeyPEM(t))
	if err != nil {
		t.Fatalf("new app token source: %v", err)
	}
	source.httpClient = server.Client()
	source.now = func() time.Time {
		return time.Date(2026, 4, 17, 10, 0, 0, 0, time.UTC)
	}

	token, err := source.Token(context.Background(), 123)
	if err != nil {
		t.Fatalf("fetch installation token: %v", err)
	}
	if token != "installation-token" {
		t.Fatalf("unexpected installation token: %q", token)
	}
	if requests != 1 {
		t.Fatalf("expected one request, got %d", requests)
	}
	if !strings.HasPrefix(authHeader, "Bearer ") {
		t.Fatalf("expected bearer auth header, got %q", authHeader)
	}

	token, err = source.Token(context.Background(), 123)
	if err != nil {
		t.Fatalf("reuse installation token: %v", err)
	}
	if token != "installation-token" {
		t.Fatalf("unexpected cached token: %q", token)
	}
	if requests != 1 {
		t.Fatalf("expected cached token to avoid second request, got %d", requests)
	}
}

func testPrivateKeyPEM(t *testing.T) []byte {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}

	return pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	})
}

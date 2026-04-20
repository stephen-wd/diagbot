package github

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
)

type TokenSource interface {
	Token(ctx context.Context, installationID int64) (string, error)
}

type StaticTokenSource struct {
	TokenValue string
}

func (s StaticTokenSource) Token(_ context.Context, _ int64) (string, error) {
	return strings.TrimSpace(s.TokenValue), nil
}

type AppTokenSource struct {
	baseURL    *url.URL
	httpClient *http.Client
	signer     appJWTSigner
	now        func() time.Time

	mu    sync.Mutex
	cache map[int64]installationToken
}

type installationToken struct {
	Token     string
	ExpiresAt time.Time
}

type appJWTSigner struct {
	appID string
	key   *rsa.PrivateKey
}

type NoopClient struct{}

type Client interface {
	UpsertIssueSummaryComment(ctx context.Context, issue IssueReference, marker, body string) error
	SetDiagLabel(ctx context.Context, issue IssueReference, allDiagLabels []string, target string) error
}

type IssueReference struct {
	InstallationID int64
	Owner          string
	Repo           string
	Number         int64
}

type RESTClient struct {
	baseURL     *url.URL
	httpClient  *http.Client
	tokenSource TokenSource
}

type issueComment struct {
	ID   int64  `json:"id"`
	Body string `json:"body"`
}

type issueLabel struct {
	Name string `json:"name"`
}

type installationTokenResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

func NewRESTClient(baseURL, token string) (*RESTClient, error) {
	return NewRESTClientWithTokenSource(baseURL, StaticTokenSource{TokenValue: token})
}

func NewRESTClientWithTokenSource(baseURL string, source TokenSource) (*RESTClient, error) {
	parsed, err := url.Parse(defaultBaseURL(baseURL))
	if err != nil {
		return nil, err
	}

	return &RESTClient{
		baseURL: parsed,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		tokenSource: source,
	}, nil
}

func NewAppTokenSource(baseURL, appID string, privateKeyPEM []byte) (*AppTokenSource, error) {
	parsed, err := url.Parse(defaultBaseURL(baseURL))
	if err != nil {
		return nil, err
	}
	signer, err := newAppJWTSigner(appID, privateKeyPEM)
	if err != nil {
		return nil, err
	}
	return &AppTokenSource{
		baseURL: parsed,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		signer: signer,
		now:    time.Now,
		cache:  make(map[int64]installationToken),
	}, nil
}

func defaultBaseURL(value string) string {
	if strings.TrimSpace(value) == "" {
		return "https://api.github.com/"
	}
	if strings.HasSuffix(value, "/") {
		return value
	}
	return value + "/"
}

func (NoopClient) UpsertIssueSummaryComment(context.Context, IssueReference, string, string) error {
	return nil
}

func (NoopClient) SetDiagLabel(context.Context, IssueReference, []string, string) error {
	return nil
}

func (s *AppTokenSource) Token(ctx context.Context, installationID int64) (string, error) {
	if installationID <= 0 {
		return "", fmt.Errorf("missing installation id")
	}

	now := s.now()

	s.mu.Lock()
	cached, ok := s.cache[installationID]
	if ok && strings.TrimSpace(cached.Token) != "" && cached.ExpiresAt.After(now.Add(1*time.Minute)) {
		s.mu.Unlock()
		return cached.Token, nil
	}
	s.mu.Unlock()

	fresh, err := s.fetchInstallationToken(ctx, installationID, now)
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	s.cache[installationID] = fresh
	s.mu.Unlock()
	return fresh.Token, nil
}

func (s *AppTokenSource) fetchInstallationToken(ctx context.Context, installationID int64, now time.Time) (installationToken, error) {
	jwtToken, err := s.signer.Sign(now)
	if err != nil {
		return installationToken{}, err
	}

	ref := *s.baseURL
	ref.Path = path.Join(ref.Path, "app", "installations", fmt.Sprintf("%d", installationID), "access_tokens")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ref.String(), http.NoBody)
	if err != nil {
		return installationToken{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+jwtToken)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return installationToken{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return installationToken{}, decodeStatusError(resp)
	}

	var payload installationTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return installationToken{}, err
	}
	if strings.TrimSpace(payload.Token) == "" {
		return installationToken{}, fmt.Errorf("github installation token response missing token")
	}
	return installationToken{
		Token:     payload.Token,
		ExpiresAt: payload.ExpiresAt,
	}, nil
}

func newAppJWTSigner(appID string, privateKeyPEM []byte) (appJWTSigner, error) {
	if strings.TrimSpace(appID) == "" {
		return appJWTSigner{}, fmt.Errorf("missing github app id")
	}
	block, _ := pem.Decode(privateKeyPEM)
	if block == nil {
		return appJWTSigner{}, fmt.Errorf("invalid github app private key")
	}

	var key *rsa.PrivateKey
	switch block.Type {
	case "RSA PRIVATE KEY":
		parsed, err := x509.ParsePKCS1PrivateKey(block.Bytes)
		if err != nil {
			return appJWTSigner{}, err
		}
		key = parsed
	default:
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return appJWTSigner{}, err
		}
		rsaKey, ok := parsed.(*rsa.PrivateKey)
		if !ok {
			return appJWTSigner{}, fmt.Errorf("github app private key must be RSA")
		}
		key = rsaKey
	}

	return appJWTSigner{
		appID: appID,
		key:   key,
	}, nil
}

func (s appJWTSigner) Sign(now time.Time) (string, error) {
	header, err := json.Marshal(map[string]string{
		"alg": "RS256",
		"typ": "JWT",
	})
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(map[string]any{
		"iat": now.Add(-60 * time.Second).Unix(),
		"exp": now.Add(9 * time.Minute).Unix(),
		"iss": s.appID,
	})
	if err != nil {
		return "", err
	}

	unsigned := encodeBase64URL(header) + "." + encodeBase64URL(claims)
	sum := sha256.Sum256([]byte(unsigned))
	signature, err := rsa.SignPKCS1v15(rand.Reader, s.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return unsigned + "." + encodeBase64URL(signature), nil
}

func encodeBase64URL(value []byte) string {
	return base64.RawURLEncoding.EncodeToString(value)
}

func (c *RESTClient) UpsertIssueSummaryComment(ctx context.Context, issue IssueReference, marker, body string) error {
	comments, err := c.listComments(ctx, issue)
	if err != nil {
		return err
	}

	targetBody := body
	if marker != "" && !strings.Contains(targetBody, marker) {
		targetBody = marker + "\n" + targetBody
	}

	for _, comment := range comments {
		if marker == "" || strings.Contains(comment.Body, marker) {
			return c.patchJSON(ctx, issue.InstallationID, path.Join("repos", issue.Owner, issue.Repo, "issues", "comments", fmt.Sprintf("%d", comment.ID)), map[string]string{
				"body": targetBody,
			})
		}
	}

	return c.postJSON(ctx, issue.InstallationID, path.Join("repos", issue.Owner, issue.Repo, "issues", fmt.Sprintf("%d", issue.Number), "comments"), map[string]string{
		"body": targetBody,
	})
}

func (c *RESTClient) SetDiagLabel(ctx context.Context, issue IssueReference, allDiagLabels []string, target string) error {
	labels, err := c.listLabels(ctx, issue)
	if err != nil {
		return err
	}

	merged := make([]string, 0, len(labels)+1)
	for _, label := range labels {
		if slices.Contains(allDiagLabels, label.Name) {
			continue
		}
		merged = append(merged, label.Name)
	}
	if strings.TrimSpace(target) != "" {
		merged = append(merged, target)
	}

	return c.putJSON(ctx, issue.InstallationID, path.Join("repos", issue.Owner, issue.Repo, "issues", fmt.Sprintf("%d", issue.Number), "labels"), map[string][]string{
		"labels": merged,
	})
}

func (c *RESTClient) listComments(ctx context.Context, issue IssueReference) ([]issueComment, error) {
	var comments []issueComment
	if err := c.getJSON(ctx, issue.InstallationID, path.Join("repos", issue.Owner, issue.Repo, "issues", fmt.Sprintf("%d", issue.Number), "comments"), &comments); err != nil {
		return nil, err
	}
	return comments, nil
}

func (c *RESTClient) listLabels(ctx context.Context, issue IssueReference) ([]issueLabel, error) {
	var labels []issueLabel
	if err := c.getJSON(ctx, issue.InstallationID, path.Join("repos", issue.Owner, issue.Repo, "issues", fmt.Sprintf("%d", issue.Number), "labels"), &labels); err != nil {
		return nil, err
	}
	return labels, nil
}

func (c *RESTClient) getJSON(ctx context.Context, installationID int64, endpoint string, out any) error {
	req, err := c.newRequest(ctx, installationID, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return decodeStatusError(resp)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *RESTClient) postJSON(ctx context.Context, installationID int64, endpoint string, payload any) error {
	return c.sendJSON(ctx, installationID, http.MethodPost, endpoint, payload)
}

func (c *RESTClient) patchJSON(ctx context.Context, installationID int64, endpoint string, payload any) error {
	return c.sendJSON(ctx, installationID, http.MethodPatch, endpoint, payload)
}

func (c *RESTClient) putJSON(ctx context.Context, installationID int64, endpoint string, payload any) error {
	return c.sendJSON(ctx, installationID, http.MethodPut, endpoint, payload)
}

func (c *RESTClient) sendJSON(ctx context.Context, installationID int64, method, endpoint string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := c.newRequest(ctx, installationID, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return decodeStatusError(resp)
	}
	io.Copy(io.Discard, resp.Body)
	return nil
}

func (c *RESTClient) newRequest(ctx context.Context, installationID int64, method, endpoint string, body io.Reader) (*http.Request, error) {
	token, err := c.tokenSource.Token(ctx, installationID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(token) == "" {
		return nil, fmt.Errorf("missing github token")
	}

	ref := *c.baseURL
	ref.Path = path.Join(ref.Path, endpoint)
	req, err := http.NewRequestWithContext(ctx, method, ref.String(), body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	return req, nil
}

func decodeStatusError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if len(body) == 0 {
		return fmt.Errorf("github api returned %s", resp.Status)
	}
	return fmt.Errorf("github api returned %s: %s", resp.Status, strings.TrimSpace(string(body)))
}

package config

import (
	"os"
	"strings"
)

type Runtime struct {
	Addr                    string
	ConfigFile              string
	DataFile                string
	GitHubAPIBaseURL        string
	GitHubAppID             string
	GitHubAppPrivateKey     string
	GitHubAppKeyFile        string
	GitHubToken             string
	GitHubWebhookSecret     string
	LokiBaseURL             string
	LokiTenantID            string
	LokiBearerToken         string
	AIBaseURL               string
	AIAPIKey                string
	AIModel                 string
	AITimeoutSeconds        int
	AIImageMaxCount         int
	AIImageMaxBytes         int
	AIImageFetchTimeout     int
	FrontendOrigin          string
	ArtifactDir             string
	ArtifactRetentionDays   int
	PublicBaseURL           string
	AuthSessionSecret       string
	GoogleOAuthClientID     string
	GoogleOAuthClientSecret string
}

func FromEnv() Runtime {
	return Runtime{
		Addr:                    firstNonEmpty(os.Getenv("ADDR"), ":8080"),
		ConfigFile:              firstNonEmpty(os.Getenv("CONFIG_FILE"), "examples/config/diagbot.example.yaml"),
		DataFile:                firstNonEmpty(os.Getenv("DATA_FILE"), ".data/diagbot.json"),
		GitHubAPIBaseURL:        firstNonEmpty(os.Getenv("GITHUB_API_BASE_URL"), "https://api.github.com"),
		GitHubAppID:             os.Getenv("GITHUB_APP_ID"),
		GitHubAppPrivateKey:     os.Getenv("GITHUB_APP_PRIVATE_KEY"),
		GitHubAppKeyFile:        os.Getenv("GITHUB_APP_PRIVATE_KEY_FILE"),
		GitHubToken:             os.Getenv("GITHUB_TOKEN"),
		GitHubWebhookSecret:     os.Getenv("GITHUB_WEBHOOK_SECRET"),
		LokiBaseURL:             os.Getenv("LOKI_BASE_URL"),
		LokiTenantID:            os.Getenv("LOKI_TENANT_ID"),
		LokiBearerToken:         os.Getenv("LOKI_BEARER_TOKEN"),
		AIBaseURL:               firstNonEmpty(os.Getenv("AI_BASE_URL"), "https://api.openai.com/v1"),
		AIAPIKey:                os.Getenv("AI_API_KEY"),
		AIModel:                 os.Getenv("AI_MODEL"),
		AITimeoutSeconds:        firstNonEmptyInt(os.Getenv("AI_TIMEOUT_SECONDS"), 20),
		AIImageMaxCount:         firstNonEmptyInt(os.Getenv("AI_IMAGE_MAX_COUNT"), 3),
		AIImageMaxBytes:         firstNonEmptyInt(os.Getenv("AI_IMAGE_MAX_BYTES"), 2097152),
		AIImageFetchTimeout:     firstNonEmptyInt(os.Getenv("AI_IMAGE_FETCH_TIMEOUT_SECONDS"), 15),
		FrontendOrigin:          firstNonEmpty(os.Getenv("FRONTEND_ORIGIN"), "http://localhost:5173"),
		ArtifactDir:             firstNonEmpty(os.Getenv("ARTIFACT_DIR"), ".data/artifacts"),
		ArtifactRetentionDays:   firstNonEmptyInt(os.Getenv("ARTIFACT_RETENTION_DAYS"), 0),
		PublicBaseURL:           strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_BASE_URL")), "/"),
		AuthSessionSecret:       os.Getenv("AUTH_SESSION_SECRET"),
		GoogleOAuthClientID:     os.Getenv("GOOGLE_OAUTH_CLIENT_ID"),
		GoogleOAuthClientSecret: os.Getenv("GOOGLE_OAUTH_CLIENT_SECRET"),
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func firstNonEmptyInt(value string, fallback int) int {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	total := 0
	for _, r := range value {
		if r < '0' || r > '9' {
			return fallback
		}
		total = total*10 + int(r-'0')
	}
	if total <= 0 {
		return fallback
	}
	return total
}

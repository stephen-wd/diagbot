package config

import (
	"os"
	"strings"
)

type Runtime struct {
	Addr                string
	GitHubWebhookSecret string
	FrontendOrigin      string
}

func FromEnv() Runtime {
	return Runtime{
		Addr:                firstNonEmpty(os.Getenv("ADDR"), ":8080"),
		GitHubWebhookSecret: os.Getenv("GITHUB_WEBHOOK_SECRET"),
		FrontendOrigin:      firstNonEmpty(os.Getenv("FRONTEND_ORIGIN"), "http://localhost:5173"),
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

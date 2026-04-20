package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"git.y9i.net/tools/diagbot/internal/api"
	"git.y9i.net/tools/diagbot/internal/artifacts"
	"git.y9i.net/tools/diagbot/internal/config"
	gh "git.y9i.net/tools/diagbot/internal/github"
	"git.y9i.net/tools/diagbot/internal/store"
)

func main() {
	cfg := config.FromEnv()
	appConfig, err := config.Load(cfg.ConfigFile)
	if err != nil {
		log.Fatal(err)
	}
	sstore, err := store.OpenStore(cfg.DataFile)
	if err != nil {
		log.Fatal(err)
	}
	var githubClient gh.Client = gh.NoopClient{}
	switch {
	case strings.TrimSpace(cfg.GitHubAppID) != "":
		privateKey, readErr := readGitHubAppPrivateKey(cfg)
		if readErr != nil {
			log.Fatal(readErr)
		}
		tokenSource, tokenErr := gh.NewAppTokenSource(cfg.GitHubAPIBaseURL, cfg.GitHubAppID, privateKey)
		if tokenErr != nil {
			log.Fatal(tokenErr)
		}
		githubClient, err = gh.NewRESTClientWithTokenSource(cfg.GitHubAPIBaseURL, tokenSource)
		if err != nil {
			log.Fatal(err)
		}
	case strings.TrimSpace(cfg.GitHubToken) != "":
		githubClient, err = gh.NewRESTClient(cfg.GitHubAPIBaseURL, cfg.GitHubToken)
		if err != nil {
			log.Fatal(err)
		}
	}
	srv := api.NewServer(cfg, appConfig, sstore, githubClient)

	if store := srv.Artifacts(); store != nil {
		if days := effectiveRetentionDays(cfg, appConfig); days > 0 {
			go runArtifactRetention(context.Background(), store, time.Duration(days)*24*time.Hour, 24*time.Hour)
		}
	}

	log.Printf("diagbot api listening on %s", cfg.Addr)
	if err := http.ListenAndServe(cfg.Addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}

func effectiveRetentionDays(cfg config.Runtime, appConfig *config.App) int {
	if cfg.ArtifactRetentionDays > 0 {
		return cfg.ArtifactRetentionDays
	}
	if appConfig != nil {
		return appConfig.Policies.Retention.RawArtifactDays
	}
	return 0
}

func runArtifactRetention(ctx context.Context, store *artifacts.Store, maxAge, interval time.Duration) {
	purge := func() {
		removed, err := store.PurgeOlderThan(maxAge)
		if err != nil {
			log.Printf("artifact retention purge error: %v", err)
			return
		}
		if removed > 0 {
			log.Printf("artifact retention purged %d files older than %s", removed, maxAge)
		}
	}

	purge()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			purge()
		}
	}
}

func readGitHubAppPrivateKey(cfg config.Runtime) ([]byte, error) {
	if strings.TrimSpace(cfg.GitHubAppPrivateKey) != "" {
		return []byte(strings.ReplaceAll(cfg.GitHubAppPrivateKey, `\n`, "\n")), nil
	}
	if strings.TrimSpace(cfg.GitHubAppKeyFile) == "" {
		return nil, fmt.Errorf("missing github app private key: set GITHUB_APP_PRIVATE_KEY or GITHUB_APP_PRIVATE_KEY_FILE")
	}
	return os.ReadFile(cfg.GitHubAppKeyFile)
}

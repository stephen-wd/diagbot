package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const (
	googleIssuerURL = "https://accounts.google.com"
)

type GoogleIdentity struct {
	Subject       string
	Email         string
	EmailVerified bool
	HostedDomain  string
	Name          string
	Nonce         string
}

type GoogleWorkspaceAuth struct {
	hostedDomains map[string]struct{}
	provider      *oidc.Provider
	oauth2Config  oauth2.Config
	verifier      *oidc.IDTokenVerifier
}

func NewGoogleWorkspaceAuth(clientID, clientSecret, redirectURL string, hostedDomains []string) *GoogleWorkspaceAuth {
	clientID = strings.TrimSpace(clientID)
	clientSecret = strings.TrimSpace(clientSecret)
	redirectURL = strings.TrimSpace(redirectURL)
	if clientID == "" || clientSecret == "" || redirectURL == "" {
		return nil
	}

	provider := (&oidc.ProviderConfig{
		IssuerURL: googleIssuerURL,
		AuthURL:   "https://accounts.google.com/o/oauth2/v2/auth",
		TokenURL:  "https://oauth2.googleapis.com/token",
		JWKSURL:   "https://www.googleapis.com/oauth2/v3/certs",
	}).NewProvider(context.Background())

	oauthConfig := oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Endpoint:     provider.Endpoint(),
		RedirectURL:  redirectURL,
		Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
	}

	return &GoogleWorkspaceAuth{
		hostedDomains: normalizeHostedDomains(hostedDomains),
		provider:      provider,
		oauth2Config:  oauthConfig,
		verifier:      provider.Verifier(&oidc.Config{ClientID: clientID}),
	}
}

func (g *GoogleWorkspaceAuth) Enabled() bool {
	return g != nil && g.verifier != nil
}

func (g *GoogleWorkspaceAuth) AuthCodeURL(state, nonce string) string {
	if !g.Enabled() {
		return ""
	}
	options := []oauth2.AuthCodeOption{
		oidc.Nonce(strings.TrimSpace(nonce)),
		oauth2.AccessTypeOnline,
	}
	if hd := g.authHostedDomainHint(); hd != "" {
		options = append(options, oauth2.SetAuthURLParam("hd", hd))
	}
	return g.oauth2Config.AuthCodeURL(strings.TrimSpace(state), options...)
}

func (g *GoogleWorkspaceAuth) Exchange(ctx context.Context, code string) (GoogleIdentity, error) {
	if !g.Enabled() {
		return GoogleIdentity{}, errors.New("google workspace auth not configured")
	}

	token, err := g.oauth2Config.Exchange(ctx, strings.TrimSpace(code))
	if err != nil {
		return GoogleIdentity{}, fmt.Errorf("exchange oauth code: %w", err)
	}
	rawIDToken, _ := token.Extra("id_token").(string)
	if strings.TrimSpace(rawIDToken) == "" {
		return GoogleIdentity{}, errors.New("missing id token")
	}

	idToken, err := g.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return GoogleIdentity{}, fmt.Errorf("verify id token: %w", err)
	}

	var claims struct {
		Subject       string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		HostedDomain  string `json:"hd"`
		Name          string `json:"name"`
		Nonce         string `json:"nonce"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return GoogleIdentity{}, fmt.Errorf("decode id token claims: %w", err)
	}
	if strings.TrimSpace(claims.Subject) == "" {
		return GoogleIdentity{}, errors.New("missing google subject")
	}
	if strings.TrimSpace(claims.Email) == "" || !claims.EmailVerified {
		return GoogleIdentity{}, errors.New("google account email is not verified")
	}
	if !g.allowedHostedDomain(claims.HostedDomain) {
		return GoogleIdentity{}, errors.New("google workspace domain is not allowed")
	}

	return GoogleIdentity{
		Subject:       strings.TrimSpace(claims.Subject),
		Email:         strings.TrimSpace(claims.Email),
		EmailVerified: claims.EmailVerified,
		HostedDomain:  strings.TrimSpace(claims.HostedDomain),
		Name:          strings.TrimSpace(claims.Name),
		Nonce:         strings.TrimSpace(claims.Nonce),
	}, nil
}

func (g *GoogleWorkspaceAuth) authHostedDomainHint() string {
	if len(g.hostedDomains) == 0 {
		return ""
	}
	if len(g.hostedDomains) == 1 {
		for value := range g.hostedDomains {
			return value
		}
	}
	return "*"
}

func (g *GoogleWorkspaceAuth) allowedHostedDomain(domain string) bool {
	if len(g.hostedDomains) == 0 {
		return true
	}
	_, ok := g.hostedDomains[strings.ToLower(strings.TrimSpace(domain))]
	return ok
}

func normalizeHostedDomains(values []string) map[string]struct{} {
	if len(values) == 0 {
		return nil
	}
	normalized := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "" {
			continue
		}
		normalized[value] = struct{}{}
	}
	if len(normalized) == 0 {
		return nil
	}
	return normalized
}

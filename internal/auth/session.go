package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

const (
	sessionCookieName = "diagbot_session"
	stateCookieName   = "diagbot_oauth_state"
	defaultNextPath   = "/issues"
)

type SessionManager struct {
	secret []byte
	secure bool
}

type ViewerSession struct {
	Username string `json:"username"`
	Exp      int64  `json:"exp"`
}

type OAuthState struct {
	State string `json:"state"`
	Nonce string `json:"nonce"`
	Next  string `json:"next"`
	Exp   int64  `json:"exp"`
}

func NewSessionManager(secret string, secure bool) *SessionManager {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return nil
	}
	return &SessionManager{
		secret: []byte(secret),
		secure: secure,
	}
}

func NewEphemeralSessionManager(secure bool) *SessionManager {
	return &SessionManager{
		secret: []byte(randomToken(48)),
		secure: secure,
	}
}

func (m *SessionManager) Enabled() bool {
	return m != nil && len(m.secret) > 0
}

func (m *SessionManager) SetViewer(w http.ResponseWriter, username string) error {
	if !m.Enabled() {
		return errors.New("session manager not configured")
	}
	payload := ViewerSession{
		Username: strings.TrimSpace(username),
		Exp:      time.Now().Add(12 * time.Hour).Unix(),
	}
	value, err := m.sign(payload)
	if err != nil {
		return err
	}
	http.SetCookie(w, m.cookie(sessionCookieName, value, time.Unix(payload.Exp, 0)))
	return nil
}

func (m *SessionManager) Viewer(r *http.Request) (ViewerSession, bool) {
	if !m.Enabled() {
		return ViewerSession{}, false
	}
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return ViewerSession{}, false
	}
	var payload ViewerSession
	if err := m.verify(cookie.Value, &payload); err != nil {
		return ViewerSession{}, false
	}
	if strings.TrimSpace(payload.Username) == "" || payload.Exp <= time.Now().Unix() {
		return ViewerSession{}, false
	}
	return payload, true
}

func (m *SessionManager) ClearViewer(w http.ResponseWriter) {
	if !m.Enabled() {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

func (m *SessionManager) SetOAuthState(w http.ResponseWriter, nextPath string) (OAuthState, error) {
	if !m.Enabled() {
		return OAuthState{}, errors.New("session manager not configured")
	}
	state := OAuthState{
		State: randomToken(24),
		Nonce: randomToken(24),
		Next:  sanitizeNextPath(nextPath),
		Exp:   time.Now().Add(10 * time.Minute).Unix(),
	}
	value, err := m.sign(state)
	if err != nil {
		return OAuthState{}, err
	}
	http.SetCookie(w, m.cookie(stateCookieName, value, time.Unix(state.Exp, 0)))
	return state, nil
}

func (m *SessionManager) OAuthState(r *http.Request) (OAuthState, bool) {
	if !m.Enabled() {
		return OAuthState{}, false
	}
	cookie, err := r.Cookie(stateCookieName)
	if err != nil {
		return OAuthState{}, false
	}
	var payload OAuthState
	if err := m.verify(cookie.Value, &payload); err != nil {
		return OAuthState{}, false
	}
	if payload.Exp <= time.Now().Unix() || payload.State == "" || payload.Nonce == "" {
		return OAuthState{}, false
	}
	payload.Next = sanitizeNextPath(payload.Next)
	return payload, true
}

func (m *SessionManager) ClearOAuthState(w http.ResponseWriter) {
	if !m.Enabled() {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     stateCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

func (m *SessionManager) cookie(name, value string, expires time.Time) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  expires,
	}
}

func (m *SessionManager) sign(payload any) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	bodyText := base64.RawURLEncoding.EncodeToString(body)
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(bodyText))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return bodyText + "." + signature, nil
}

func (m *SessionManager) verify(token string, out any) error {
	bodyText, sigText, ok := strings.Cut(token, ".")
	if !ok || bodyText == "" || sigText == "" {
		return errors.New("invalid token")
	}
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(bodyText))
	expected := mac.Sum(nil)
	actual, err := base64.RawURLEncoding.DecodeString(sigText)
	if err != nil {
		return err
	}
	if !hmac.Equal(expected, actual) {
		return errors.New("invalid signature")
	}
	body, err := base64.RawURLEncoding.DecodeString(bodyText)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

func sanitizeNextPath(nextPath string) string {
	nextPath = strings.TrimSpace(nextPath)
	if nextPath == "" || !strings.HasPrefix(nextPath, "/") || strings.HasPrefix(nextPath, "//") {
		return defaultNextPath
	}
	return nextPath
}

func randomToken(size int) string {
	if size <= 0 {
		size = 24
	}
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return base64.RawURLEncoding.EncodeToString([]byte(time.Now().UTC().Format(time.RFC3339Nano)))
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}

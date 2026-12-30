package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	SessionCookieName   = "finote_session"
	LoginCSRFCookieName = "finote_login_csrf"
	DefaultSessionTTL   = 30 * 24 * time.Hour
)

var (
	ErrInvalidSession = errors.New("invalid session")
	ErrExpiredSession = errors.New("expired session")
)

type ctxKey int

const (
	ctxKeySession ctxKey = iota
	ctxKeyCSRF
)

// Session represents an authenticated owner session parsed from the signed cookie.
type Session struct {
	Username  string
	ExpiresAt time.Time
	CSRFToken string
}

// Config configures the single-owner authentication manager.
type Config struct {
	Username      string
	PasswordHash  string
	Password      string
	SessionSecret string
	SessionTTL    time.Duration
	SecureCookie  bool
	Now           func() time.Time
}

// Manager handles single-owner authentication, signed session cookies, and CSRF validation.
type Manager struct {
	username      string
	passwordHash  string
	sessionSecret []byte
	sessionTTL    time.Duration
	secureCookie  bool
	now           func() time.Time
}

// NewFromEnv constructs a Manager from environment variables:
// OWNER_USERNAME, OWNER_PASSWORD_HASH (bcrypt) or OWNER_PASSWORD (hashed at startup),
// SESSION_SECRET, and optional COOKIE_SECURE ("true"/"1").
func NewFromEnv() (*Manager, error) {
	username := strings.TrimSpace(os.Getenv("OWNER_USERNAME"))
	if username == "" {
		username = "owner"
	}

	passwordHash := strings.TrimSpace(os.Getenv("OWNER_PASSWORD_HASH"))
	password := os.Getenv("OWNER_PASSWORD")
	if passwordHash == "" && password == "" {
		log.Println("[auth] WARNING: OWNER_PASSWORD_HASH and OWNER_PASSWORD are empty; falling back to default dev password")
		password = "finote"
	}

	secret := os.Getenv("SESSION_SECRET")
	if secret == "" {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			return nil, fmt.Errorf("generate ephemeral session secret: %w", err)
		}
		secret = hex.EncodeToString(buf)
		log.Println("[auth] WARNING: SESSION_SECRET is empty; generated ephemeral secret (sessions will reset on restart)")
	}

	secureEnv := strings.ToLower(strings.TrimSpace(os.Getenv("COOKIE_SECURE")))
	secureCookie := secureEnv == "true" || secureEnv == "1"

	return New(Config{
		Username:      username,
		PasswordHash:  passwordHash,
		Password:      password,
		SessionSecret: secret,
		SessionTTL:    DefaultSessionTTL,
		SecureCookie:  secureCookie,
	})
}

// New creates a Manager with explicit configuration.
func New(cfg Config) (*Manager, error) {
	if strings.TrimSpace(cfg.Username) == "" {
		return nil, errors.New("auth: username is required")
	}
	if cfg.SessionSecret == "" {
		return nil, errors.New("auth: session secret is required")
	}

	hash := strings.TrimSpace(cfg.PasswordHash)
	if hash == "" {
		if cfg.Password == "" {
			return nil, errors.New("auth: password or password hash is required")
		}
		var err error
		hash, err = HashPassword(cfg.Password)
		if err != nil {
			return nil, fmt.Errorf("auth: hash fallback password: %w", err)
		}
	}

	ttl := cfg.SessionTTL
	if ttl <= 0 {
		ttl = DefaultSessionTTL
	}

	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	return &Manager{
		username:      cfg.Username,
		passwordHash:  hash,
		sessionSecret: []byte(cfg.SessionSecret),
		sessionTTL:    ttl,
		secureCookie:  cfg.SecureCookie,
		now:           nowFn,
	}, nil
}

// HashPassword hashes a plaintext password using bcrypt.
func HashPassword(plain string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// CheckPassword verifies a plaintext password against a bcrypt hash.
func CheckPassword(hash, plain string) bool {
	if hash == "" || plain == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// SignSession creates an HMAC-SHA256 signed session cookie value with payload:
// username|expiryUnix|csrfToken
func (m *Manager) SignSession(username string, expiry time.Time, csrfToken string) string {
	payload := fmt.Sprintf("%s|%d|%s", username, expiry.Unix(), csrfToken)
	encodedPayload := base64.RawURLEncoding.EncodeToString([]byte(payload))
	sig := m.sign(encodedPayload)
	return encodedPayload + "." + sig
}

// VerifySession validates the signature, structure, owner username, and expiration of a session token.
func (m *Manager) VerifySession(token string) (*Session, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, ErrInvalidSession
	}

	encodedPayload, encodedSig := parts[0], parts[1]
	expectedSig := m.sign(encodedPayload)
	if !hmac.Equal([]byte(encodedSig), []byte(expectedSig)) {
		return nil, ErrInvalidSession
	}

	rawPayload, err := base64.RawURLEncoding.DecodeString(encodedPayload)
	if err != nil {
		return nil, ErrInvalidSession
	}

	fields := strings.Split(string(rawPayload), "|")
	if len(fields) != 3 {
		return nil, ErrInvalidSession
	}

	username, expStr, csrf := fields[0], fields[1], fields[2]
	if subtle.ConstantTimeCompare([]byte(username), []byte(m.username)) != 1 {
		return nil, ErrInvalidSession
	}
	if csrf == "" {
		return nil, ErrInvalidSession
	}

	expUnix, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil {
		return nil, ErrInvalidSession
	}
	expTime := time.Unix(expUnix, 0)
	if !expTime.After(m.now()) {
		return nil, ErrExpiredSession
	}

	return &Session{
		Username:  username,
		ExpiresAt: expTime,
		CSRFToken: csrf,
	}, nil
}

// Login validates credentials and, on success, writes the signed HttpOnly session cookie.
func (m *Manager) Login(w http.ResponseWriter, r *http.Request, username, password string) bool {
	userOK := subtle.ConstantTimeCompare([]byte(strings.TrimSpace(username)), []byte(m.username)) == 1
	passOK := CheckPassword(m.passwordHash, password)
	if !userOK || !passOK {
		return false
	}

	csrfToken, err := generateRandomToken(32)
	if err != nil {
		return false
	}

	expiry := m.now().Add(m.sessionTTL)
	cookieVal := m.SignSession(m.username, expiry, csrfToken)

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    cookieVal,
		Path:     "/",
		Expires:  expiry,
		MaxAge:   int(m.sessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   m.isSecure(r),
		SameSite: http.SameSiteLaxMode,
	})

	// Clear pre-login CSRF cookie if present.
	http.SetCookie(w, &http.Cookie{
		Name:     LoginCSRFCookieName,
		Value:    "",
		Path:     "/login",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   m.isSecure(r),
		SameSite: http.SameSiteLaxMode,
	})

	return true
}

// Logout clears the session cookie.
func (m *Manager) Logout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   m.isSecure(r),
		SameSite: http.SameSiteLaxMode,
	})
}

// IsAuthenticated returns true when the request carries a valid, non-expired session cookie.
func (m *Manager) IsAuthenticated(r *http.Request) bool {
	_, err := m.sessionFromRequest(r)
	return err == nil
}

// EnsureLoginCSRF returns a CSRF token for the /login form and sets a matching HttpOnly SameSite=Lax cookie.
func (m *Manager) EnsureLoginCSRF(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(LoginCSRFCookieName); err == nil && len(c.Value) >= 32 {
		return c.Value
	}
	tok, err := generateRandomToken(32)
	if err != nil {
		return ""
	}
	http.SetCookie(w, &http.Cookie{
		Name:     LoginCSRFCookieName,
		Value:    tok,
		Path:     "/login",
		MaxAge:   3600,
		HttpOnly: true,
		Secure:   m.isSecure(r),
		SameSite: http.SameSiteLaxMode,
	})
	return tok
}

// RequireAuth middleware ensures a valid signed session cookie is present.
// Unauthenticated requests are redirected to /login (or receive HX-Redirect: /login for HTMX).
// Authenticated requests get the Session and CSRF token stored in request context.
func (m *Manager) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, err := m.sessionFromRequest(r)
		if err != nil {
			if r.Header.Get("HX-Request") == "true" {
				w.Header().Set("HX-Redirect", "/login")
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		ctx := context.WithValue(r.Context(), ctxKeySession, sess)
		ctx = context.WithValue(ctx, ctxKeyCSRF, sess.CSRFToken)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// CSRFProtect middleware validates CSRF tokens on POST, PUT, PATCH, and DELETE requests.
// It checks the X-CSRF-Token header first, then the csrf_token form field, against the
// authenticated session's CSRF token. POST /login is exempted from session CSRF validation
// (using its pre-login CSRF cookie when present, or SameSite=Lax).
func (m *Manager) CSRFProtect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
			next.ServeHTTP(w, r)
			return
		}

		if r.URL.Path == "/login" && r.Method == http.MethodPost {
			// If a pre-login CSRF cookie was issued on GET /login, validate it; otherwise rely on SameSite=Lax.
			if c, err := r.Cookie(LoginCSRFCookieName); err == nil && c.Value != "" {
				candidate := extractCSRFToken(r)
				if candidate == "" || subtle.ConstantTimeCompare([]byte(candidate), []byte(c.Value)) != 1 {
					http.Error(w, "Token CSRF login tidak valid", http.StatusForbidden)
					return
				}
			}
			next.ServeHTTP(w, r)
			return
		}

		expected := CSRFToken(r.Context())
		if expected == "" {
			if sess, err := m.sessionFromRequest(r); err == nil {
				expected = sess.CSRFToken
			}
		}

		candidate := extractCSRFToken(r)
		if expected == "" || candidate == "" || subtle.ConstantTimeCompare([]byte(candidate), []byte(expected)) != 1 {
			http.Error(w, "Token CSRF tidak valid", http.StatusForbidden)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// CSRFToken retrieves the session's CSRF token from request context.
func CSRFToken(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyCSRF).(string); ok {
		return v
	}
	return ""
}

// Username retrieves the authenticated username from request context.
func Username(ctx context.Context) string {
	if s, ok := SessionFromContext(ctx); ok {
		return s.Username
	}
	return ""
}

// SessionFromContext retrieves the authenticated Session from request context.
func SessionFromContext(ctx context.Context) (*Session, bool) {
	s, ok := ctx.Value(ctxKeySession).(*Session)
	return s, ok && s != nil
}

func (m *Manager) sessionFromRequest(r *http.Request) (*Session, error) {
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil || cookie.Value == "" {
		return nil, ErrInvalidSession
	}
	return m.VerifySession(cookie.Value)
}

func (m *Manager) sign(encodedPayload string) string {
	mac := hmac.New(sha256.New, m.sessionSecret)
	mac.Write([]byte(encodedPayload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (m *Manager) isSecure(r *http.Request) bool {
	if m.secureCookie {
		return true
	}
	if r != nil {
		if r.TLS != nil {
			return true
		}
		if strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			return true
		}
	}
	return false
}

func extractCSRFToken(r *http.Request) string {
	if tok := strings.TrimSpace(r.Header.Get("X-CSRF-Token")); tok != "" {
		return tok
	}
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		_ = r.ParseMultipartForm(10 << 20)
	} else {
		_ = r.ParseForm()
	}
	return strings.TrimSpace(r.FormValue("csrf_token"))
}

func generateRandomToken(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

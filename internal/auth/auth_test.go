package auth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func newTestManager(t *testing.T, nowFn func() time.Time) *Manager {
	t.Helper()
	hash, err := HashPassword("rahasia123")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	mgr, err := New(Config{
		Username:      "owner",
		PasswordHash:  hash,
		SessionSecret: "super-secret-test-key-32-bytes!!",
		SessionTTL:    24 * time.Hour,
		Now:           nowFn,
	})
	if err != nil {
		t.Fatalf("New manager failed: %v", err)
	}
	return mgr
}

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword("finote-aman")
	if err != nil {
		t.Fatalf("HashPassword error: %v", err)
	}
	if hash == "finote-aman" {
		t.Fatal("HashPassword returned plaintext password")
	}
	if !CheckPassword(hash, "finote-aman") {
		t.Fatal("CheckPassword should succeed for matching password")
	}
	if CheckPassword(hash, "salah") {
		t.Fatal("CheckPassword should fail for wrong password")
	}
	if CheckPassword("not-a-bcrypt-hash", "finote-aman") {
		t.Fatal("CheckPassword should fail for invalid hash")
	}
}

func TestFallbackPlainPasswordHashing(t *testing.T) {
	mgr, err := New(Config{
		Username:      "owner",
		Password:      "fallback-pass",
		SessionSecret: "secret-key",
	})
	if err != nil {
		t.Fatalf("New with fallback password failed: %v", err)
	}
	if !CheckPassword(mgr.passwordHash, "fallback-pass") {
		t.Fatal("fallback password was not properly bcrypt-hashed at startup")
	}
}

func TestSessionSignVerifyAndTamperRejection(t *testing.T) {
	baseTime := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	now := baseTime
	mgr := newTestManager(t, func() time.Time { return now })

	expiry := baseTime.Add(2 * time.Hour)
	token := mgr.SignSession("owner", expiry, "csrf-abc-123")

	sess, err := mgr.VerifySession(token)
	if err != nil {
		t.Fatalf("VerifySession valid token failed: %v", err)
	}
	if sess.Username != "owner" || sess.CSRFToken != "csrf-abc-123" || sess.ExpiresAt.Unix() != expiry.Unix() {
		t.Fatalf("unexpected session fields: %+v", sess)
	}

	// Tampered payload
	parts := strings.Split(token, ".")
	tamperedPayload := "X" + parts[0][1:] + "." + parts[1]
	if _, err := mgr.VerifySession(tamperedPayload); err == nil {
		t.Fatal("expected error for tampered payload")
	}

	// Tampered signature
	tamperedSig := parts[0] + "." + "X" + parts[1][1:]
	if _, err := mgr.VerifySession(tamperedSig); err == nil {
		t.Fatal("expected error for tampered signature")
	}

	// Wrong username signed with same secret
	wrongUserToken := mgr.SignSession("hacker", expiry, "csrf-abc-123")
	if _, err := mgr.VerifySession(wrongUserToken); err == nil {
		t.Fatal("expected error for non-owner username")
	}

	// Malformed token
	if _, err := mgr.VerifySession("no-dot-separator"); err == nil {
		t.Fatal("expected error for malformed token")
	}

	// Expired session
	now = expiry.Add(1 * time.Second)
	if _, err := mgr.VerifySession(token); err != ErrExpiredSession {
		t.Fatalf("expected ErrExpiredSession, got %v", err)
	}
}

func TestLoginAndLogout(t *testing.T) {
	mgr := newTestManager(t, time.Now)

	// Invalid credentials
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/login", nil)
	if mgr.Login(rec, req, "owner", "wrong") {
		t.Fatal("Login should fail for wrong password")
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatal("no cookie should be set on failed login")
	}

	// Valid credentials
	rec = httptest.NewRecorder()
	if !mgr.Login(rec, req, "owner", "rahasia123") {
		t.Fatal("Login should succeed for valid credentials")
	}
	var sessionCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == SessionCookieName {
			sessionCookie = c
			break
		}
	}
	if sessionCookie == nil {
		t.Fatal("expected session cookie to be set")
	}
	if !sessionCookie.HttpOnly || sessionCookie.SameSite != http.SameSiteLaxMode || sessionCookie.Path != "/" {
		t.Fatalf("unexpected cookie flags: %+v", sessionCookie)
	}
	if _, err := mgr.VerifySession(sessionCookie.Value); err != nil {
		t.Fatalf("session cookie failed verification: %v", err)
	}

	// Logout clears cookie
	logoutRec := httptest.NewRecorder()
	mgr.Logout(logoutRec, req)
	var cleared *http.Cookie
	for _, c := range logoutRec.Result().Cookies() {
		if c.Name == SessionCookieName {
			cleared = c
			break
		}
	}
	if cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("expected Logout to clear session cookie, got %+v", cleared)
	}
}

func TestRequireAuthMiddleware(t *testing.T) {
	mgr := newTestManager(t, time.Now)

	protected := mgr.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if CSRFToken(r.Context()) == "" {
			t.Error("expected non-empty CSRF token in context")
		}
		if Username(r.Context()) != "owner" {
			t.Errorf("expected username owner, got %q", Username(r.Context()))
		}
		w.WriteHeader(http.StatusOK)
	}))

	// Unauthenticated standard GET -> 303 redirect to /login
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	protected.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Fatalf("expected 303 /login redirect, got %d %q", rec.Code, rec.Header().Get("Location"))
	}

	// Unauthenticated HTMX request -> 401 with HX-Redirect: /login
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/sheets/tx/new", nil)
	req.Header.Set("HX-Request", "true")
	protected.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || rec.Header().Get("HX-Redirect") != "/login" {
		t.Fatalf("expected 401 HX-Redirect:/login, got %d %q", rec.Code, rec.Header().Get("HX-Redirect"))
	}

	// Authenticated request -> 200 OK
	loginRec := httptest.NewRecorder()
	mgr.Login(loginRec, httptest.NewRequest(http.MethodPost, "/login", nil), "owner", "rahasia123")
	var sessCookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == SessionCookieName {
			sessCookie = c
		}
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(sessCookie)
	protected.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for authenticated request, got %d", rec.Code)
	}
}

func TestCSRFProtectMiddleware(t *testing.T) {
	mgr := newTestManager(t, time.Now)

	handler := mgr.RequireAuth(mgr.CSRFProtect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	// Mint a valid session cookie
	token := mgr.SignSession("owner", time.Now().Add(time.Hour), "valid-csrf-token")
	sessCookie := &http.Cookie{Name: SessionCookieName, Value: token}

	// 1. POST without CSRF token -> 403
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/transactions", nil)
	req.AddCookie(sessCookie)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when CSRF token missing, got %d", rec.Code)
	}

	// 2. POST with wrong X-CSRF-Token header -> 403
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/transactions", nil)
	req.AddCookie(sessCookie)
	req.Header.Set("X-CSRF-Token", "wrong-token")
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for wrong CSRF header, got %d", rec.Code)
	}

	// 3. POST with valid X-CSRF-Token header -> 200
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/transactions", nil)
	req.AddCookie(sessCookie)
	req.Header.Set("X-CSRF-Token", "valid-csrf-token")
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid X-CSRF-Token header, got %d", rec.Code)
	}

	// 4. POST with valid csrf_token form field -> 200
	form := url.Values{}
	form.Set("csrf_token", "valid-csrf-token")
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/transactions", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(sessCookie)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid csrf_token form field, got %d", rec.Code)
	}

	// 5. POST /login skips session CSRF check (outside RequireAuth)
	loginHandler := mgr.CSRFProtect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/login", nil)
	loginHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for POST /login without session CSRF, got %d", rec.Code)
	}
}

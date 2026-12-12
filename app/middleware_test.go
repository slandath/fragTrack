package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequireSecret(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := requireSecret("s3cret", next)

	// Health endpoint is exempt.
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz: got %d, want 200", rec.Code)
	}

	// Missing secret is rejected.
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no secret: got %d, want 401", rec.Code)
	}

	// Query param works and sets the cookie.
	req = httptest.NewRequest(http.MethodGet, "/?key=s3cret", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("query secret: got %d, want 200", rec.Code)
	}
	if rec.Result().Header.Get("Set-Cookie") == "" {
		t.Fatal("expected Set-Cookie after query secret")
	}

	// Cookie works on subsequent requests.
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: cookieName, Value: "s3cret"})
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("cookie secret: got %d, want 200", rec.Code)
	}

	// Header works for API clients.
	req = httptest.NewRequest(http.MethodPost, "/api/fragrances/f1/refresh-prices", nil)
	req.Header.Set("X-App-Secret", "s3cret")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("header secret: got %d, want 200", rec.Code)
	}
}

func TestSecretCookieAttributes(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := requireSecret("s3cret", next)

	// Behind Railway's TLS-terminating proxy the app sees plain HTTP
	// with X-Forwarded-Proto: https — the cookie must be Secure there.
	req := httptest.NewRequest(http.MethodGet, "/?key=s3cret", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	setCookie := rec.Result().Header.Get("Set-Cookie")
	for _, want := range []string{"HttpOnly", "Secure", "SameSite=Lax"} {
		if !strings.Contains(setCookie, want) {
			t.Fatalf("proxied https cookie must include %q, got %q", want, setCookie)
		}
	}

	// Plain-HTTP local runs keep working: HttpOnly and SameSite still
	// apply, Secure is omitted so browsers store the cookie.
	req = httptest.NewRequest(http.MethodGet, "/?key=s3cret", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	setCookie = rec.Result().Header.Get("Set-Cookie")
	for _, want := range []string{"HttpOnly", "SameSite=Lax"} {
		if !strings.Contains(setCookie, want) {
			t.Fatalf("local http cookie must include %q, got %q", want, setCookie)
		}
	}
	if strings.Contains(setCookie, "Secure") {
		t.Fatalf("local http cookie must not be Secure, got %q", setCookie)
	}
}

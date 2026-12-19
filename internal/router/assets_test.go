package router

import (
	"acm/internal/config"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func TestEmbeddedFrontend(t *testing.T) {
	t.Chdir(t.TempDir())
	origin, _ := url.Parse(config.LocalOrigin)
	router := New(&config.Config{Origin: origin}, nil)
	request := func(method, path string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, config.LocalOrigin+path, nil)
		r.RemoteAddr = "127.0.0.1:9001"
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("Location") != "" {
			t.Fatalf("%s %s got %d, want %d without redirects", method, path, w.Code, want)
		}
		if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Referrer-Policy") != "no-referrer" ||
			w.Header().Get("Content-Security-Policy") == "" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("%s missing security headers", path)
		}
		return w
	}

	page := request(http.MethodGet, "/", http.StatusOK)
	html := page.Body.String()
	if !strings.HasPrefix(page.Header().Get("Content-Type"), "text/html") ||
		request(http.MethodGet, "/admin", http.StatusOK).Body.String() != html {
		t.Fatal("claim and admin should serve the same HTML entry point")
	}
	paths := regexp.MustCompile(`(?:src|href)="(/assets/[^"]+)"`).FindAllStringSubmatch(html, -1)
	if len(paths) == 0 {
		t.Fatal("missing built asset references")
	}
	for _, match := range paths {
		path := match[1]
		get := request(http.MethodGet, path, http.StatusOK)
		head := request(http.MethodHead, path, http.StatusOK)
		if get.Body.Len() == 0 || head.Body.Len() != 0 || get.Header().Get("Content-Type") == "" ||
			strings.HasPrefix(get.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("unexpected embedded asset response for %s", path)
		}
	}
	for _, path := range []string{
		"/index.html", "/admin/", "/admin/setup", "/unknown", "/.env", "/frontend/dist/index.html",
		"/assets", "/assets/", "/assets/missing.js", "/assets/.env", "/assets/../index.html",
		"/assets/../../.env", "/assets//index.html", "/assets/./index.html",
	} {
		request(http.MethodGet, path, http.StatusNotFound)
	}
	request(http.MethodGet, "/assets/%2e%2e/index.html", http.StatusForbidden)
}

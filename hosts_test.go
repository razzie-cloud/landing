package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHostRouting(t *testing.T) {
	for _, tc := range []struct{ domain, scheme, port string }{
		{"example.com", "https", ""},
		{"example.com", "https", "8443"},
		{"localhost", "http", "9191"},
	} {
		t.Run(tc.domain+":"+tc.port, func(t *testing.T) {
			p, err := loadPage(tc.domain, tc.scheme, tc.port, "apps.example.json")
			if err != nil {
				t.Fatal(err)
			}
			verifier, signed := homeTestIdentity(t, p.HomeOrigin)
			handler, err := newHostHandler(p, verifier)
			if err != nil {
				t.Fatal(err)
			}
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				for _, path := range []string{"/", "/index.html"} {
					// Supplied identity and forwarded hosts cannot personalize the apex.
					r := signed(method, path, "Alice", true)
					public := httptest.NewRequest(method, p.Origin+path, nil)
					r.Host = strings.ToUpper(public.Host)
					r.Header.Set("X-Forwarded-Host", p.HomeHost)
					w := httptest.NewRecorder()
					handler.ServeHTTP(w, r)
					if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-cache" || strings.Contains(w.Header().Get("Content-Security-Policy"), "script-src") {
						t.Fatalf("public %s %s: %d %v", method, path, w.Code, w.Header())
					}
					if strings.Contains(w.Body.String(), "Alice") || strings.Contains(w.Body.String(), "Administrator") {
						t.Fatal("identity leaked onto public page")
					}
					if method == http.MethodGet && (!strings.Contains(w.Body.String(), "Sign in") || !strings.Contains(w.Body.String(), `content="`+p.Origin+`/"`)) {
						t.Fatal("missing public content or canonical origin")
					}
					if method == http.MethodHead && w.Body.Len() != 0 {
						t.Fatal("public HEAD returned a body")
					}

					// Routing must preserve the signed URI, including query parameters.
					r = signed(method, path+"?tab=apps&filter=a%2Fb", "Bob", false)
					r.Host = strings.ToUpper(r.Host)
					r.Header.Set("X-Forwarded-Host", public.Host)
					w = httptest.NewRecorder()
					handler.ServeHTTP(w, r)
					if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
						t.Fatalf("Home %s %s: %d %v", method, path, w.Code, w.Header())
					}
					if method == http.MethodGet && (!strings.Contains(w.Body.String(), "Bob") || !strings.Contains(w.Body.String(), `content="`+p.HomeOrigin+`/"`)) {
						t.Fatal("missing personal content or Home canonical origin")
					}
					if method == http.MethodHead && w.Body.Len() != 0 {
						t.Fatal("Home HEAD returned a body")
					}
				}
			}
			for _, path := range []string{"/", "/_auth/callback"} {
				w := httptest.NewRecorder()
				r := httptest.NewRequest(http.MethodGet, p.HomeOrigin+path, nil)
				r.Header.Set("X-Forwarded-Host", tc.domain)
				handler.ServeHTTP(w, r)
				if w.Code != http.StatusUnauthorized || w.Header().Get("Cache-Control") != "no-store" {
					t.Fatalf("unsigned Home %s: %d", path, w.Code)
				}
			}
			for _, origin := range []string{p.Origin, p.HomeOrigin} {
				for _, path := range []string{"/landing.css", "/assets/navigation.js"} {
					w := httptest.NewRecorder()
					handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, origin+path, nil))
					if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "public, max-age=60, s-maxage=300" {
						t.Fatalf("asset %s%s: %d %v", origin, path, w.Code, w.Header())
					}
				}
			}
			for _, host := range []string{"unknown.example", "127.0.0.1:8080", "home." + tc.domain + ".evil", p.HomeHost + ":1234"} {
				for _, path := range []string{"/", "/index.html", "/assets/navigation.js"} {
					r := signed(http.MethodGet, path, "Alice", true)
					r.Host = host
					r.Header.Set("X-Forwarded-Host", p.HomeHost)
					w := httptest.NewRecorder()
					handler.ServeHTTP(w, r)
					if w.Code != http.StatusNotFound {
						t.Fatalf("unknown host %s: %d", host, w.Code)
					}
				}
			}
			for _, path := range []string{"/healthz", "/readyz"} {
				for _, method := range []string{http.MethodGet, http.MethodHead} {
					r := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, nil)
					w := httptest.NewRecorder()
					handler.ServeHTTP(w, r)
					if w.Code != http.StatusOK || method == http.MethodHead && w.Body.Len() != 0 {
						t.Fatalf("private probe %s %s: %d", method, path, w.Code)
					}
				}
			}
			r := signed(http.MethodGet, "/?tab=apps", "Alice", true)
			r.URL.RawQuery = "tab=other"
			r.RequestURI = "/?tab=other"
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != http.StatusUnauthorized {
				t.Fatal("Home accepted a modified signed URI")
			}
		})
	}
}

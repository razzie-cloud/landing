package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicLanguageNegotiation(t *testing.T) {
	config := configFile(t, `{"apps":[
		{"name":"Files","subdomain":"files","description":"Browse, upload, and share your files."},
		{"name":"Logs","subdomain":"logs","description":"View container logs. Administrator access required."},
		{"name":"Files","subdomain":"custom","description":"Custom description"}
	]}`)
	p, err := loadPage("example.com", "https", "", config)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := newHandler(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		header, language, signIn string
	}{
		{"", "en", "Sign in"},
		{"fr", "en", "Sign in"},
		{"hu;q=0.4, en-GB;q=0.9", "en", "Sign in"},
		{"hu-HU, en;q=0.5", "hu", "Bejelentkezés"},
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			r := httptest.NewRequest(method, "/index.html", nil)
			r.Header.Set("Accept-Language", tc.header)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != http.StatusOK || w.Header().Get("Content-Language") != tc.language ||
				w.Header().Get("Vary") != "Accept-Language" || w.Header().Get("Cache-Control") != "no-cache" {
				t.Fatalf("%s %q: %d %v", method, tc.header, w.Code, w.Header())
			}
			if method == http.MethodHead {
				if w.Body.Len() != 0 || w.Header().Get("Content-Length") == "" {
					t.Fatal("public HEAD must describe the selected language without returning a body")
				}
				continue
			}
			body := w.Body.String()
			for _, want := range []string{`<html lang="` + tc.language + `">`, tc.signIn, `href="https://home.example.com/"`, `href="https://custom.example.com/">Files</a>`, "Custom description"} {
				if !strings.Contains(body, want) {
					t.Errorf("%s response missing %q", tc.language, want)
				}
			}
			if tc.language == "hu" {
				for _, want := range []string{"A saját kis helyed az", "<span>interneten.</span>", "Fájlok", "Naplók", "Böngészd, töltsd fel", "Konténernaplók megtekintése", `<meta property="og:title" content="Razzie Cloud – A saját kis helyed az interneten">`} {
					if !strings.Contains(body, want) {
						t.Errorf("Hungarian public response missing %q", want)
					}
				}
			}
		}
	}
	for _, path := range []string{"/healthz", "/landing.css", "/internal/locale/hu.json", "/assets/locale/hu.json"} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set("Accept-Language", "hu")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		wantStatus := http.StatusOK
		if strings.HasSuffix(path, ".json") {
			wantStatus = http.StatusNotFound
		}
		if w.Code != wantStatus || w.Header().Get("Content-Language") != "" || w.Header().Get("Vary") != "" {
			t.Fatalf("non-page response %s changed: %d %v", path, w.Code, w.Header())
		}
	}
}

func TestHomeLanguageNegotiation(t *testing.T) {
	p, err := loadPage("example.com", "https", "", "apps.example.json")
	if err != nil {
		t.Fatal(err)
	}
	verifier, signed := homeTestIdentity(t, p.HomeOrigin)
	handler, err := newHostHandler(p, verifier)
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		r := signed(method, "/index.html?tab=apps", "Alice <admin>", true)
		r.Header.Add("Accept-Language", "de;q=0.9")
		r.Header.Add("Accept-Language", "hu;q=0.8")
		r.Header.Set("If-None-Match", "*")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusOK || w.Header().Get("Content-Language") != "hu" ||
			w.Header().Get("Vary") != "Accept-Language" || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s Home: %d %v", method, w.Code, w.Header())
		}
		if method == http.MethodHead {
			if w.Body.Len() != 0 {
				t.Fatal("Home HEAD returned a body")
			}
			continue
		}
		body := w.Body.String()
		for _, want := range []string{`<html lang="hu">`, "Üdv itthon,", "Alice &lt;admin&gt;!", "Rendszergazda", "Eszközök és munkamenetek", `href="https://auth.example.com/#devices"`} {
			if !strings.Contains(body, want) {
				t.Errorf("Hungarian Home response missing %q", want)
			}
		}
		if strings.Contains(body, "Alice <admin>") {
			t.Fatal("Home did not escape the username")
		}
	}
	r := httptest.NewRequest(http.MethodGet, p.HomeOrigin+"/", nil)
	r.Header.Set("Accept-Language", "hu")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized || w.Header().Get("Content-Language") != "hu" ||
		w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), "Ellenőrzött bejelentkezés szükséges") {
		t.Fatalf("unsigned Home response: %d %v %s", w.Code, w.Header(), w.Body.String())
	}
}

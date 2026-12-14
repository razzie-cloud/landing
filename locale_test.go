package main

import (
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicLanguageNegotiation(t *testing.T) {
	config := configFile(t, `{"apps":[
		{"name":"Files","subdomain":"files","description":"Store and share files.","translations":{"hu":{"name":"Fájlok","description":"Tárold és oszd meg a fájljaidat."}}},
		{"name":"Logs","subdomain":"logs","description":"View container logs."},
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
		{"zz", "en", "Sign in"},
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
			for _, want := range []string{`<html lang="` + tc.language + `">`, tc.signIn, `href="https://home.example.com/"`, `href="https://custom.example.com/"`, "Custom description"} {
				if !strings.Contains(body, want) {
					t.Errorf("%s response missing %q", tc.language, want)
				}
			}
			if tc.language == "en" && !strings.Contains(body, html.EscapeString("Keep control of your data with a simple cloud that's light on resources and affordable to host. Sign in securely with a passkey stored on your device, without a password.")) {
				t.Error("English public response is missing the data ownership and passkey description")
			}
			if tc.language == "hu" {
				for _, want := range []string{"Személyes, saját üzemeltetésű felhőprojekt", "Tartsd kézben az adataidat egy könnyen használható, kis erőforrásigényű és olcsón üzemeltethető felhővel. Jelentkezz be biztonságosan az eszközödön tárolt jelkulccsal, jelszó nélkül.", "A saját kis helyed az", "<span>interneten.</span>", "Fájlok", "Produktivitás", "Tárold és oszd meg", `<meta property="og:title" content="Razzie Cloud – A saját kis helyed az interneten">`} {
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
		for _, want := range []string{`<html lang="hu">`, "Üdv itthon,", "Alice &lt;admin&gt;!", "Rendszergazda", `title="Saját fiók kezelése"`, `href="https://auth.example.com/"`} {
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

func TestConfiguredCardsOwnTheirTranslations(t *testing.T) {
	config := configFile(t, `{"apps":[
  {"name":"Launchpad","subdomain":"launchpad","description":"Arbitrary operator copy.","translations":{"hu":{"name":"Indítópult","description":"Egyéni & leírás"},"de":{"name":"Startpunkt","description":"Eigener <Text>"}}},
  {"name":"Sign in","url":"https://external.example/","description":"Applications"},
  {"name":"Partial","subdomain":"partial","description":"English fallback","translations":{"hu":{"name":"Részleges"}}}
 ]}`)
	p, err := loadPage("example.com", "https", "", config)
	if err != nil {
		t.Fatal(err)
	}
	verifier, signed := homeTestIdentity(t, p.HomeOrigin)
	handler, err := newHostHandler(p, verifier)
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"public", "home"} {
		for _, tc := range []struct{ accept, tag, name, description string }{
			{"hu-HU,en;q=0.5", "hu", "Indítópult", "Egyéni &amp; leírás"},
			{"de-AT,en;q=0.5", "de", "Startpunkt", "Eigener &lt;Text&gt;"},
			{"hu;q=0.4,de;q=0.9", "de", "Startpunkt", "Eigener &lt;Text&gt;"},
			{"zz", "en", "Launchpad", "Arbitrary operator copy."},
		} {
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				r := signed(method, "/", "Alice", true)
				if host == "public" {
					r.Host = "example.com"
				}
				r.Header.Set("Accept-Language", tc.accept)
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, r)
				if w.Code != 200 || w.Header().Get("Content-Language") != tc.tag || w.Header().Get("Vary") != "Accept-Language" {
					t.Fatalf("%s %s: %d %v", host, tc.accept, w.Code, w.Header())
				}
				if method == http.MethodHead {
					if w.Body.Len() != 0 {
						t.Fatal("HEAD returned body")
					}
					continue
				}
				body := w.Body.String()
				for _, want := range []string{`<html lang="` + tc.tag + `">`, tc.name, tc.description, `href="https://launchpad.example.com/"`, `href="https://external.example/"`, `<strong>Sign in</strong><span>Applications</span>`, "English fallback"} {
					if !strings.Contains(body, want) {
						t.Errorf("%s %s missing %q", host, tc.accept, want)
					}
				}
				if tc.tag == "hu" && !strings.Contains(body, "Részleges") {
					t.Fatal("partial field translation missing")
				}
				// Adding a config-only language leaves fixed interface copy on its English fallback.
				if tc.tag == "de" && !strings.Contains(body, `id="productivity-title">Productivity</h2>`) {
					t.Fatal("interface fallback missing")
				}
			}
		}
	}
}

func TestInvalidConfiguredTranslations(t *testing.T) {
	for _, translations := range []string{
		`{"not a tag":{"name":"Bad"}}`, `{"und":{"name":"Bad"}}`,
		`{"hu-hu":{"name":"Bad"}}`, `{"hu":{}}`, `{"hu":null}`,
		`{"hu":{"name":"   "}}`, `{"hu":{"name":"Valid","description":"   "}}`,
	} {
		config := configFile(t, `{"apps":[{"name":"App","subdomain":"app","translations":`+translations+`}]}`)
		if _, err := loadPage("example.com", "https", "", config); err == nil {
			t.Errorf("accepted %s", translations)
		}
	}
}

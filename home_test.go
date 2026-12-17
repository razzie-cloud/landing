package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"aidanwoods.dev/go-paseto"
	"github.com/razzie-cloud/landing/internal/gatewayidentity"
)

func homeTestIdentity(t *testing.T, origin string) (*gatewayidentity.Verifier, func(string, string, string, bool) *http.Request) {
	t.Helper()
	key := paseto.NewV4AsymmetricSecretKey()
	sum := sha256.Sum256(key.Public().ExportBytes())
	kid := hex.EncodeToString(sum[:16])
	now := time.Now().UTC().Truncate(time.Second)
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": "https://auth.example.com", "expires_at": now.Add(5 * time.Minute),
			"keys": []any{map[string]any{"kid": kid, "public_key": key.Public().ExportHex(), "not_before": now.Add(-time.Hour), "expires_at": now.Add(time.Hour)}},
		})
	}))
	t.Cleanup(gateway.Close)
	verifier, err := gatewayidentity.New(t.Context(), gateway.URL, origin)
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, name string, admin bool) *http.Request {
		r := httptest.NewRequest(method, origin+path, nil)
		token := paseto.NewToken()
		token.SetIssuer("https://auth.example.com")
		token.SetAudience(origin)
		token.SetSubject("aaaaaaaa-aaaa-4aaa-aaaa-aaaaaaaaaaaa")
		token.SetIssuedAt(now)
		token.SetNotBefore(now)
		token.SetExpiration(now.Add(time.Minute))
		token.SetString("name", name)
		token.SetString("method", method)
		token.SetString("uri", path)
		_ = token.Set("admin", admin)
		token.SetFooter([]byte(kid))
		r.Header.Set(gatewayidentity.Header, token.V4Sign(key, nil))
		r.Header.Set("X-Auth-Request-User", "aaaaaaaa-aaaa-4aaa-aaaa-aaaaaaaaaaaa")
		r.Header.Set("X-Auth-Request-Name", name)
		r.Header.Set("X-Auth-Request-Admin", "true") // Never authorizes the badge.
		return r
	}
	return verifier, request
}

func TestHomeRequiresSignedIdentity(t *testing.T) {
	for _, mode := range []string{"home", "both"} {
		t.Run(mode, func(t *testing.T) {
			testHomeRequiresSignedIdentity(t, mode)
		})
	}
}

func testHomeRequiresSignedIdentity(t *testing.T, mode string) {
	p, err := loadPage("example.com", "https", "", "apps.example.json")
	if err != nil {
		t.Fatal(err)
	}
	newHandler := func(verifier *gatewayidentity.Verifier) (http.Handler, error) {
		if mode == "both" {
			return newHostHandler(p, verifier)
		}
		p.Home, p.Origin = true, p.HomeOrigin
		return newIdentityHandler(p, verifier)
	}
	if _, err := newHandler(nil); err == nil {
		t.Fatal("Home accepted missing verifier")
	}
	verifier, request := homeTestIdentity(t, p.HomeOrigin)
	handler, err := newHandler(verifier)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/", "/index.html"} {
		r := request("GET", path, "Spoofed", true)
		r.Header.Del(gatewayidentity.Header)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized || strings.Contains(w.Body.String(), "Spoofed") {
			t.Fatalf("unsigned %s: %d %s", path, w.Code, w.Body.String())
		}
	}
	// Concurrent users must receive their own escaped welcome and signed role.
	var wg sync.WaitGroup
	for _, tc := range []struct {
		name  string
		admin bool
	}{{"Alice", true}, {"Bob", false}, {"<script>alert(1)</script>", false}} {
		wg.Go(func() {
			w := httptest.NewRecorder()
			r := request("GET", "/", tc.name, tc.admin)
			r.Header.Set("If-None-Match", "*")
			handler.ServeHTTP(w, r)
			body := w.Body.String()
			if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("personal response: %d %v", w.Code, w.Header())
			}
			if !strings.Contains(w.Header().Get("Content-Security-Policy"), "script-src 'self'") || !strings.Contains(body, `<script src="assets/navigation.js" defer></script>`) {
				t.Error("Home must load its local navigation script under CSP")
			}
			for _, want := range []string{"Welcome home,", `class="account-link" href="https://auth.example.com/" title="Manage your account"`, `href="https://files.example.com/"`, `content="noindex, nofollow"`} {
				if !strings.Contains(body, want) {
					t.Errorf("missing %s", want)
				}
			}
			if strings.Count(body, `href="https://auth.example.com/"`) != 1 || strings.Contains(body, "<details") || strings.Contains(body, "/#devices") {
				t.Error("Home must link directly to the account page without a dropdown")
			}
			if strings.Contains(body, ">Administrator</span>") != tc.admin {
				t.Error("badge did not follow signed role")
			}
			if strings.Contains(body, "Sign in") || strings.Contains(body, "<script>") || strings.Contains(body, r.Header.Get(gatewayidentity.Header)) {
				t.Error("unsafe or anonymous content on Home")
			}
			if tc.name == "Bob" && (strings.Contains(body, "Alice") || !strings.Contains(body, "Bob")) {
				t.Error("personalization leaked across requests")
			}
			if strings.HasPrefix(tc.name, "<") && !strings.Contains(body, "&lt;script&gt;") {
				t.Error("username was not escaped")
			}
		})
	}
	wg.Wait()
	for _, path := range []string{"/healthz", "/readyz"} {
		for _, method := range []string{"GET", "HEAD"} {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(method, path, nil))
			if w.Code != 200 || method == "HEAD" && w.Body.Len() != 0 {
				t.Fatalf("private probe %s: %d", path, w.Code)
			}
		}
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, request("HEAD", "/", "Alice", true))
	if w.Code != 200 || w.Body.Len() != 0 {
		t.Fatal("Home HEAD response")
	}
	for _, path := range []string{"/landing.css", "/assets/account-header.css", "/assets/navigation.js", "/assets/icons/planner.svg", "/main.go", "/internal/gatewayidentity/verifier.go"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, request("GET", path, "Alice", true))
		want := 200
		if strings.HasSuffix(path, ".go") {
			want = 404
		}
		if w.Code != want {
			t.Fatalf("signed %s: %d", path, w.Code)
		}
	}
}

func TestAdministrationFollowsSignedRole(t *testing.T) {
	p, err := loadPage("example.com", "https", "", configFile(t, `{"apps":[
		{"name":"Files","subdomain":"files","description":"Store and share files.","icon":"files"},
		{"name":"Logs","subdomain":"logs","description":"View container logs.","icon":"logs"},
		{"name":"Metrics","subdomain":"metrics","description":"View traffic and response times by host.","icon":"chart","translations":{"hu":{"name":"Metrikák","description":"Forgalom és válaszidők megtekintése hosztonként."}}}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	verifier, signed := homeTestIdentity(t, p.HomeOrigin)
	handler, err := newHostHandler(p, verifier)
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"en", "hu"} {
		for _, state := range []string{"public", "user", "admin"} {
			w := httptest.NewRecorder()
			r := signed("GET", "/", "Alice", state == "admin")
			r.Header.Set("Accept-Language", lang)
			if state == "public" {
				r.Host = "example.com"
			}
			handler.ServeHTTP(w, r)
			body := w.Body.String()
			if w.Code != http.StatusOK {
				t.Fatalf("%s: %d", state, w.Code)
			}
			if strings.Contains(body, `id="administration-title"`) != (state == "admin") ||
				strings.Contains(body, `href="https://logs.example.com/"`) != (state == "admin") ||
				strings.Contains(body, `href="https://metrics.example.com/"`) != (state == "admin") {
				t.Errorf("%s: administration must follow the verified role", state)
			}
			apps, _, _ := strings.Cut(strings.SplitN(body, `id="destinations"`, 2)[1], "</section>")
			if strings.Count(apps, `class="service-link"`) != 1 || strings.Contains(apps, "Logs") || strings.Contains(apps, "metrics.example.com") ||
				strings.Contains(apps, "Devices &amp; sessions") || strings.Contains(apps, "Sign in") {
				t.Errorf("%s: application grid includes non-application controls", state)
			}

			if state == "admin" {
				name, description := "Metrics", "View traffic and response times by host."
				if lang == "hu" {
					name, description = "Metrikák", "Forgalom és válaszidők megtekintése hosztonként."
				}
				for _, want := range []string{name, description, `src="assets/icons/logs.svg"`, `src="assets/icons/chart.svg"`} {
					if !strings.Contains(body, want) {
						t.Errorf("%s: administrator card missing %q", lang, want)
					}
				}
			}
		}
	}
	// An administrator without configured tools must not get an empty section.
	p.Apps = p.Apps[:1]
	p.Home, p.IsAdmin = true, true
	body, err := render(p)
	if err != nil || strings.Contains(string(body), `id="administration-title"`) {
		t.Fatalf("empty administration section: %v", err)
	}
}

func TestFunctionalCategories(t *testing.T) {
	p := page{Apps: []app{
		{Name: "Files", Subdomain: "files"},
		{Name: "Chess", Subdomain: "chess"},
		{Name: "Planner", Subdomain: "planner"},
		{Name: "Dev Tools", Subdomain: "devtools"},
		{Name: "Watchtower", Subdomain: "watchtower"},
		{Name: "Gomoku", Subdomain: "gomoku"},
		{Name: "Sudoku", Subdomain: "sudoku"},
		{Name: "Notes", Subdomain: "notes"},
		{Name: "Custom", URL: "https://custom.example/"},
		{Name: "Logs", Subdomain: "logs"},
		{Name: "Metrics", Subdomain: "metrics"},
	}}
	categories := p.Categories()
	if len(categories) != 3 {
		t.Fatalf("got %d categories", len(categories))
	}
	for i, want := range []string{"Files,Planner,Notes,Custom", "Chess,Gomoku,Sudoku", "Dev Tools,Watchtower"} {
		var names []string
		for _, a := range categories[i].Apps {
			names = append(names, a.Name)
		}
		if got := strings.Join(names, ","); got != want {
			t.Errorf("category %d: got %q, want %q", i, got, want)
		}
	}
	p.Apps = []app{{Name: "Logs", Subdomain: "logs"}}
	if len(p.Categories()) != 0 {
		t.Fatal("empty categories should be hidden")
	}
}

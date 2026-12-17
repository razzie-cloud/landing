package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/razzie-cloud/landing/internal/gatewayidentity"
	"github.com/razzie-cloud/landing/internal/healthcheck"
	"github.com/razzie-cloud/landing/internal/locale"
	"golang.org/x/text/language"
)

//go:embed index.html landing.css assets
var assets embed.FS
var pageTemplate = template.Must(template.ParseFS(assets, "index.html"))

var label = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

type app struct {
	Name         string                    `json:"name"`
	Subdomain    string                    `json:"subdomain,omitempty"`
	URL          string                    `json:"url,omitempty"`
	Description  string                    `json:"description"`
	Icon         string                    `json:"icon,omitempty"`
	Host         string                    `json:"-"`
	Translations map[string]appTranslation `json:"translations,omitempty"`
}
type appTranslation struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}
type page struct {
	locale.Language
	Origin, AuthOrigin, AuthHost string
	HomeOrigin, HomeHost         string
	Apps                         []app
	Home                         bool
	Username                     string
	IsAdmin                      bool
}

type heading struct {
	Before, Accent, After string
}

func (p page) Heading() heading {
	if p.Home {
		before, after, _ := strings.Cut(p.T("Welcome home, {name}."), "{name}")
		// Trailing punctuation follows the username inside the highlight.
		if after == "." || after == "!" {
			return heading{Before: before, Accent: p.Username + after}
		}
		return heading{Before: before, Accent: p.Username, After: after}
	}
	title := p.T("Your little corner of the internet.")
	if i := strings.LastIndexByte(title, ' '); i >= 0 {
		return heading{Before: title[:i+1], Accent: title[i+1:]}
	}
	return heading{Accent: title}
}

type appCategory struct {
	ID, Title string
	Apps      []app
}

func (p page) Categories() []appCategory {
	categories := []appCategory{
		{ID: "productivity", Title: p.T("Productivity")},
		{ID: "games", Title: p.T("Games")},
		{ID: "developer-tools", Title: p.T("Utilities")},
	}
	for _, a := range p.Apps {
		index := 0
		switch a.Subdomain {
		case "logs", "metrics":
			continue
		case "chess", "gomoku", "sudoku":
			index = 1
		case "devtools", "watchtower":
			index = 2
		}
		categories[index].Apps = append(categories[index].Apps, a)
	}
	var populated []appCategory
	for _, category := range categories {
		if len(category.Apps) > 0 {
			populated = append(populated, category)
		}
	}
	return populated
}

func (p page) Administration() []app {
	if !p.Home || !p.IsAdmin {
		return nil
	}
	var apps []app
	for _, a := range p.Apps {
		if a.Subdomain == "logs" || a.Subdomain == "metrics" {
			apps = append(apps, a)
		}
	}
	return apps
}

func (p page) Card(a app) app {
	translated := a.Translations[p.Tag()]
	if translated.Name != "" {
		a.Name = translated.Name
	}
	if translated.Description != "" {
		a.Description = translated.Description
	}
	return a
}

func hostname(s string) bool {
	if len(s) > 253 {
		return false
	}
	for _, part := range strings.Split(s, ".") {
		if !label.MatchString(part) {
			return false
		}
	}
	return true
}

func loadPage(domain, scheme, port, config string) (page, error) {
	var p page
	if !hostname(domain) {
		return p, errors.New("DOMAIN must be a hostname without a scheme, port, or path")
	}
	if scheme != "http" && scheme != "https" {
		return p, errors.New("SCHEME must be http or https")
	}
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return p, errors.New("PUBLIC_PORT must be between 1 and 65535")
		}
	}
	origin := func(host string) string {
		if port != "" {
			host = net.JoinHostPort(host, port)
		}
		return scheme + "://" + host
	}
	p.Origin, p.AuthOrigin = origin(domain), origin("auth."+domain)
	p.AuthHost = strings.TrimPrefix(p.AuthOrigin, scheme+"://")
	p.HomeOrigin = origin("home." + domain)
	p.HomeHost = strings.TrimPrefix(p.HomeOrigin, scheme+"://")
	if config == "" {
		return p, nil
	}
	f, err := os.Open(config)
	if err != nil {
		return p, fmt.Errorf("open apps config: %w", err)
	}
	defer f.Close()
	var cfg struct {
		Apps []app `json:"apps"`
	}
	decoder := json.NewDecoder(io.LimitReader(f, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return p, fmt.Errorf("decode apps config: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return p, errors.New("apps config must contain one JSON object")
	}
	if len(cfg.Apps) > 64 {
		return p, errors.New("apps config supports at most 64 apps")
	}
	for i, a := range cfg.Apps {
		if strings.TrimSpace(a.Name) == "" || (a.Subdomain == "") == (a.URL == "") {
			return p, fmt.Errorf("app %d needs a name and exactly one of subdomain or url", i+1)
		}
		if a.Subdomain != "" {
			if !label.MatchString(a.Subdomain) {
				return p, fmt.Errorf("app %d has an invalid subdomain", i+1)
			}
			a.URL = origin(a.Subdomain+"."+domain) + "/"
		}
		u, err := url.Parse(a.URL)
		if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
			return p, fmt.Errorf("app %d needs an absolute http(s) URL without credentials", i+1)
		}
		for tag, text := range a.Translations {
			parsed, err := language.Parse(tag)
			if err != nil || parsed == language.Und || parsed.String() != tag {
				return p, fmt.Errorf("app %d has an invalid or noncanonical translation language %q", i+1, tag)
			}
			if text.Name == "" && text.Description == "" ||
				text.Name != "" && strings.TrimSpace(text.Name) == "" ||
				text.Description != "" && strings.TrimSpace(text.Description) == "" {
				return p, fmt.Errorf("app %d has an empty translation for %q", i+1, tag)
			}
		}
		a.Host = u.Host
		if a.Icon == "" {
			a.Icon = "app"
		}
		if !label.MatchString(a.Icon) {
			return p, fmt.Errorf("app %d has an unknown icon", i+1)
		}
		if _, err := assets.ReadFile("assets/icons/" + a.Icon + ".svg"); err != nil {
			return p, fmt.Errorf("app %d has an unknown icon", i+1)
		}
		p.Apps = append(p.Apps, a)
	}
	return p, nil
}

func render(p page) ([]byte, error) {
	var b bytes.Buffer
	if err := pageTemplate.Execute(&b, p); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// Public pages are rendered at startup; Home pages use a request-local copy of
// the startup configuration. Only explicitly allowed embedded assets are served.
func newHandler(p page) (http.Handler, error) {
	return newIdentityHandler(p, nil)
}

// Dispatch by the original Host, without rewriting the URI bound to signed
// gateway identity. Probes must also work with a private IP as their Host.
func newHostHandler(p page, verifier *gatewayidentity.Verifier) (http.Handler, error) {
	public, err := newHandler(p)
	if err != nil {
		return nil, err
	}
	_, publicHost, _ := strings.Cut(p.Origin, "://")
	p.Home, p.Origin = true, p.HomeOrigin
	home, err := newIdentityHandler(p, verifier)
	if err != nil {
		return nil, err
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/healthz" || r.URL.Path == "/readyz":
			public.ServeHTTP(w, r)
		case strings.EqualFold(r.Host, publicHost):
			public.ServeHTTP(w, r)
		case strings.EqualFold(r.Host, p.HomeHost):
			home.ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	}), nil
}

func newIdentityHandler(p page, verifier *gatewayidentity.Verifier) (http.Handler, error) {
	if p.Home && verifier == nil {
		return nil, errors.New("Home requires ACCESS_GATEWAY_URL and signed gateway identity")
	}
	// Card languages join the fixed interface languages without changing a catalog.
	languages := locale.Supported()
	known := make(map[string]bool)
	for _, language := range languages {
		known[language.Tag()] = true
	}
	for _, app := range p.Apps {
		for tag := range app.Translations {
			if !known[tag] {
				known[tag] = true
				languages = append(languages, locale.Language(tag))
			}
		}
	}
	sort.Slice(languages[1:], func(i, j int) bool { return languages[i+1].Tag() < languages[j+1].Tag() })
	tags := make([]language.Tag, len(languages))
	for i, current := range languages {
		tags[i] = language.Make(current.Tag())
	}
	matcher := language.NewMatcher(tags)
	requestLanguage := func(r *http.Request) locale.Language {
		_, index := language.MatchStrings(matcher, strings.Join(r.Header.Values("Accept-Language"), ","))
		return languages[index]
	}
	publicHTML := make(map[locale.Language][]byte)
	if !p.Home {
		for _, language := range languages {
			data := p
			data.Language = language
			html, err := render(data)
			if err != nil {
				return nil, err
			}
			publicHTML[language] = html
		}
	}
	mux := http.NewServeMux()
	home := func(w http.ResponseWriter, r *http.Request) {
		language := requestLanguage(r)
		setLanguageHeaders(w, language)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if p.Home {
			data := p
			data.Language = language
			data.Username = r.Header.Get("X-Auth-Request-Name")
			data.IsAdmin = verifier.IsAdmin(r)
			data.AuthOrigin = strings.TrimSuffix(verifier.AccountURL(""), "/")
			account, _ := url.Parse(data.AuthOrigin)
			data.AuthHost = account.Host
			html, err := render(data)
			if err != nil {
				http.Error(w, language.T("Unable to render home"), http.StatusInternalServerError)
				return
			}
			// Personalized HTML must never produce a shared cache or conditional 304.
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead {
				_, _ = w.Write(html)
			}
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(publicHTML[language]))
	}
	mux.HandleFunc("GET /{$}", home)
	mux.HandleFunc("GET /index.html", home)
	for _, path := range []string{"/healthz", "/readyz"} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead {
				_, _ = io.WriteString(w, "ok\n")
			}
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		policy := "default-src 'none'; img-src 'self'; style-src 'self';"
		if p.Home {
			policy += " script-src 'self';"
		}
		w.Header().Set("Content-Security-Policy", policy+" base-uri 'none'; form-action 'none'")
		if r.URL.Path == "/landing.css" || strings.HasPrefix(r.URL.Path, "/assets/") {
			serveAsset(w, r)
			return
		}
		if p.Home {
			w.Header().Set("Cache-Control", "no-store")
			if r.URL.Path != "/healthz" && r.URL.Path != "/readyz" {
				if err := verifier.Verify(r, false); err != nil || r.Header.Get("X-Auth-Request-Name") == "" || r.Header.Get("X-Auth-Request-User") == "" {
					language := requestLanguage(r)
					setLanguageHeaders(w, language)
					http.Error(w, language.T("Verified gateway identity required"), http.StatusUnauthorized)
					return
				}
			}
		}
		mux.ServeHTTP(w, r)
	}), nil
}

func serveAsset(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if !fs.ValidPath(name) {
		http.NotFound(w, r)
		return
	}
	info, err := fs.Stat(assets, name)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	if r.Header.Get("Range") == "" && r.URL.RawQuery == "" && !r.URL.ForceQuery {
		w.Header().Set("Cache-Control", "public, max-age=60, s-maxage=300")
	}
	http.ServeFileFS(w, r, assets, name)
}

func setLanguageHeaders(w http.ResponseWriter, language locale.Language) {
	w.Header().Set("Content-Language", language.Tag())
	w.Header().Add("Vary", "Accept-Language")
}

func serve(ctx context.Context, server *http.Server) error {
	result := make(chan error, 1)
	go func() { result <- server.ListenAndServe() }()
	select {
	case err := <-result:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			return err
		}
		if err := <-result; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

func run() error {
	domain := flag.String("domain", env("DOMAIN", "razzie.cloud"), "public base hostname")
	scheme := flag.String("scheme", env("SCHEME", "https"), "public URL scheme")
	port := flag.String("public-port", env("PUBLIC_PORT", ""), "optional public URL port")
	config := flag.String("apps-config", env("APPS_CONFIG_FILE", ""), "optional JSON app list")
	mode := flag.String("mode", env("PAGE_MODE", "public"), "page mode: public, home or both (routes by hostname)")
	gatewayURL := flag.String("access-gateway-url", env("ACCESS_GATEWAY_URL", ""), "private gateway origin for signed identity discovery (required in home/both modes)")
	listenPort := flag.String("port", env("SERVICE_PORT", "8080"), "HTTP listen port")
	flag.Parse()
	if flag.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	portNumber, err := strconv.Atoi(*listenPort)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return errors.New("SERVICE_PORT must be between 1 and 65535")
	}
	p, err := loadPage(*domain, *scheme, *port, *config)
	if err != nil {
		return err
	}
	if *mode != "public" && *mode != "home" && *mode != "both" {
		return errors.New("PAGE_MODE must be public, home or both")
	}
	var verifier *gatewayidentity.Verifier
	if *mode != "public" {
		verifier, err = gatewayidentity.New(context.Background(), *gatewayURL, p.HomeOrigin)
		if err != nil {
			return err
		}
	}
	var handler http.Handler
	if *mode == "both" {
		handler, err = newHostHandler(p, verifier)
	} else {
		if *mode == "home" {
			p.Home, p.Origin = true, p.HomeOrigin
		}
		handler, err = newIdentityHandler(p, verifier)
	}
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr:              net.JoinHostPort("", strconv.Itoa(portNumber)),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	slog.Info("Server starting", "event", "server.starting", "address", server.Addr)
	return serve(ctx, server)
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck.Run())
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(strings.ToUpper(env("LOG_LEVEL", "INFO")))); err != nil {
		fmt.Fprintln(os.Stderr, "landing: invalid LOG_LEVEL")
		os.Exit(1)
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: level})))
	if err := run(); err != nil {
		slog.Error("Service failed", "event", "server.failed", "error", err)
		os.Exit(1)
	}
}

# Landing development

Independent Git submodule of Razzie Cloud. Keep page, server, assets and image
work here; deployment configuration belongs in infra and parent integration in
the parent repository. Preserve the cloud logo and vendored PicoCSS license.

The Go HTTP service embeds assets and renders public pages at startup before
listening on SERVICE_PORT (default 8080). PAGE_MODE=both serves the public apex
and personalized home.<DOMAIN> from one listener by original Host (including
configured PUBLIC_PORT), without URI rewriting. Reject other hosts except for
private health probes. PAGE_MODE=public (default) and home retain standalone use.
Home HTML requires signed gateway identity with startup key discovery through
ACCESS_GATEWAY_URL in both home and combined modes. Keep internal/gatewayidentity
and its tests synchronized with Files/Notes. Never cache personal HTML or accept
unsigned name/role headers. Both hosts serve the bundled GET/HEAD `/landing.css`
and `/assets/*` files without identity lookup.
Sign in is built into public mode and targets `home.<DOMAIN>`, reusing gateway
forward-auth for existing sessions and sign-in. Home links to gateway
device/session controls.
Optional apps come from JSON in both modes.
Browser requests use `Accept-Language` with English fallback. Public pages are
pre-rendered for every supported language. Home translates per request. Keep
the fixed interface catalog in `internal/locale/` and its keys in English.
Configurable app names/descriptions and their `translations` belong only in the
app config. Never add configured content to a bundled catalog or match it by text.
New config language keys automatically join negotiation and pre-rendering; fixed
interface copy falls back to English when that language has no UI catalog.
Home's local `assets/navigation.js` restarts the gateway-style outline cue on
individual app tiles for app anchors, including repeated clicks; preserve native
hash navigation and reduced-motion support. Home permits self-hosted scripts in
both CSP policies; the public page loads no scripts.
Keep HTML template escaping, HTTP(S)-only links, validated hostname/port settings
and preset icon names. Configuration and source must never be exposed over HTTP.

Preserve GET/HEAD health endpoints, public-file routing without directory
listings, server timeouts, graceful shutdown and unprivileged container execution.

Run gofmt, go build ./..., go vet ./..., go test -race ./... and a Docker build
when available. Do not push or deploy without task authorization. Report checks and environment limitations.

## Localization

Every UI change must include English source messages and Hungarian catalog entries,
including accessible labels, browser copy and errors. Configured card translations
must be provided beside their definitions in the app config. Keep machine
identifiers and user content literal. Catalog files are BCP 47 tags; adding a catalog
registers its language automatically. Keep all catalogs' source keys and placeholders
in sync. Run the module tests (including translation coverage) and the parent's
`make test-localization`; inspect both languages/themes at mobile/tablet/desktop.

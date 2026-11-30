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
pre-rendered for both supported languages. Home translates per request. Keep
the standalone catalog in `internal/locale/` and its keys in English.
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

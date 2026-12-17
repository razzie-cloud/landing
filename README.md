# Razzie Cloud landing

Independent source for `ghcr.io/razzie-cloud/landing`, included as the parent
checkout's `landing/` Git submodule. A standalone Go HTTP server embeds the page,
styles and assets in its binary. Public mode renders once at startup. Home mode
renders a personal welcome for each verified signed-in user. No database is
needed. Home uses a small local navigation script; the public page needs no
JavaScript.
The design follows the browser's light/dark preference.
The public hero retains the original project label, gold headline underline and
logo illustration with rings and accent squares, alongside one short description.
Home keeps its compact welcome and application launcher.
Its footer repeats the localized project label in sentence case with the gold
square beside the GitHub link, wrapping on narrow screens.

## Configuration

| Environment | Flag | Default |
| --- | --- | --- |
| `DOMAIN` | `--domain` | `razzie.cloud` |
| `SCHEME` | `--scheme` | `https` |
| `PUBLIC_PORT` | `--public-port` | no explicit port |
| `APPS_CONFIG_FILE` | `--apps-config` | no extra apps |
| `SERVICE_PORT` | `--port` | `8080` |
| `PAGE_MODE` | `--mode` | `public` (`home` for Home only, `both` for hostname routing) |
| `ACCESS_GATEWAY_URL` | `--access-gateway-url` | required in `home` and `both` modes; private gateway origin |
| `LOG_LEVEL` | — | `INFO` |

`DOMAIN` is a hostname without a scheme, port or path. It drives the canonical
URL, Open Graph metadata and built-in Sign in links at `home.<DOMAIN>`.
In public mode, Sign in appears once as a header button. It opens Home through the gateway's existing forward-auth flow: a live Home session
opens it immediately, a live gateway session completes SSO without another
passkey prompt, and signed-out visitors sign in before returning Home. Home mode
serves `home.<DOMAIN>`, welcomes the user by name, and links the username directly
to the gateway account page for device and session management. Both modes use the same application grid.
Logs (`subdomain: "logs"`) and Metrics (`subdomain: "metrics"`) appear separately
under Administration only for verified signed-in administrators. Their gateway
admin authorization remains required.
With `PAGE_MODE=both`, one listener serves the public page for `DOMAIN` and Home
for `home.<DOMAIN>`, matching the original request Host and configured public
port. Other hosts return 404, except for private health probes. Forwarded-host
headers never select a page. The default `public` and standalone `home` modes
remain available.
Home retains native `#destinations` navigation and its brief gold card outline
cue, including repeated anchor activation. Reduced-motion preferences disable
the fade. Cards also have a gold outline on hover and keyboard focus.
Flags override environment variables. `SERVICE_PORT` controls the HTTP listener;
`PUBLIC_PORT` only controls generated public URLs. TLS belongs to the ingress
proxy. `LOG_LEVEL` accepts DEBUG, INFO, WARN or ERROR; logs are JSON on stderr.
Restart after changing settings or config; no image rebuild is needed.

Copy [apps.example.json](apps.example.json) to your own config to list Files,
Notes, Chess, Sudoku, Dev Tools and administrator-only Metrics. Each app needs
`name`, exactly one of `subdomain` or absolute HTTP(S) `url`, and optionally `description` and `icon`. Subdomains use the configured
domain, scheme and public port. External URLs keep their own scheme and port.
Applications appear as cards in config order, with up to four columns on wide
screens, two on medium screens and one on narrow screens. The header has no app
links. Logs and Metrics are omitted entirely from public and regular-user pages.
All config text is HTML-escaped. Invalid config, URLs and icon names fail startup.

Bundled icons: `app` (default), `files`, `notes`, `chess` (knight),
`sudoku` (number grid), `gomoku` (black and white stones), `collections` (stacked records),
`planner` (board with colored cards), `calendar`, `photos`,
`music`, `video`, `code`, `logs` (color-coded log entries), `chat`, `globe`, `chart`, `watchtower` (signal tower), `settings`, `shield`.
See [assets/icons](assets/icons) to preview the SVGs. App definitions cannot
inject SVG or load remote icons. The cloud logo is the unchanged brand master;
the vendored PicoCSS license remains alongside its asset.

```sh
docker build -t landing:local .
docker run --rm -p 127.0.0.1:8766:8080 \
  -e DOMAIN=example.com -e APPS_CONFIG_FILE=/etc/landing/apps.json \
  --mount type=bind,src="$PWD/apps.example.json",dst=/etc/landing/apps.json,readonly \
  landing:local
```

The parent Compose stack uses `DOMAIN=localhost`, `SCHEME=http` and its shared
`LOCAL_PORT`. Swarm uses its `DOMAIN` and a Docker config containing Files/Notes.
Deployment files belong to the separate infra repository.

## Localization

Pages follow the browser's `Accept-Language`, with English fallback. Every
`internal/locale/<BCP-47-tag>.json` catalog is automatically registered, including
public-page pre-rendering. Add a complete catalog to support another language;
there is no separate list of language branches to edit. `go test` checks catalog
coverage, discovery and fallback.

Configured card names/descriptions are owned by the app config. The English
`name` and `description` are the fallback; `translations` maps BCP 47 language
tags to that card's translated fields. For example:

```json
{
  "apps": [{
    "name": "My app",
    "description": "My description.",
    "subdomain": "my-app",
    "translations": {
      "hu": {"name": "Saját alkalmazás", "description": "Saját leírás."}
    }
  }]
}
```

Add a card or another translation such as `de` entirely in this config. Configured
languages automatically join browser negotiation and public-page pre-rendering.
The fixed interface uses its English fallback until a matching UI catalog exists.
Missing translated fields fall back to that card's English fields. Cards never
look up names or descriptions in a bundled catalog, even if a name happens to
match an interface label. Invalid language tags and empty translations fail startup.
All text is HTML-escaped. Existing English-only configs continue to work.
The parent `make test-localization` checks complete translations in the example
and deployment configs independently of interface message keys.

## Authenticated home

Run one instance with `PAGE_MODE=both` and
`ACCESS_GATEWAY_URL=http://access-gateway:8080`. Route the apex and Home hostname
to its private port 8080, preserving Host and the request URI. Keep the apex
public; protect every Home path, including assets and `/_auth/callback`, with
the gateway's `/forward_auth` flow.
Strip incoming identity headers, then copy `X-Auth-Request-User`,
`X-Auth-Request-Name` and `X-Auth-Request-Token` from the gateway. Home refuses
unsigned identity; it has no legacy proxy fallback. Health probes stay available
on the private container port.

Keys are fetched at startup and refreshed using the same independent verifier
and protocol tests as Files/Notes (`internal/gatewayidentity`). Verify issuer,
Home audience, method/URI, UUID/name and expiry; show the Administrator badge
only for the signed role. Keep these copies synchronized. Account links use the
verified public issuer. Personalized responses are `no-store` and excluded from
search indexing. Keep Home behind the proxy even during gateway outages.

Configure gateway `HOME_ORIGIN=https://home.<DOMAIN>` and include Home in
`FORWARD_AUTH_ORIGINS`. Direct passkey, bootstrap, invitation and one-time-link
sign-ins go Home. An app's pending SSO handoff retains its requested destination.
The gateway account page remains accessible for device/session management.
The parent Compose and Swarm stacks use this combined service with one app config
and point authenticated services' cloud-logo links to Home. Compose waits for
gateway readiness; Swarm restarts the service if startup key discovery fails.
Both pages share startup and restart availability. Publish a landing image
supporting `PAGE_MODE=both` and configure Home DNS before deploying. When upgrading
from two services, explicitly remove the obsolete Home container/service after
rollout; Swarm does not prune services removed from the stack file automatically.

## Local preview and checks

```sh
go build ./...
go vet ./...
go test -race ./...
go run . --port 8766 --apps-config apps.example.json
```

Use `--domain localhost --scheme http --public-port 8080` for local app links.
Open <http://localhost:8766/> to preview. The page, `/landing.css` and `/assets/*`
accept GET/HEAD requests. Other paths and directory listings return 404; source
and config files are never served. GET/HEAD `/healthz` and `/readyz` return 200
after startup succeeds. Invalid config prevents the server from listening.
SIGINT/SIGTERM drain active HTTP requests with a ten-second shutdown deadline.
The container runs as an unprivileged user and needs no writable web directory.

## Releases

Tag pushes publish a container to GHCR via GitHub Actions. Publish a new image
before selecting its `LANDING_IMAGE_TAG` in infra. The extracted release tags
preserve the historical Files-only page and the later addition of Notes.
Current screenshots under `previews/` cover the public landing page and signed-in
Home at desktop and mobile sizes in both themes, using the deployment app list.

The 4 December 2026 redesign passed build, vet, the full race suite and a local
Docker image build. An isolated Chromium fixture rendered production responses
with signed identities for public, regular-user and administrator views in
English/Hungarian, light/dark themes and 320/390/768/1280/1440/1920px widths
(72 layouts). Checks covered responsive columns, loaded assets, CSP, account
link keyboard focus, gold card focus, repeated
anchor cues and reduced motion. Additional checks covered long usernames,
long application labels and empty grids. Eight previews were refreshed and
representative screenshots inspected. Live gateway SSO and other browser
engines were not exercised; nothing was published or deployed.

The Planner icon follow-up added a dedicated three-column board SVG with colored
card tops and selected its `planner` preset in the deployment app list. Build,
vet and all 77 race-suite checks passed. An isolated Chromium fixture using the
deployment list passed public and signed-in Home in light/dark at
320/390/768/1440px (16 layouts), with loaded icons, production CSP and no overflow.
Eight previews were refreshed and representative desktop/mobile views inspected.

The 10 December 2026 localization follow-up passed build, vet, race tests and a
local image build. All production app cards, including Planner, translate without
subdomain restrictions. Custom card translations preserve HTML escaping and
English fallback. Chromium passed public, regular Home and admin Home in English
and Hungarian, both themes, at 320/390/768/1440 pixels (48 layouts), including
loaded assets, CSP, card bounds, equal row heights and keyboard focus.
Representative Hungarian desktop/mobile screenshots were inspected. Live SSO
and other browser engines were not exercised; nothing was published or deployed.

The configurable-item correction on 10 December 2026 moved all card names and
descriptions out of the bundled interface catalog and into the example/deployment
configs. New-language config coverage checks weighted/regional negotiation,
public GET/HEAD pre-rendering, signed Home, escaping and per-field English fallback.
An interface-label-like card name also stays literal unless its config translates it.
Build/vet/race tests, the local image build and all 48 English/Hungarian browser
layouts passed; representative screenshots were inspected. The parent checks now
require config translations rather than recognizing predefined app descriptions.

The 12 December 2026 Home footer addition passed build, vet, all 87 race-suite
tests, parent localization checks and a local image build. Chromium checked
public, regular, administrator and empty-grid Home fixtures in English/Hungarian
and both themes at 320/390/768/1440 pixels (64 layouts). Project labels use sentence
case. Footer edges, square/text centerlines, wrapping, viewport placement and
overflow passed. Representative screenshots were inspected and eight public/Home
previews refreshed. Home fixtures used signed production responses; live gateway
SSO was not exercised.

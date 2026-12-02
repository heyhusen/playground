# AGENTS.md

Instructions for AI agents and human contributors working in this repository.

## 1. Purpose

This repository is a **playground**: a safe place to try new things that happen in
software development, and simultaneously a **showcase** that presents one product
implemented across every major client platform.

The same domain (users, files, messages, idempotency, …) is implemented repeatedly
with different technologies so techniques can be compared side by side:

- **API / back-end** — multiple frameworks against one shared domain.
- **Web** — front-end client.
- **Mobile** — native mobile client.
- **Desktop** — native desktop client.

Experimentation is encouraged. The constraints in §2 are not.

## 2. Non-negotiable constraints

1. **OpenTelemetry-first language choices.** Prefer languages/runtimes/frameworks
   with an official (first-party) OpenTelemetry SDK or official instrumentation.
   Where a target has no official SDK (notably Dart/Flutter), do **not** drop
   observability: export OTLP directly (HTTP/protobuf or gRPC to Alloy) or bridge
   to a native SDK while following OTel semantic conventions. Every client and
   server must emit traces, metrics, and logs — no signal is optional.
2. **All telemetry lands in Grafana via the LGTM stack.** Loki (logs), Tempo
   (traces), Prometheus (metrics; Mimir-compatible), Grafana (visualization), with
   Grafana Alloy as the single OTLP collector/router. Never introduce a telemetry
   backend that Grafana cannot read.
3. **Authentication and user management come from Ory.** Kratos (identity,
   self-service flows), Oathkeeper (identity-aware proxy / JWT), and the Ory
   self-service UI are the only source of truth for users and sessions. Do not
   build a bespoke auth system or duplicate user storage.
4. **One contract, many implementations.** The API surface is defined in
   `openapi.yaml`. All implementations (Go, Node, and future clients) must stay
   conformant; update the spec first, then the implementations.
5. **Clean architecture in every stack.** Back-end, web, mobile, and desktop all
   follow the inward-pointing layering in §4. Framework, UI toolkit, and driver
   code must never leak into the domain or use-case layers.

## 3. Repository structure

```
playground/
├── AGENTS.md                 # this file
├── README.md
├── openapi.yaml              # single source of truth for the HTTP API contract
├── mise.toml                 # pinned toolchain (go, node, pnpm, linters, LSPs)
├── .editorconfig
├── .github/
│   ├── dependabot.yml
│   └── workflows/            # go.yml, node.yml, …
├── config/                   # all third-party service configuration
│   ├── alloy/config.alloy    # OTLP receiver + routing to Loki/Tempo/Prometheus
│   ├── grafana/provisioning/datasources/default.yaml
│   ├── kratos/email-password/  # identity schema + Kratos config + hooks
│   ├── oathkeeper/             # access rules + id_token.jwks.json
│   ├── loki/loki.yml
│   ├── tempo/tempo.yml
│   ├── prometheus/prometheus.yml
│   └── mailhog/auth/
├── k8s/services.yml
├── api/                      # back-end implementations (§4.1)
│   ├── go/                   # Go 1.27 — Chi, Echo, Fiber; clean architecture
│   └── node/                 # Node 26 + TypeScript — Express, Fastify, Hono
├── web/                      # (planned) front-end; e.g. Svelte/SvelteKit
├── mobile/                   # (planned) mobile client; e.g. Flutter
└── desktop/                  # (planned) desktop client; e.g. GTK4
```

### Planned client folders

Create these when work on that client begins, and keep each one self-contained:

```
web/                          # Svelte (or another OTel-capable web stack)
├── src/
│   ├── lib/api/             # generated/typed OpenAPI client
│   ├── lib/auth/            # Ory Kratos browser flows
│   ├── lib/telemetry/       # OTel Web SDK → OTLP/HTTP to Alloy
│   └── routes/
└── package.json

mobile/                       # Flutter (Dart)
├── lib/
│   ├── api/                 # OpenAPI client
│   ├── auth/                # Ory Kratos flows
│   ├── telemetry/           # OTLP export to Alloy (no official Dart SDK)
│   └── features/
└── pubspec.yaml

desktop/                      # GTK4 (C/C++ or Rust binding)
├── src/
│   ├── api/
│   ├── auth/                # Ory device/browser flow
│   ├── telemetry/           # OTel C++/Rust SDK → OTLP to Alloy
│   └── ui/                  # GTK4 templates / UI files
└── meson.build or Cargo.toml
```

Never add a platform folder at the repo root other than `api/`, `web/`, `mobile/`,
`desktop/`, `config/`, `k8s/`, or `.github/` without discussing it first.

## 4. Clean architecture (all stacks)

The same layering is mandatory for **every** stack: back-end (Go, Node), web,
mobile, and desktop. Adapt the names to the ecosystem, but keep the dependency
direction pointing **inward** — the inner layers know nothing about the outer:

```
domain / entities         business rules, entities, value objects, domain errors
use cases / application   orchestration; depends only on ports defined in the domain
ports / interfaces        repository, API client, auth, telemetry, storage abstractions
adapters / infrastructure DB, cache, S3, Ory, OTel, HTTP clients, device/storage APIs
frameworks / UI           routes/controllers, Svelte components, Flutter widgets, GTK4 views
```

Rules for every stack:

- Domain and use-case layers never import framework, UI toolkit, or SDK types.
- External systems (API, Ory, databases, S3, telemetry) are reached only through
  ports/interfaces defined in the inner layers and implemented by adapters.
- Presentation/UI code renders state and dispatches use cases; it contains no
  business rules. Keep validation that is business-related in the inner layers.
- Test inner layers directly with mocked adapters; keep framework/UI tests thin.
- Adding a new framework or client must not require changing domain code.

The back-end implementations add a `presentation/` layer on top (controllers,
request/response schemas, exception mapping) as shown below.

### 4.1 Go (`api/go`)

```
cmd/                       server, server-echo, server-fiber, migrate entrypoints
internal/
├── config/
├── domain/                entity/, repository/, usecase/, error.go, idempotency/
├── id/
├── infrastructure/
│   ├── cache/             Redis + idempotency store
│   ├── dal/               data access
│   ├── database/          pgx connection
│   ├── jet/               generated Jet queries
│   ├── migration/         goose migrations (*.sql)
│   ├── server/            chi/, echo/, fiber/, shared/
│   └── storage/           MinIO S3 client
└── message/
```

- One `cmd` entrypoint per framework; shared handlers/logic stay in `internal`.
- Framework-specific code (Echo context, Fiber context, chi router) stops at
  `infrastructure/server/<framework>`. Handlers delegate to domain use cases.
- Shared server concerns (JSON:API responses, OpenAPI, idempotency fingerprint)
  live in `infrastructure/server/shared`.
- Use `Makefile` for common tasks; run linters (`golangci-lint`) and `go test ./...`.

### 4.2 Node (`api/node`)

```
src/
├── domain/                entities, interfaces, use cases (CQRS commands/ queries split)
├── infrastructure/        config, dal (Drizzle schemas/migrations/seeds),
│                          ports, services, server/{express,fastify,hono},
│                          telemetry bootstrap
└── presentation/          controllers, interfaces, exceptions
__tests__/                 cross-cutting tests; setup.ts / teardown.ts
```

- Each framework under `src/infrastructure/server/<framework>` has its own
  `app.ts`, `index.ts`, `routes/`, `middlewares/`, `handlers/`, `base/`, and
  `telemetry.js`. Keep the three variants behaviorally identical.
- `telemetry.js` is loaded with `node --import` **before** the app entrypoint;
  preserve this pattern when adding frameworks.
- Use `pnpm` scripts: `dev:*`, `start:*`, `build`, `typecheck`, `lint`, `fmt`,
  `test`. Colocated `*.spec.ts` files are expected for use cases and controllers.
- Database access goes through Drizzle; migrations are generated with
  `db:generate` and applied with `db:migrate`.

### 4.3 Web (`web/`)

Follow the folder layout in §3: `domain/` (entities, use cases, ports),
`application/` (or `lib/use-cases/`), `adapters/` (generated OpenAPI client, Ory
browser flow client, OTel browser SDK), and `routes/` + components as the outer
framework layer. Components call use cases through ports; they never build API
URLs or business rules inline.

### 4.4 Mobile (`mobile/`)

Same order: `domain/` → `use cases/` → `ports/` → `adapters/` (API client, Ory
flows, OTLP exporter, platform storage) → `features/` UI (Flutter widgets).
Widgets stay declarative; state management invokes use cases only.

### 4.5 Desktop (`desktop/`)

Same order: `domain/` → `use cases/` → `ports/` → `adapters/` (API client, Ory
flows, OTel SDK, filesystem) → `ui/` (GTK4 views/templates). Signal handlers
delegate to use cases; GTK/C/Rust types do not appear in inner layers.

## 5. Observability (OTel + LGTM)

This is the backbone of the project — treat it as a first-class feature, not an
afterthought.

- **Collector:** Grafana Alloy at `localhost:4317` (gRPC OTLP) and
  `localhost:4318` (HTTP OTLP). Config: `config/alloy/config.alloy`.
- **Backends:** Loki (`:3100`, logs), Tempo (`:3200`, traces; `:4327` OTLP),
  Prometheus (`:9090`, metrics via OTLP receiver + remote write),
  Grafana (`:3030`, anonymous admin in this playground).
- Every service/client sets `service.name`, `service.version`, and
  `deployment.environment` resource attributes. Use consistent names such as
  `playground-api-go`, `playground-api-node-express`, `playground-web`,
  `playground-mobile`, `playground-desktop`.
- Instrument: HTTP server/client spans, DB queries (pgx / `pg`), cache (Redis),
  S3 calls, auth calls to Ory, plus a small set of meaningful business metrics.
- Logs are structured (JSON) and correlated with `trace_id`/`span_id`; use the
  OTel logs SDK/bridge where available (e.g. pino instrumentation for Node).
- Use official semantic conventions for span names and attributes; do not invent
  ad-hoc attribute names when a semantic convention exists.
- When adding a new framework, platform, or service, wire it into Alloy and add
  a Grafana datasource/dashboard entry in the same change. Verify traces and logs
  appear in Grafana before calling the work done.
- Never hardcode collector endpoints in code — use env/config with the Alloy
  default above as the local fallback.

## 6. Authentication & identity (Ory)

- Kratos config: `config/kratos/email-password/`. Identity schema is there too.
- Oathkeeper config: `config/oathkeeper/` (`access-rules.yml`, JWKS). It is the identity-aware proxy in front of protected
  routes.
- Public entrypoint: `http://127.0.0.1:4455/.ory/kratos/public/`. Self-service UI
  on `:4435`; admin API `:4434`; mailslurper (dev email) `:4436`/`:4437`.
- Clients must use Ory browser/SPA flows (login, registration, recovery,
  verification, logout) and validate/forward Oathkeeper-issued JWTs to the API.
- Do not create local password storage or hand-rolled sessions. The only local
  user records are projections of Ory identities (keyed by Ory identity ID).
- Protect the API via Oathkeeper rules; keep rule changes in version control.

## 7. Platform guidelines

- **Web (`web/`):** Svelte/SvelteKit is the reference choice (OTel Web SDK has
  first-class browser support). Generate a typed client from `openapi.yaml`.
  Export browser traces/metrics/logs to Alloy over OTLP/HTTP.
- **Mobile (`mobile/`):** Flutter is the reference choice. Dart has no official
  OTel SDK, so implement OTLP export (or bridge to a native official SDK) and
  follow OTel semantic conventions. Auth via Ory flows using the system browser.
- **Desktop (`desktop/`):** GTK4 is the reference choice (C/C++ OTel SDK or an
  official-language binding such as Rust). Use Ory browser/device flows for auth.
- Apply §4 clean layers to every client: components/widgets/views only render
  state and dispatch use cases; API, Ory, and telemetry clients live in adapters.
- Keep API integration typed and generated where possible; never duplicate
  business rules in clients — call the API.
- All clients must propagate `traceparent` (W3C trace context) on outbound API
  requests so user actions can be traced end-to-end into the back-end and Grafana.

## 8. Data & infrastructure

- Postgres (`:5432`) is the app database; separate Postgres for Kratos (`:5431`).
- Redis (`:6380`) for cache/idempotency.
- MinIO (`:9000`, console `:8900`) for S3-compatible object storage; buckets
  `local`, `loki`, `tempo` are created by `minio-client`.
- Schema changes require migrations (Goose for Go, Drizzle for Node) checked into
  the repository. Never mutate prod-like schemas manually.
- Keep all service configuration under `config/`. Secrets belong in `.env`
  files (gitignored); commit only `.env.example` templates.

## 9. Prerequisites and platform bootstrap

### Required tools

- **mise** — installs and pins the toolchain declared in `mise.toml` (Go 1.27,
  Node 26, pnpm 12, golangci-lint, gopls, air, language servers, opencode).
  Run `mise install` once and prefer `mise exec`/`mise run` over global tools.
- **Podman** — must support `podman kube play` and have a running machine/VM
  (on macOS/Windows: `podman machine start`). All infrastructure images are
  pulled from public OCI registries.
- **git** and a POSIX shell; `curl` is useful for health checks.
- Per-platform SDKs when working on those stacks: Flutter SDK for `mobile/`;
  GTK4 development headers plus a Rust or C/C++ toolchain for `desktop/`;
  Node/pnpm (from mise) for `web/`.

### Mandatory pre-flight for every task

Before running this project — including when an agent implements a feature or
fixes a bug — check the platform first. Run commands **from the repository
root**, because the manifest uses relative hostPath mounts:

```bash
podman pod exists playground && \
  podman ps -a --filter pod=playground --format '{{.Names}} {{.Status}}'
```

If the `playground` pod does not exist, or any container is not `Up`, create or
recreate the whole platform:

```bash
podman kube play --replace ./k8s/services.yml
```

If all services are already running, **skip this step** — `--replace` recreates
the pod and drops transient state. After bootstrapping, verify the key endpoints
are reachable: Grafana `:3030`, Prometheus `:9090`, Loki `:3100`, Tempo `:3200`,
Alloy `:4317`, Ory public proxy `:4455`. Do not start coding or testing until
they are ready.

Stop/remove the platform with `podman kube play --down ./k8s/services.yml`.

## 10. Development workflow

Toolchain is pinned in `mise.toml` (Go 1.27, Node 26, pnpm 12, linters, LSPs).
Run `mise install` first, and prefer `mise run`/`mise exec` over global tools.

```bash
mise install                       # install pinned toolchain

# Go API
cd api/go
make help                          # see available targets (if defined)
go test ./...
golangci-lint run

# Node API
cd api/node
pnpm install
pnpm dev                           # Express (or dev:fastify / dev:hono)
pnpm test
pnpm typecheck && pnpm lint && pnpm fmt:check
pnpm build && pnpm start
```

Ports quick reference: Grafana `3030`, Prometheus `9090`, Loki `3100`,
Tempo `3200`, Alloy `4317/4318/12345`, Ory public `4455`, Kratos admin `4434`,
self-service UI `4435`, Postgres `5432`, Kratos Postgres `5431`, Redis `6380`,
MinIO `9000`, MinIO console `8900`.

## 11. Definition of done (agent checklist)

Before reporting a task complete:

- [ ] Platform checked first via `podman pod exists playground` / `podman ps`,
      and `podman kube play --replace ./k8s/services.yml` run when needed (skipped
      only when all services were already running).
- [ ] Clean architecture layers respected in every affected stack (§4).
- [ ] `openapi.yaml` updated when the API contract changed.
- [ ] All affected framework variants updated and behaviorally consistent.
- [ ] Unit/integration tests added or updated; test suites pass.
- [ ] Type checks, linters, and formatters pass.
- [ ] Traces, metrics, and logs are emitted and visible in Grafana (LGTM).
- [ ] Auth changes go through Ory (Kratos/Oathkeeper), not custom code.
- [ ] No secrets or generated build artifacts (`node_modules`, `dist`, `coverage`)
      staged.
- [ ] README/AGENTS.md/docs updated when structure or conventions change.

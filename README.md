
# templates

- JWT authentification (with refresh token).

## Observability (LGTM)

Every API runtime — Node (Express, Fastify, Hono) and Go (Chi, Echo, Fiber) —
boots the OpenTelemetry SDK before the app starts and exports traces, metrics,
and logs over OTLP/gRPC to Grafana Alloy at `http://localhost:4317`. Alloy routes
them to Tempo (traces), Prometheus (metrics), and Loki (logs). The provisioned
**Playground — LGTM** dashboard in Grafana (`:3030`) shows all three signals.

Configure the exporters via environment variables (see `api/node/.env.example`
and `api/go/.env.example`):

- `OTEL_EXPORTER_OTLP_ENDPOINT` — defaults to `http://localhost:4317`
- `DEPLOYMENT_ENVIRONMENT` — defaults to `development`
- `SERVICE_VERSION` — optional, defaults to `0.1.0`

Incoming W3C `traceparent` headers are extracted and propagated to downstream
database, cache, and object-storage calls, and log records carry `trace_id` and
`span_id` so Loki logs line up with Tempo traces.

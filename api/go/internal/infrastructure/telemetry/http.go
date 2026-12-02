package telemetry

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const instrumentationName = "github.com/heyhusen/playground/api/go/telemetry"

type httpInstruments struct {
	tracer   trace.Tracer
	counter  metric.Int64Counter
	duration metric.Float64Histogram
}

// Instruments resolves the tracer and HTTP instruments lazily. Global OTel
// providers are registered by Setup at start-up; a proxy created earlier
// delegates to them once available. Meters cache instruments by name, so this
// is safe to call for every request.
func Instruments() httpInstruments {
	meter := otel.Meter(instrumentationName)

	counter, err := meter.Int64Counter("http.server.request.count",
		metric.WithDescription("Number of handled HTTP requests."),
	)
	if err != nil {
		counter = nil
	}

	duration, err := meter.Float64Histogram("http.server.request.duration",
		metric.WithDescription("Duration of handled HTTP requests."),
		metric.WithUnit("s"),
	)
	if err != nil {
		duration = nil
	}

	return httpInstruments{
		tracer:   otel.Tracer(instrumentationName),
		counter:  counter,
		duration: duration,
	}
}

// RequestTelemetry tracks one inbound HTTP request from span creation to the
// point where the response status is known.
type RequestTelemetry struct {
	Ctx     context.Context
	Span    trace.Span
	Started time.Time
	Attrs   []attribute.KeyValue
}

// StartRequest extracts W3C trace context from the incoming headers and starts
// a server span. The returned context must be used for the request so that
// downstream DB, cache, and S3 spans become children of this span.
func StartRequest(
	ctx context.Context,
	method, path string,
	headers http.Header,
) (context.Context, *RequestTelemetry) {
	ctx = otel.GetTextMapPropagator().Extract(ctx, propagation.HeaderCarrier(headers))

	attrs := []attribute.KeyValue{
		attribute.String("http.request.method", method),
		attribute.String("url.path", path),
	}

	ctx, span := Instruments().tracer.Start( //nolint:spancheck // the span is ended by RequestTelemetry.End
		ctx,
		method+" "+path,
		trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(attrs...),
	)

	return ctx, &RequestTelemetry{ //nolint:spancheck // ownership moves to RequestTelemetry.End
		Ctx:     ctx,
		Span:    span,
		Started: time.Now(),
		Attrs:   attrs,
	}
}

// SetRouteName replaces the low-cardinality route pattern once the framework
// has matched the request, e.g. "GET /users/{id}" instead of "/users/42".
func (t *RequestTelemetry) SetRouteName(method, pattern string) {
	if pattern == "" {
		return
	}

	t.Span.SetName(method + " " + pattern)

	for index := range t.Attrs {
		if t.Attrs[index].Key == "url.path" {
			t.Attrs[index] = attribute.String("url.path", pattern)
		}
	}
}

// Elapsed returns the request duration in seconds.
func (t *RequestTelemetry) Elapsed() float64 {
	return time.Since(t.Started).Seconds()
}

// LogRequest emits one structured access log through the OTel logs bridge.
// Passing the request context makes the record carry trace_id and span_id, so
// Loki logs line up with the matching Tempo trace.
func LogRequest(ctx context.Context, method, path string, statusCode int, elapsed float64, err error) {
	attrs := []slog.Attr{
		slog.String("http.request.method", method),
		slog.String("url.path", path),
		slog.Int("http.response.status_code", statusCode),
		slog.Float64("http.server.request.duration", elapsed),
	}

	level := slog.LevelInfo
	if err != nil || statusCode >= http.StatusInternalServerError {
		level = slog.LevelError
	}

	logger := otelslog.NewLogger("playground-http")
	logger.LogAttrs(ctx, level, "HTTP request", attrs...)
}

// End closes the server span and records the HTTP counter and duration
// histogram. Both are exported to Alloy and routed to Prometheus.
func (t *RequestTelemetry) End(statusCode int, err error) {
	attrs := make([]attribute.KeyValue, 0, len(t.Attrs)+1)
	attrs = append(attrs, t.Attrs...)
	attrs = append(attrs, attribute.Int("http.response.status_code", statusCode))
	seconds := time.Since(t.Started).Seconds()

	if err != nil {
		t.Span.RecordError(err)
	}

	if err != nil || statusCode >= http.StatusInternalServerError {
		t.Span.SetStatus(codes.Error, "")
	}

	t.Span.SetAttributes(attrs...)
	t.Span.End()

	instr := Instruments()
	if instr.counter != nil {
		instr.counter.Add(context.Background(), 1, metric.WithAttributes(attrs...))
	}
	if instr.duration != nil {
		instr.duration.Record(context.Background(), seconds, metric.WithAttributes(attrs...))
	}
}

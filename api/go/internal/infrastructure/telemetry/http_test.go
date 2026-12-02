package telemetry_test

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/heyhusen/playground/api/go/internal/infrastructure/telemetry"
)

func withRecorder(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()

	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))

	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	t.Cleanup(func() {
		_ = provider.Shutdown(context.Background())
	})

	return recorder
}

//nolint:paralleltest // replaces global OTel providers
func TestStartRequestExtractsIncomingTraceContext(t *testing.T) {
	recorder := withRecorder(t)

	headers := http.Header{}
	headers.Set("Traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")

	ctx, request := telemetry.StartRequest(context.Background(), "POST", "/users", headers)
	span := trace.SpanFromContext(ctx)

	if got := span.SpanContext().TraceID().String(); got != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("trace id = %s, want propagated id", got)
	}
	if got := span.SpanContext().SpanID().String(); got == "00f067aa0ba902b7" {
		t.Fatal("server span reused the remote parent span id")
	}

	request.SetRouteName("POST", "/users/{id}")
	request.End(http.StatusCreated, nil)

	ended := recorder.Ended()
	if len(ended) != 1 {
		t.Fatalf("ended spans = %d, want 1", len(ended))
	}
	if got := ended[0].Name(); got != "POST /users/{id}" {
		t.Fatalf("span name = %q, want route pattern", got)
	}
	if got := ended[0].Parent().SpanID().String(); got != "00f067aa0ba902b7" {
		t.Fatalf("parent span id = %s, want propagated parent", got)
	}

	attributes := attribute.NewSet(ended[0].Attributes()...)
	if got, ok := attributes.Value(attribute.Key("url.path")); !ok || got.AsString() != "/users/{id}" {
		t.Fatalf("url.path = %v, want low-cardinality route", got)
	}
	if got, ok := attributes.Value(
		attribute.Key("http.response.status_code"),
	); !ok ||
		got.AsInt64() != http.StatusCreated {
		t.Fatalf("status code attribute = %v, want 201", got)
	}
}

//nolint:paralleltest // replaces global OTel providers
func TestRequestEndMarksServerErrors(t *testing.T) {
	recorder := withRecorder(t)

	_, request := telemetry.StartRequest(context.Background(), "GET", "/users", nil)
	request.End(http.StatusInternalServerError, errors.New("boom"))

	ended := recorder.Ended()
	if len(ended) != 1 {
		t.Fatalf("ended spans = %d, want 1", len(ended))
	}
	if ended[0].Status().Code != codes.Error {
		t.Fatalf("status = %v, want Error", ended[0].Status().Code)
	}
	if len(ended[0].Events()) == 0 {
		t.Fatal("exception was not recorded on the span")
	}
}

//nolint:paralleltest // replaces global OTel providers
func TestClientSpanRecordsErrorsExceptEmptyLookups(t *testing.T) {
	recorder := withRecorder(t)

	failure := errors.New("unavailable")
	if err := telemetry.ClientSpan(context.Background(), "GET", nil, func(context.Context) error {
		return failure
	}); !errors.Is(err, failure) {
		t.Fatalf("ClientSpan error = %v, want original error", err)
	}

	if err := telemetry.DBSpan(context.Background(), "SELECT", "SELECT 1", func(context.Context) error {
		return sql.ErrNoRows
	}); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("DBSpan error = %v, want sql.ErrNoRows", err)
	}

	ended := recorder.Ended()
	if len(ended) != 2 {
		t.Fatalf("ended spans = %d, want 2", len(ended))
	}
	if ended[0].Status().Code != codes.Error {
		t.Fatal("failed client call was not marked as an error")
	}
	if ended[1].Status().Code == codes.Error {
		t.Fatal("a normal empty lookup must not be marked as an error")
	}

	attributes := attribute.NewSet(ended[1].Attributes()...)
	if got, ok := attributes.Value(attribute.Key("db.system.name")); !ok || got.AsString() != "postgresql" {
		t.Fatalf("db.system.name = %v, want postgresql", got)
	}
}

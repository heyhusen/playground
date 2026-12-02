package telemetry

import (
	"context"
	"database/sql"
	"errors"

	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// ClientSpan runs fn inside a CLIENT span so every external call is visible as
// a child of the request span in Tempo. Errors are recorded on the span, except
// for normal lookups that found nothing (sql.ErrNoRows / redis.Nil).
func ClientSpan(ctx context.Context, name string, attrs []attribute.KeyValue, fn func(context.Context) error) error {
	ctx, span := Instruments().tracer.Start(
		ctx,
		name,
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(attrs...),
	)
	defer span.End()

	err := fn(ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, redis.Nil) {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}

	return err
}

// DBSpan instruments one PostgreSQL statement.
func DBSpan(ctx context.Context, operation, query string, fn func(context.Context) error) error {
	return ClientSpan(ctx, operation, []attribute.KeyValue{
		attribute.String("db.system.name", "postgresql"),
		attribute.String("db.operation.name", operation),
		attribute.String("db.query.text", query),
	}, fn)
}

// RedisSpan instruments one cache command.
func RedisSpan(ctx context.Context, operation, key string, fn func(context.Context) error) error {
	return ClientSpan(ctx, operation, []attribute.KeyValue{
		attribute.String("db.system.name", "redis"),
		attribute.String("db.operation.name", operation),
		attribute.String("db.key", key),
	}, fn)
}

// S3Span instruments one object-storage call.
func S3Span(ctx context.Context, operation, bucket string, fn func(context.Context) error) error {
	return ClientSpan(ctx, operation, []attribute.KeyValue{
		attribute.String("cloud.provider", "aws"),
		attribute.String("s3.bucket", bucket),
		attribute.String("s3.operation", operation),
	}, fn)
}

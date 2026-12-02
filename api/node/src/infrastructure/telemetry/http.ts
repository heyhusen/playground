import {
	Attributes,
	context,
	metrics,
	propagation,
	ROOT_CONTEXT,
	Span,
	SpanKind,
	SpanStatusCode,
	TextMapGetter,
	trace,
} from '@opentelemetry/api';

type Headers = Record<string, string | string[] | undefined>;

const headerGetter: TextMapGetter<Headers> = {
	get(carrier, key) {
		const value = carrier[key.toLowerCase()];

		return Array.isArray(value) ? value[0] : value;
	},
	keys(carrier) {
		return Object.keys(carrier);
	},
};

export interface RequestTelemetry {
	span: Span;
	activeContext: ReturnType<typeof context.active>;
	attributes: Attributes;
	startedAt: bigint;
}

// Resolve the tracer/meter lazily: this module is imported before the SDK boot-
// strap runs, and proxies created before a global provider is registered do not
// reliably forward to the provider in every @opentelemetry/api version.
function requestInstruments() {
	const meter = metrics.getMeter('playground-http');

	return {
		tracer: trace.getTracer('playground-http'),
		counter: meter.createCounter('http.server.request.count', {
			description: 'Number of handled HTTP requests.',
		}),
		duration: meter.createHistogram('http.server.request.duration', {
			description: 'Duration of handled HTTP requests.',
			unit: 's',
		}),
	};
}

/** Start a server span, extracting W3C trace context from incoming headers. */
export function startRequest(
	method: string,
	path: string,
	headers: Headers
): RequestTelemetry {
	// Start from a clean root: framework instrumentation may leave a
	// non-recording span in the active context, which would make the sampler
	// drop this server span even when an incoming traceparent is absent.
	const parentContext = propagation.extract(
		ROOT_CONTEXT,
		headers,
		headerGetter
	);
	const attributes: Attributes = {
		'http.request.method': method,
		'url.path': path,
	};

	const span = requestInstruments().tracer.startSpan(
		`${method} ${path}`,
		{ kind: SpanKind.SERVER, attributes },
		parentContext
	);

	return {
		span,
		activeContext: trace.setSpan(parentContext, span),
		attributes,
		startedAt: process.hrtime.bigint(),
	};
}

/** End the server span and record request metrics. */
export function endRequest(
	telemetry: RequestTelemetry,
	statusCode: number,
	error?: unknown
): void {
	const seconds = Number(process.hrtime.bigint() - telemetry.startedAt) / 1e9;
	const attributes: Attributes = {
		...telemetry.attributes,
		'http.response.status_code': statusCode,
	};

	if (error !== undefined) {
		telemetry.span.recordException(error as Error);
	}

	telemetry.span.setStatus({
		code:
			error !== undefined || statusCode >= 500
				? SpanStatusCode.ERROR
				: SpanStatusCode.OK,
	});
	telemetry.span.end();

	const instruments = requestInstruments();
	instruments.counter.add(1, attributes);
	instruments.duration.record(seconds, attributes);
}

import { createRequire } from 'node:module';

// The OpenTelemetry packages only expose a working CommonJS build; their ESM
// entrypoint fails to import named exports from @opentelemetry/api on Node.
const require = createRequire(import.meta.url);
const { NodeSDK } = require('@opentelemetry/sdk-node');
const { HttpInstrumentation } = require('@opentelemetry/instrumentation-http');
const { PgInstrumentation } = require('@opentelemetry/instrumentation-pg');
const { PinoInstrumentation } = require('@opentelemetry/instrumentation-pino');
const { resourceFromAttributes } = require('@opentelemetry/resources');
const {
	ATTR_SERVICE_NAME,
	ATTR_SERVICE_VERSION,
	ATTR_DEPLOYMENT_ENVIRONMENT_NAME,
} = require('@opentelemetry/semantic-conventions');
const { PeriodicExportingMetricReader } = require('@opentelemetry/sdk-metrics');
const { BatchLogRecordProcessor } = require('@opentelemetry/sdk-logs');
const {
	OTLPTraceExporter,
} = require('@opentelemetry/exporter-trace-otlp-grpc');
const {
	OTLPMetricExporter,
} = require('@opentelemetry/exporter-metrics-otlp-grpc');
const { OTLPLogExporter } = require('@opentelemetry/exporter-logs-otlp-grpc');

/**
 * Start the OTel SDK and export all three signals to Grafana Alloy.
 * Alloy then routes traces to Tempo, metrics to Prometheus and logs to Loki.
 */
export function startTelemetry(serviceName, instrumentations = []) {
	const endpoint =
		process.env.OTEL_EXPORTER_OTLP_ENDPOINT || 'http://localhost:4317';
	const environment = process.env.DEPLOYMENT_ENVIRONMENT || 'development';

	const sdk = new NodeSDK({
		resource: resourceFromAttributes({
			[ATTR_SERVICE_NAME]: serviceName,
			[ATTR_SERVICE_VERSION]: process.env.SERVICE_VERSION || '0.1.0',
			[ATTR_DEPLOYMENT_ENVIRONMENT_NAME]: environment,
			'deployment.environment': environment,
		}),
		traceExporter: new OTLPTraceExporter({ url: endpoint }),
		metricReaders: [
			new PeriodicExportingMetricReader({
				exporter: new OTLPMetricExporter({ url: endpoint }),
				exportIntervalMillis: 5000,
			}),
		],
		logRecordProcessors: [
			new BatchLogRecordProcessor({
				exporter: new OTLPLogExporter({ url: endpoint }),
			}),
		],
		instrumentations: [
			// Server spans/durations are created explicitly in telemetry/http.ts;
			// this instrumentation is kept for outgoing HTTP calls only.
			new HttpInstrumentation({ ignoreIncomingRequestHook: () => true }),
			new PgInstrumentation(),
			new PinoInstrumentation(),
			...instrumentations,
		],
	});

	sdk.start();

	return sdk;
}

import { createRequire } from 'node:module';
import { startTelemetry } from '../../telemetry/bootstrap.js';

const require = createRequire(import.meta.url);
const {
	ExpressInstrumentation,
} = require('@opentelemetry/instrumentation-express');

startTelemetry('playground-api-node-express', [new ExpressInstrumentation()]);

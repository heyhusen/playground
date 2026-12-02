import { FastifyInstance, FastifyRequest } from 'fastify';
import {
	endRequest,
	RequestTelemetry,
	startRequest,
} from '../../../telemetry/http.js';

type TelemetryRequest = FastifyRequest & { otelState?: RequestTelemetry };

/** Create a server span and HTTP metrics for every Fastify request. */
export function registerTelemetry(app: FastifyInstance): void {
	app.decorateRequest('otelState', undefined);

	app.addHook('onRequest', async (request) => {
		const path = request.url.split('?')[0] || '/';
		(request as TelemetryRequest).otelState = startRequest(
			request.method,
			path,
			request.headers
		);
	});

	app.addHook('onResponse', async (request, reply) => {
		const state = (request as TelemetryRequest).otelState;

		if (state) {
			endRequest(state, reply.statusCode);
		}
	});
}

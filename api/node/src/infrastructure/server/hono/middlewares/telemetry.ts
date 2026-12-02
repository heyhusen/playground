import { context } from '@opentelemetry/api';
import { Context, Next } from 'hono';
import { endRequest, startRequest } from '../../../telemetry/http.js';

/** Create a server span and HTTP metrics for every Hono request. */
export function telemetry() {
	return async (c: Context, next: Next): Promise<void> => {
		const state = startRequest(c.req.method, c.req.path, c.req.header());

		try {
			await context.with(state.activeContext, () => next());
		} finally {
			endRequest(state, c.res.status);
		}
	};
}

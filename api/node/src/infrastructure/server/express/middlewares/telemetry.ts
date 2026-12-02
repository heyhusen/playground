import { context } from '@opentelemetry/api';
import { NextFunction, Request, Response } from 'express';
import { endRequest, startRequest } from '../../../telemetry/http.js';

/** Create a server span and HTTP metrics for every Express request. */
export function telemetry() {
	return (request: Request, response: Response, next: NextFunction): void => {
		const state = startRequest(request.method, request.path, request.headers);

		response.once('finish', () => endRequest(state, response.statusCode));
		context.with(state.activeContext, next);
	};
}

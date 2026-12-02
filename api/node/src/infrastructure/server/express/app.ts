import express, { json, urlencoded } from 'express';
import { defaultRequest } from './middlewares/default-request.js';
import { globalErrorHandler, notFoundHandler } from './middlewares/error.js';
import { telemetry } from './middlewares/telemetry.js';
import { router } from './routes/index.js';

const app = express();
app.set('query parser', 'extended');

app.use(telemetry());

// URL encode
app.use(
	urlencoded({
		extended: true,
	})
);

// JSON parser
app.use(
	json({
		type: ['application/vnd.api+json', 'application/json'],
	})
);

app.use(defaultRequest());

// Routes
app.use('/', router);

// 404 error handler
app.use(notFoundHandler());

// Error handler
app.use(globalErrorHandler());

export { app };

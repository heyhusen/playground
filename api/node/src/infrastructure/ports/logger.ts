import { Attributes, logs, SeverityNumber } from '@opentelemetry/api';
import pino from 'pino';
import { ILogger } from '../../domain/interfaces/logger.interface.js';

function getLevel(): pino.LevelWithSilentOrString {
	if (process.env.NODE_ENV === 'testing') {
		return 'silent';
	}

	if (process.env.NODE_ENV === 'production') {
		return 'info';
	}

	return 'debug';
}

// Log attributes must be primitives; serialize anything else so log records
// exported to Loki stay queryable and never carry circular object graphs.
function toAttributes(arg?: unknown): Attributes {
	if (arg === undefined || arg === null) {
		return {};
	}

	if (typeof arg === 'object') {
		try {
			return { details: JSON.stringify(arg) };
		} catch {
			return {};
		}
	}

	return { details: String(arg) };
}

export class Logger implements ILogger {
	private readonly logger = pino({
		transport: {
			target: 'pino-pretty',
			options: {
				colorize: true,
			},
		},
		level: getLevel(),
	});

	private readonly otelLogger = logs.getLogger('playground');

	info(message: string, arg?: unknown): void {
		this.logger.info(message, arg as undefined);
		this.otelLogger.emit({
			severityNumber: SeverityNumber.INFO,
			severityText: 'INFO',
			body: message,
			attributes: toAttributes(arg),
		});
	}

	http(message: string, arg?: unknown): void {
		this.logger.trace(message, arg as undefined);
		this.otelLogger.emit({
			severityNumber: SeverityNumber.TRACE,
			severityText: 'TRACE',
			body: message,
			attributes: toAttributes(arg),
		});
	}

	warn(message: string, arg?: unknown): void {
		this.logger.warn(message, arg as undefined);
		this.otelLogger.emit({
			severityNumber: SeverityNumber.WARN,
			severityText: 'WARN',
			body: message,
			attributes: toAttributes(arg),
		});
	}

	error(message: string, error: unknown, arg?: unknown): void {
		this.logger.error(error, message, arg);
		this.otelLogger.emit({
			severityNumber: SeverityNumber.ERROR,
			severityText: 'ERROR',
			body: message,
			attributes: {
				...toAttributes(arg),
				'error.message': error instanceof Error ? error.message : String(error),
				'error.type': error instanceof Error ? error.name : typeof error,
			},
			exception: error,
		});
	}

	debug(message: string, arg?: unknown): void {
		this.logger.debug(message, arg as undefined);
		this.otelLogger.emit({
			severityNumber: SeverityNumber.DEBUG,
			severityText: 'DEBUG',
			body: message,
			attributes: toAttributes(arg),
		});
	}
}

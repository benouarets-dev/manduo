import { randomUUID } from 'crypto';
import type {
	IDataObject,
	IExecuteFunctions,
	IHookFunctions,
	IHttpRequestMethods,
	IHttpRequestOptions,
	ILoadOptionsFunctions,
	JsonObject,
} from 'n8n-workflow';
import { NodeApiError, NodeOperationError } from 'n8n-workflow';

export const CREDENTIALS_TYPE = 'manduoApi';

type Context = IExecuteFunctions | ILoadOptionsFunctions | IHookFunctions;

interface ManduoCredentials {
	baseUrl: string;
	apiKey: string;
	tenantId?: string;
}

interface Problem {
	type?: string;
	title?: string;
	status?: number;
	code?: string;
	errors?: Record<string, string>;
}

const STATUS_HINTS: Record<number, string> = {
	400: 'Die Anfrage ist ungültig',
	401: 'Der API-Schlüssel ist ungültig oder abgelaufen',
	403: 'Dem API-Schlüssel fehlt die nötige Berechtigung',
	404: 'Der Datensatz wurde nicht gefunden',
	409: 'Konflikt mit dem aktuellen Stand',
	412: 'Der Datensatz wurde zwischenzeitlich geändert',
	422: 'Die Eingabe wurde abgelehnt',
	429: 'Zu viele Anfragen, bitte später erneut versuchen',
};

/** Wandelt eine RFC-9457-Antwort in eine lesbare n8n-Fehlermeldung um. */
export function problemToError(
	ctx: Context,
	status: number,
	body: unknown,
	itemIndex?: number,
): NodeApiError {
	let problem: Problem = {};
	if (typeof body === 'string') {
		try {
			problem = JSON.parse(body) as Problem;
		} catch {
			problem = { title: body.slice(0, 300) };
		}
	} else if (body && typeof body === 'object') {
		problem = body as Problem;
	}
	const hint = STATUS_HINTS[status] ?? `Manduo antwortete mit HTTP ${status}`;
	const code = problem.code ? ` (${problem.code})` : '';
	const fieldErrors = problem.errors
		? Object.entries(problem.errors)
				.map(([field, reason]) => `${field}: ${reason}`)
				.join('; ')
		: '';
	const description = [problem.title, fieldErrors].filter(Boolean).join(' – ') || undefined;
	return new NodeApiError(ctx.getNode(), { ...problem, status } as unknown as JsonObject, {
		message: `${hint}${code}`,
		description,
		httpCode: String(status),
		itemIndex,
	});
}

export async function manduoApiRequest(
	this: Context,
	method: IHttpRequestMethods,
	path: string,
	body?: IDataObject,
	qs?: IDataObject,
	options: { idempotencyKey?: string; itemIndex?: number } = {},
): Promise<any> {
	const credentials = (await this.getCredentials(CREDENTIALS_TYPE)) as unknown as ManduoCredentials;
	const baseUrl = String(credentials.baseUrl ?? '').replace(/\/+$/, '');
	const headers: IDataObject = { Accept: 'application/json, application/problem+json' };
	const tenant = String(credentials.tenantId ?? '').trim();
	if (tenant) headers['X-Manduo-Tenant'] = tenant;
	if (method === 'POST') headers['Idempotency-Key'] = options.idempotencyKey || randomUUID();

	const request: IHttpRequestOptions = {
		method,
		url: `${baseUrl}${path}`,
		headers,
		json: true,
		returnFullResponse: true,
		ignoreHttpStatusErrors: true,
	};
	if (body !== undefined) request.body = body;
	if (qs) {
		const clean: IDataObject = {};
		for (const [key, value] of Object.entries(qs)) {
			if (value !== undefined && value !== null && value !== '') clean[key] = value;
		}
		if (Object.keys(clean).length) request.qs = clean;
	}

	let response: { statusCode: number; body: unknown };
	try {
		response = await this.helpers.httpRequestWithAuthentication.call(this, CREDENTIALS_TYPE, request);
	} catch (error) {
		throw new NodeApiError(this.getNode(), error as JsonObject, { itemIndex: options.itemIndex });
	}
	if (response.statusCode >= 400) {
		throw problemToError(this, response.statusCode, response.body, options.itemIndex);
	}
	return response.body;
}

/** Liest cursorbasierte Listen ({items, nextCursor}) bis zum Limit oder bis zum Ende. */
export async function manduoApiRequestAllItems(
	this: Context,
	path: string,
	qs: IDataObject,
	returnAll: boolean,
	limit: number,
	itemIndex?: number,
): Promise<IDataObject[]> {
	const results: IDataObject[] = [];
	let cursor: string | undefined;
	do {
		const remaining = returnAll ? 200 : Math.min(200, limit - results.length);
		const page = (await manduoApiRequest.call(
			this,
			'GET',
			path,
			undefined,
			{ ...qs, limit: remaining, cursor },
			{ itemIndex },
		)) as { items?: IDataObject[]; nextCursor?: string | null };
		results.push(...(page.items ?? []));
		cursor = page.nextCursor ?? undefined;
	} while (cursor && (returnAll || results.length < limit));
	return returnAll ? results : results.slice(0, limit);
}

/** Liest seitenbasierte Listen (page statt cursor), etwa Ansprechpartner. */
export async function manduoApiRequestAllPages(
	this: Context,
	path: string,
	qs: IDataObject,
	returnAll: boolean,
	limit: number,
	itemIndex?: number,
): Promise<IDataObject[]> {
	const results: IDataObject[] = [];
	const pageSize = returnAll ? 200 : Math.min(200, limit);
	for (let page = 1; ; page++) {
		const response = (await manduoApiRequest.call(
			this,
			'GET',
			path,
			undefined,
			{ ...qs, limit: pageSize, page },
			{ itemIndex },
		)) as { items?: IDataObject[]; total?: number };
		const items = response.items ?? [];
		results.push(...items);
		const total = typeof response.total === 'number' ? response.total : undefined;
		if (items.length < pageSize) break;
		if (total !== undefined && results.length >= total) break;
		if (!returnAll && results.length >= limit) break;
	}
	return returnAll ? results : results.slice(0, limit);
}

export function parseJsonParameter(
	ctx: IExecuteFunctions,
	value: unknown,
	name: string,
	itemIndex: number,
): IDataObject {
	if (value === undefined || value === null || value === '') return {};
	if (typeof value === 'object' && !Array.isArray(value)) return value as IDataObject;
	if (typeof value === 'string') {
		try {
			const parsed = JSON.parse(value) as unknown;
			if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) return parsed as IDataObject;
		} catch {
			// fällt auf die Fehlermeldung unten durch
		}
	}
	throw new NodeOperationError(ctx.getNode(), `${name} muss ein JSON-Objekt sein`, { itemIndex });
}

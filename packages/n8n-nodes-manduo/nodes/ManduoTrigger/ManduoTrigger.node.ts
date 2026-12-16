import { createHmac, timingSafeEqual } from 'crypto';
import type {
	IDataObject,
	IHookFunctions,
	INodeType,
	INodeTypeDescription,
	IWebhookFunctions,
	IWebhookResponseData,
} from 'n8n-workflow';
import { NodeApiError, NodeConnectionTypes } from 'n8n-workflow';

import { manduoApiRequest } from '../Manduo/GenericFunctions';

interface WebhookStaticData {
	webhookId?: string;
	secret?: string;
	webhookUrl?: string;
	events?: string[];
	recentDeliveries?: string[];
}

const DEFAULT_TOLERANCE_SECONDS = 300;
const DEDUPE_HISTORY = 200;

export const MANDUO_EVENTS: Array<{ name: string; value: string }> = [
	{ name: 'Angebot Angenommen', value: 'quote.accepted' },
	{ name: 'Anfrage Eingegangen', value: 'request.created' },
	{ name: 'Buchung Abgesagt', value: 'booking.cancelled' },
	{ name: 'Buchung Erstellt', value: 'booking.created' },
	{ name: 'Buchung Verschoben', value: 'booking.rescheduled' },
	{ name: 'CMS-Eintrag Veröffentlicht', value: 'cms_entry.published' },
	{ name: 'Formular Abgeschickt', value: 'form.submitted' },
	{ name: 'Kunde Angelegt', value: 'customer.created' },
	{ name: 'Projekt Erstellt', value: 'project.created' },
	{ name: 'Rechnung Bezahlt', value: 'invoice.paid' },
	{ name: 'Rechnung Erstellt', value: 'invoice.created' },
	{ name: 'Test-Ping', value: 'test.ping' },
	{ name: 'Ticket Beantwortet', value: 'ticket.replied' },
	{ name: 'Ticket Erstellt', value: 'ticket.created' },
];

/** Prüft X-Manduo-Signature (t=<unix>,v1=<hex>) über "<t>.<roher Body>" zeitkonstant. */
export function verifySignature(
	secret: string,
	header: string | undefined,
	rawBody: Buffer,
	nowSeconds: number,
	toleranceSeconds: number,
): boolean {
	if (!secret || !header) return false;
	let timestamp: number | undefined;
	const signatures: string[] = [];
	for (const part of header.split(',')) {
		const [key, value] = part.trim().split('=', 2);
		if (key === 't' && /^\d+$/.test(value ?? '')) timestamp = Number(value);
		if (key === 'v1' && /^[0-9a-f]{64}$/i.test(value ?? '')) signatures.push(value.toLowerCase());
	}
	if (timestamp === undefined || signatures.length === 0) return false;
	if (Math.abs(nowSeconds - timestamp) > toleranceSeconds) return false;
	const expected = createHmac('sha256', secret)
		.update(`${timestamp}.`)
		.update(rawBody)
		.digest();
	return signatures.some((candidate) => {
		const given = Buffer.from(candidate, 'hex');
		return given.length === expected.length && timingSafeEqual(given, expected);
	});
}

function headerValue(value: string | string[] | undefined): string | undefined {
	return Array.isArray(value) ? value[0] : value;
}

function sameEvents(a: string[] = [], b: string[] = []): boolean {
	return a.length === b.length && [...a].sort().join(',') === [...b].sort().join(',');
}

export class ManduoTrigger implements INodeType {
	description: INodeTypeDescription = {
		displayName: 'Manduo Trigger',
		name: 'manduoTrigger',
		icon: 'file:manduo.svg',
		group: ['trigger'],
		version: 1,
		subtitle: '={{$parameter["events"].join(", ")}}',
		description: 'Startet den Workflow bei signierten Manduo-Ereignissen',
		defaults: { name: 'Manduo Trigger' },
		inputs: [],
		outputs: [NodeConnectionTypes.Main],
		credentials: [{ name: 'manduoApi', required: true }],
		webhooks: [
			{
				name: 'default',
				httpMethod: 'POST',
				responseMode: 'onReceived',
				path: 'webhook',
			},
		],
		properties: [
			{
				displayName:
					'Der API-Schlüssel braucht die Berechtigung Verwaltung, damit n8n den Webhook in Manduo anlegen und entfernen kann.',
				name: 'notice',
				type: 'notice',
				default: '',
			},
			{
				displayName: 'Ereignisse',
				name: 'events',
				type: 'multiOptions',
				required: true,
				default: [],
				options: MANDUO_EVENTS,
				description: 'Ereignisse, bei denen Manduo diesen Workflow startet',
			},
			{
				displayName: 'Optionen',
				name: 'options',
				type: 'collection',
				placeholder: 'Option hinzufügen',
				default: {},
				options: [
					{
						displayName: 'Doppelte Zustellungen Ignorieren',
						name: 'dedupe',
						type: 'boolean',
						default: true,
						description:
							'Ob bereits verarbeitete Zustellungen (gleiche deliveryId) quittiert, aber nicht erneut ausgeführt werden',
					},
					{
						displayName: 'Toleranz Für Zeitstempel (Sekunden)',
						name: 'toleranceSeconds',
						type: 'number',
						default: DEFAULT_TOLERANCE_SECONDS,
						typeOptions: { minValue: 30 },
						description: 'Maximale Abweichung zwischen Signaturzeitpunkt und Empfang',
					},
				],
			},
		],
	};

	webhookMethods = {
		default: {
			async checkExists(this: IHookFunctions): Promise<boolean> {
				const data = this.getWorkflowStaticData('node') as WebhookStaticData;
				const webhookUrl = this.getNodeWebhookUrl('default');
				const events = this.getNodeParameter('events', []) as string[];
				if (!data.webhookId || !data.secret) return false;

				const response = (await manduoApiRequest.call(this, 'GET', '/v1/webhooks')) as {
					items?: Array<{ id: string; url: string; events: string[] }>;
				};
				const existing = (response.items ?? []).find((hook) => hook.id === data.webhookId);
				if (existing && existing.url === webhookUrl && sameEvents(existing.events, events)) {
					return true;
				}
				if (existing) {
					// Adresse oder Ereignisse haben sich geändert: alten Webhook entfernen und neu anlegen.
					await manduoApiRequest.call(this, 'DELETE', `/v1/webhooks/${encodeURIComponent(existing.id)}`);
				}
				delete data.webhookId;
				delete data.secret;
				delete data.webhookUrl;
				delete data.events;
				return false;
			},

			async create(this: IHookFunctions): Promise<boolean> {
				const data = this.getWorkflowStaticData('node') as WebhookStaticData;
				const webhookUrl = this.getNodeWebhookUrl('default') as string;
				const events = this.getNodeParameter('events', []) as string[];
				const workflow = this.getWorkflow();
				const name = `n8n: ${workflow.name ?? workflow.id ?? 'Workflow'}`.slice(0, 100);

				const response = (await manduoApiRequest.call(this, 'POST', '/v1/webhooks', {
					name,
					url: webhookUrl,
					events,
				})) as { webhook?: { id?: string }; secret?: string };
				if (!response.webhook?.id || !response.secret) return false;

				data.webhookId = response.webhook.id;
				data.secret = response.secret;
				data.webhookUrl = webhookUrl;
				data.events = events;
				data.recentDeliveries = [];
				return true;
			},

			async delete(this: IHookFunctions): Promise<boolean> {
				const data = this.getWorkflowStaticData('node') as WebhookStaticData;
				if (data.webhookId) {
					try {
						await manduoApiRequest.call(
							this,
							'DELETE',
							`/v1/webhooks/${encodeURIComponent(data.webhookId)}`,
						);
					} catch (error) {
						// Bereits gelöschte Webhooks gelten als entfernt.
						if (!(error instanceof NodeApiError && error.httpCode === '404')) return false;
					}
				}
				delete data.webhookId;
				delete data.secret;
				delete data.webhookUrl;
				delete data.events;
				delete data.recentDeliveries;
				return true;
			},
		},
	};

	async webhook(this: IWebhookFunctions): Promise<IWebhookResponseData> {
		const data = this.getWorkflowStaticData('node') as WebhookStaticData;
		const options = this.getNodeParameter('options', {}) as IDataObject;
		const tolerance = Number(options.toleranceSeconds ?? DEFAULT_TOLERANCE_SECONDS);
		const dedupe = options.dedupe !== false;
		const req = this.getRequestObject();
		const res = this.getResponseObject();
		const headers = this.getHeaderData();

		const reject = (status: number, code: string): IWebhookResponseData => {
			res.status(status).json({ status, code });
			return { noWebhookResponse: true };
		};

		const rawBody = (req as unknown as { rawBody?: Buffer }).rawBody;
		if (!data.secret || !rawBody) return reject(401, 'signature_unverifiable');

		const signature = headerValue(headers['x-manduo-signature']);
		const now = Math.floor(Date.now() / 1000);
		if (!verifySignature(data.secret, signature, rawBody, now, tolerance)) {
			return reject(401, 'invalid_signature');
		}

		const body = this.getBodyData();
		const event = headerValue(headers['x-manduo-event']) ?? (body.event as string | undefined);
		const delivery = headerValue(headers['x-manduo-delivery']) ?? (body.deliveryId as string | undefined);

		if (dedupe && delivery) {
			const seen = data.recentDeliveries ?? [];
			if (seen.includes(delivery)) {
				res.status(200).json({ status: 200, code: 'duplicate_delivery' });
				return { noWebhookResponse: true };
			}
			data.recentDeliveries = [...seen, delivery].slice(-DEDUPE_HISTORY);
		}

		return {
			workflowData: [
				this.helpers.returnJsonArray({
					...body,
					headers: { event, delivery },
				}),
			],
		};
	}
}

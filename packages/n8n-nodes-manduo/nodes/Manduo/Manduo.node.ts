import type {
	IDataObject,
	IExecuteFunctions,
	ILoadOptionsFunctions,
	INodeExecutionData,
	INodeListSearchResult,
	INodePropertyOptions,
	INodeType,
	INodeTypeDescription,
} from 'n8n-workflow';
import { NodeConnectionTypes, NodeOperationError } from 'n8n-workflow';

import { nodeProperties } from './descriptions';
import {
	manduoApiRequest,
	manduoApiRequestAllItems,
	manduoApiRequestAllPages,
	parseJsonParameter,
} from './GenericFunctions';

function compact(input: IDataObject): IDataObject {
	const out: IDataObject = {};
	for (const [key, value] of Object.entries(input)) {
		if (value !== undefined && value !== null && value !== '') out[key] = value;
	}
	return out;
}

function pathId(value: unknown): string {
	return encodeURIComponent(String(value ?? '').trim());
}

export class Manduo implements INodeType {
	description: INodeTypeDescription = {
		displayName: 'Manduo',
		name: 'manduo',
		icon: 'file:manduo.svg',
		group: ['transform'],
		version: 1,
		subtitle: '={{$parameter["operation"] + ": " + $parameter["resource"]}}',
		description: 'Kunden, Tickets, Projekte, Rechnungen und Automatisierungen in Manduo bearbeiten',
		defaults: { name: 'Manduo' },
		usableAsTool: true,
		inputs: [NodeConnectionTypes.Main],
		outputs: [NodeConnectionTypes.Main],
		credentials: [{ name: 'manduoApi', required: true }],
		properties: nodeProperties,
	};

	methods = {
		loadOptions: {
			async getAutomations(this: ILoadOptionsFunctions): Promise<INodePropertyOptions[]> {
				const response = (await manduoApiRequest.call(this, 'GET', '/v1/automations')) as {
					items?: Array<{ id: string; name: string; description?: string; active?: boolean; triggerType?: string }>;
				};
				return (response.items ?? [])
					.map((flow) => ({
						name: flow.active ? flow.name : `${flow.name} (inaktiv)`,
						value: flow.id,
						description: [flow.triggerType, flow.description].filter(Boolean).join(' · '),
					}))
					.sort((a, b) => a.name.localeCompare(b.name, 'de'));
			},
		},
		listSearch: {
			async searchCustomers(
				this: ILoadOptionsFunctions,
				filter?: string,
				paginationToken?: string,
			): Promise<INodeListSearchResult> {
				const page = (await manduoApiRequest.call(this, 'GET', '/v1/customers', undefined, {
					search: filter?.trim() || undefined,
					cursor: paginationToken || undefined,
					limit: 50,
				})) as { items?: Array<{ id: string; displayName?: string; number?: string }>; nextCursor?: string | null };
				return {
					results: (page.items ?? []).map((customer) => ({
						name: customer.number
							? `${customer.displayName ?? customer.id} (${customer.number})`
							: (customer.displayName ?? customer.id),
						value: customer.id,
					})),
					paginationToken: page.nextCursor ?? undefined,
				};
			},
		},
	};

	async execute(this: IExecuteFunctions): Promise<INodeExecutionData[][]> {
		const items = this.getInputData();
		const returnData: INodeExecutionData[] = [];
		const resource = this.getNodeParameter('resource', 0) as string;
		const operation = this.getNodeParameter('operation', 0) as string;

		for (let i = 0; i < items.length; i++) {
			try {
				const result = await executeOperation(this, resource, operation, i);
				const executionData = this.helpers.constructExecutionMetaData(
					this.helpers.returnJsonArray(result),
					{ itemData: { item: i } },
				);
				returnData.push(...executionData);
			} catch (error) {
				if (this.continueOnFail()) {
					returnData.push({
						json: { error: (error as Error).message },
						pairedItem: { item: i },
					});
					continue;
				}
				throw error;
			}
		}
		return [returnData];
	}
}

async function executeOperation(
	ctx: IExecuteFunctions,
	resource: string,
	operation: string,
	i: number,
): Promise<IDataObject | IDataObject[]> {
	const request = (
		method: 'GET' | 'POST',
		path: string,
		body?: IDataObject,
		qs?: IDataObject,
	): Promise<IDataObject> =>
		manduoApiRequest.call(ctx, method, path, body, qs, { itemIndex: i }) as Promise<IDataObject>;
	const param = <T>(name: string, fallback?: T): T => ctx.getNodeParameter(name, i, fallback) as T;
	const customerId = (name = 'customerId'): string =>
		String(ctx.getNodeParameter(name, i, '', { extractValue: true }) ?? '').trim();
	const listArgs = (): [boolean, number] => {
		const returnAll = param<boolean>('returnAll', false);
		return [returnAll, returnAll ? 0 : param<number>('limit', 50)];
	};

	if (resource === 'customer') {
		if (operation === 'get') {
			return request('GET', `/v1/customers/${pathId(customerId())}`);
		}
		if (operation === 'getAll') {
			const filters = param<IDataObject>('filters', {});
			const [returnAll, limit] = listArgs();
			return manduoApiRequestAllItems.call(ctx, '/v1/customers', compact(filters), returnAll, limit, i);
		}
		if (operation === 'create') {
			const kind = param<string>('kind');
			const body: IDataObject = { kind, ...compact(param<IDataObject>('additionalFields', {})) };
			if (kind === 'organization') {
				body.name = param<string>('name');
			} else {
				body.firstName = param<string>('firstName');
				body.lastName = param<string>('lastName');
			}
			return request('POST', '/v1/customers', body);
		}
	}

	if (resource === 'contact' && operation === 'getAll') {
		const [returnAll, limit] = listArgs();
		return manduoApiRequestAllPages.call(
			ctx,
			`/v1/customers/${pathId(customerId())}/contacts`,
			{},
			returnAll,
			limit,
			i,
		);
	}

	if (resource === 'request' && operation === 'getAll') {
		const [returnAll, limit] = listArgs();
		return manduoApiRequestAllItems.call(
			ctx,
			'/v1/requests',
			compact(param<IDataObject>('filters', {})),
			returnAll,
			limit,
			i,
		);
	}

	if (resource === 'ticket') {
		if (operation === 'get') {
			return request('GET', `/v1/tickets/${pathId(param('ticketId'))}`);
		}
		if (operation === 'getAll') {
			const [returnAll, limit] = listArgs();
			return manduoApiRequestAllItems.call(
				ctx,
				'/v1/tickets',
				compact(param<IDataObject>('filters', {})),
				returnAll,
				limit,
				i,
			);
		}
		if (operation === 'create') {
			const body: IDataObject = {
				customerId: customerId(),
				type: param<string>('type'),
				subject: param<string>('subject'),
				body: param<string>('body'),
				...compact(param<IDataObject>('additionalFields', {})),
			};
			return request('POST', '/v1/tickets', body);
		}
		if (operation === 'addNote') {
			return request('POST', `/v1/tickets/${pathId(param('ticketId'))}/messages`, {
				body: param<string>('body'),
				internal: true,
			});
		}
	}

	if (resource === 'project') {
		if (operation === 'get') {
			return request('GET', `/v1/projects/${pathId(param('projectId'))}`);
		}
		if (operation === 'getAll') {
			const [returnAll, limit] = listArgs();
			return manduoApiRequestAllItems.call(
				ctx,
				'/v1/projects',
				compact(param<IDataObject>('filters', {})),
				returnAll,
				limit,
				i,
			);
		}
		if (operation === 'createTask') {
			const fields = compact(param<IDataObject>('additionalFields', {}));
			if (typeof fields.dueDate === 'string') fields.dueDate = fields.dueDate.slice(0, 10);
			return request('POST', `/v1/projects/${pathId(param('projectId'))}/tasks`, {
				title: param<string>('title'),
				...fields,
			});
		}
	}

	if (resource === 'invoice') {
		if (operation === 'get') {
			return request('GET', `/v1/invoices/${pathId(param('invoiceId'))}`);
		}
		if (operation === 'getAll') {
			const [returnAll, limit] = listArgs();
			return manduoApiRequestAllItems.call(
				ctx,
				'/v1/invoices',
				compact(param<IDataObject>('filters', {})),
				returnAll,
				limit,
				i,
			);
		}
	}

	if (resource === 'automation') {
		if (operation === 'getAll') {
			const response = await request('GET', '/v1/automations');
			const flows = (response.items as IDataObject[] | undefined) ?? [];
			return param<boolean>('activeOnly', false) ? flows.filter((flow) => flow.active === true) : flows;
		}
		if (operation === 'run') {
			const input = parseJsonParameter(ctx, param('input', '{}'), 'Eingabe', i);
			return request('POST', `/v1/automations/${pathId(param('automationId'))}/run`, { input });
		}
		if (operation === 'getRun') {
			return request('GET', `/v1/automation-runs/${pathId(param('runId'))}`);
		}
	}

	throw new NodeOperationError(
		ctx.getNode(),
		`Der Vorgang „${operation}“ wird für „${resource}“ nicht unterstützt`,
		{ itemIndex: i },
	);
}

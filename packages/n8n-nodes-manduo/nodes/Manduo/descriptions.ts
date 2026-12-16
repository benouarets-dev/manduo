import type { INodeProperties } from 'n8n-workflow';

const show = (resource: string, operation: string[]) => ({
	show: { resource: [resource], operation },
});

/** Gemeinsame Felder für Listen: alle zurückgeben oder Limit. */
function listFields(resource: string, operation = 'getAll'): INodeProperties[] {
	return [
		{
			displayName: 'Alle Zurückgeben',
			name: 'returnAll',
			type: 'boolean',
			default: false,
			description: 'Ob alle Ergebnisse oder nur bis zu einem bestimmten Limit zurückgegeben werden',
			displayOptions: show(resource, [operation]),
		},
		{
			displayName: 'Limit',
			name: 'limit',
			type: 'number',
			default: 50,
			typeOptions: { minValue: 1 },
			description: 'Maximale Anzahl zurückgegebener Ergebnisse',
			displayOptions: { show: { resource: [resource], operation: [operation], returnAll: [false] } },
		},
	];
}

function customerLocator(
	resource: string,
	operation: string[],
	name = 'customerId',
	required = true,
): INodeProperties {
	return {
		displayName: 'Kunde',
		name,
		type: 'resourceLocator',
		default: { mode: 'list', value: '' },
		required,
		description: 'Kunde in Manduo',
		displayOptions: show(resource, operation),
		modes: [
			{
				displayName: 'Aus Liste',
				name: 'list',
				type: 'list',
				typeOptions: { searchListMethod: 'searchCustomers', searchable: true },
			},
			{
				displayName: 'ID',
				name: 'id',
				type: 'string',
				placeholder: '00000000-0000-0000-0000-000000000000',
			},
		],
	};
}

function idField(resource: string, operation: string[], name: string, displayName: string): INodeProperties {
	return {
		displayName,
		name,
		type: 'string',
		required: true,
		default: '',
		placeholder: '00000000-0000-0000-0000-000000000000',
		displayOptions: show(resource, operation),
	};
}

export const resourceProperty: INodeProperties = {
	displayName: 'Ressource',
	name: 'resource',
	type: 'options',
	noDataExpression: true,
	options: [
		{ name: 'Anfrage', value: 'request' },
		{ name: 'Ansprechpartner', value: 'contact' },
		{ name: 'Automatisierung', value: 'automation' },
		{ name: 'Kunde', value: 'customer' },
		{ name: 'Projekt', value: 'project' },
		{ name: 'Rechnung', value: 'invoice' },
		{ name: 'Ticket', value: 'ticket' },
	],
	default: 'customer',
};

/* ------------------------------- Kunde ------------------------------- */

const customerProperties: INodeProperties[] = [
	{
		displayName: 'Vorgang',
		name: 'operation',
		type: 'options',
		noDataExpression: true,
		displayOptions: { show: { resource: ['customer'] } },
		options: [
			{ name: 'Abrufen', value: 'get', action: 'Kunden abrufen', description: 'Einen Kunden abrufen' },
			{ name: 'Alle Abrufen', value: 'getAll', action: 'Kunden auflisten', description: 'Mehrere Kunden abrufen' },
			{ name: 'Anlegen', value: 'create', action: 'Kunden anlegen', description: 'Einen Kunden anlegen' },
		],
		default: 'get',
	},
	customerLocator('customer', ['get']),
	...listFields('customer'),
	{
		displayName: 'Filter',
		name: 'filters',
		type: 'collection',
		placeholder: 'Filter hinzufügen',
		default: {},
		displayOptions: show('customer', ['getAll']),
		options: [
			{ displayName: 'Suche', name: 'search', type: 'string', default: '', description: 'Text in Name, Nummer oder E-Mail' },
			{ displayName: 'Archivierte', name: 'archived', type: 'boolean', default: false, description: 'Ob archivierte statt aktiver Kunden geliefert werden' },
		],
	},
	{
		displayName: 'Art',
		name: 'kind',
		type: 'options',
		required: true,
		default: 'organization',
		displayOptions: show('customer', ['create']),
		options: [
			{ name: 'Organisation', value: 'organization' },
			{ name: 'Privatperson', value: 'person' },
		],
	},
	{
		displayName: 'Name',
		name: 'name',
		type: 'string',
		required: true,
		default: '',
		description: 'Firmenname der Organisation',
		displayOptions: { show: { resource: ['customer'], operation: ['create'], kind: ['organization'] } },
	},
	{
		displayName: 'Vorname',
		name: 'firstName',
		type: 'string',
		required: true,
		default: '',
		displayOptions: { show: { resource: ['customer'], operation: ['create'], kind: ['person'] } },
	},
	{
		displayName: 'Nachname',
		name: 'lastName',
		type: 'string',
		required: true,
		default: '',
		displayOptions: { show: { resource: ['customer'], operation: ['create'], kind: ['person'] } },
	},
	{
		displayName: 'Weitere Felder',
		name: 'additionalFields',
		type: 'collection',
		placeholder: 'Feld hinzufügen',
		default: {},
		displayOptions: show('customer', ['create']),
		options: [
			{ displayName: 'E-Mail', name: 'email', type: 'string', placeholder: 'name@example.com', default: '' },
			{ displayName: 'Kundennummer', name: 'number', type: 'string', default: '', description: 'Je Mandant eindeutig; leer lassen für automatische Vergabe' },
			{
				displayName: 'Kundentyp',
				name: 'customerType',
				type: 'options',
				default: 'customer',
				options: [
					{ name: 'Kunde', value: 'customer' },
					{ name: 'Lead', value: 'lead' },
					{ name: 'Lieferant', value: 'supplier' },
				],
			},
			{ displayName: 'Land', name: 'country', type: 'string', default: 'DE', description: 'ISO-Ländercode, Standard DE' },
			{ displayName: 'Leitweg-ID', name: 'leitwegId', type: 'string', default: '', description: 'Nur für Organisationen (XRechnung)' },
			{ displayName: 'Ort', name: 'city', type: 'string', default: '' },
			{ displayName: 'Postleitzahl', name: 'postalCode', type: 'string', default: '' },
			{ displayName: 'Straße', name: 'street', type: 'string', default: '' },
			{ displayName: 'Telefon', name: 'phone', type: 'string', default: '' },
			{ displayName: 'USt-IdNr.', name: 'vatId', type: 'string', default: '', description: 'Nur für Organisationen' },
		],
	},
];

/* --------------------------- Ansprechpartner --------------------------- */

const contactProperties: INodeProperties[] = [
	{
		displayName: 'Vorgang',
		name: 'operation',
		type: 'options',
		noDataExpression: true,
		displayOptions: { show: { resource: ['contact'] } },
		options: [
			{
				name: 'Alle Abrufen',
				value: 'getAll',
				action: 'Ansprechpartner eines Kunden auflisten',
				description: 'Ansprechpartner eines Kunden abrufen',
			},
		],
		default: 'getAll',
	},
	customerLocator('contact', ['getAll']),
	...listFields('contact'),
];

/* ------------------------------- Anfrage ------------------------------- */

const requestProperties: INodeProperties[] = [
	{
		displayName: 'Vorgang',
		name: 'operation',
		type: 'options',
		noDataExpression: true,
		displayOptions: { show: { resource: ['request'] } },
		options: [
			{ name: 'Alle Abrufen', value: 'getAll', action: 'Anfragen auflisten', description: 'Mehrere Anfragen abrufen' },
		],
		default: 'getAll',
	},
	...listFields('request'),
	{
		displayName: 'Filter',
		name: 'filters',
		type: 'collection',
		placeholder: 'Filter hinzufügen',
		default: {},
		displayOptions: show('request', ['getAll']),
		options: [
			{ displayName: 'Kunden-ID', name: 'customer', type: 'string', default: '' },
			{
				displayName: 'Status',
				name: 'status',
				type: 'options',
				default: 'open',
				options: [
					{ name: 'Offen', value: 'open' },
					{ name: 'Angeboten', value: 'quoted' },
					{ name: 'Geschlossen', value: 'closed' },
				],
			},
			{ displayName: 'Suche', name: 'search', type: 'string', default: '', description: 'Text in Titel, Beschreibung oder Kundenname' },
		],
	},
];

/* ------------------------------- Ticket ------------------------------- */

const ticketPriority: INodeProperties = {
	displayName: 'Priorität',
	name: 'priority',
	type: 'options',
	default: 'medium',
	options: [
		{ name: 'Niedrig', value: 'low' },
		{ name: 'Mittel', value: 'medium' },
		{ name: 'Hoch', value: 'high' },
	],
};

const ticketType: INodeProperties = {
	displayName: 'Typ',
	name: 'type',
	type: 'options',
	default: 'support',
	options: [
		{ name: 'Abrechnung', value: 'billing' },
		{ name: 'Fehler', value: 'bug' },
		{ name: 'Nachricht', value: 'message' },
		{ name: 'Support', value: 'support' },
	],
};

const ticketProperties: INodeProperties[] = [
	{
		displayName: 'Vorgang',
		name: 'operation',
		type: 'options',
		noDataExpression: true,
		displayOptions: { show: { resource: ['ticket'] } },
		options: [
			{ name: 'Abrufen', value: 'get', action: 'Ticket abrufen', description: 'Ein Ticket abrufen' },
			{ name: 'Alle Abrufen', value: 'getAll', action: 'Tickets auflisten', description: 'Mehrere Tickets abrufen' },
			{ name: 'Anlegen', value: 'create', action: 'Ticket anlegen', description: 'Ein Ticket anlegen' },
			{
				name: 'Interne Notiz Hinzufügen',
				value: 'addNote',
				action: 'Interne Notiz zu einem Ticket hinzufügen',
				description: 'Eine nur intern sichtbare Notiz an ein Ticket anhängen',
			},
		],
		default: 'get',
	},
	idField('ticket', ['get', 'addNote'], 'ticketId', 'Ticket-ID'),
	{
		displayName: 'Notiz',
		name: 'body',
		type: 'string',
		required: true,
		default: '',
		typeOptions: { rows: 4 },
		description: 'Text der internen Notiz; Kunden sehen sie nicht',
		displayOptions: show('ticket', ['addNote']),
	},
	...listFields('ticket'),
	{
		displayName: 'Filter',
		name: 'filters',
		type: 'collection',
		placeholder: 'Filter hinzufügen',
		default: {},
		displayOptions: show('ticket', ['getAll']),
		options: [
			{ displayName: 'Kunden-ID', name: 'customer', type: 'string', default: '' },
			{ ...ticketPriority },
			{ displayName: 'Projekt-ID', name: 'project', type: 'string', default: '' },
			{
				displayName: 'Queue',
				name: 'queue',
				type: 'options',
				default: 'new',
				options: [
					{ name: 'Neu (Offen Und Unzugewiesen)', value: 'new' },
					{ name: 'Wartet Auf Kunden', value: 'waiting' },
					{ name: 'Fällig (Erstantwort Heute Oder Überfällig)', value: 'due' },
				],
			},
			{
				displayName: 'Status',
				name: 'status',
				type: 'options',
				default: 'open',
				options: [
					{ name: 'Offen', value: 'open' },
					{ name: 'In Bearbeitung', value: 'in_progress' },
					{ name: 'Wartend', value: 'waiting' },
					{ name: 'Geschlossen', value: 'closed' },
				],
			},
			{ displayName: 'Suche', name: 'search', type: 'string', default: '', description: 'Durchsucht auch Nachrichten und interne Notizen' },
			{ ...ticketType },
		],
	},
	customerLocator('ticket', ['create']),
	{
		...ticketType,
		required: true,
		displayOptions: show('ticket', ['create']),
	},
	{
		displayName: 'Betreff',
		name: 'subject',
		type: 'string',
		required: true,
		default: '',
		displayOptions: show('ticket', ['create']),
	},
	{
		displayName: 'Nachricht',
		name: 'body',
		type: 'string',
		required: true,
		default: '',
		typeOptions: { rows: 4 },
		displayOptions: show('ticket', ['create']),
	},
	{
		displayName: 'Weitere Felder',
		name: 'additionalFields',
		type: 'collection',
		placeholder: 'Feld hinzufügen',
		default: {},
		displayOptions: show('ticket', ['create']),
		options: [
			{ ...ticketPriority },
			{ displayName: 'Projekt-ID', name: 'projectId', type: 'string', default: '' },
		],
	},
];

/* ------------------------------- Projekt ------------------------------- */

const projectProperties: INodeProperties[] = [
	{
		displayName: 'Vorgang',
		name: 'operation',
		type: 'options',
		noDataExpression: true,
		displayOptions: { show: { resource: ['project'] } },
		options: [
			{ name: 'Abrufen', value: 'get', action: 'Projekt abrufen', description: 'Ein Projekt abrufen' },
			{ name: 'Alle Abrufen', value: 'getAll', action: 'Projekte auflisten', description: 'Mehrere Projekte abrufen' },
			{ name: 'Aufgabe Anlegen', value: 'createTask', action: 'Aufgabe in einem Projekt anlegen', description: 'Eine Aufgabe im Projekt anlegen' },
		],
		default: 'get',
	},
	idField('project', ['get', 'createTask'], 'projectId', 'Projekt-ID'),
	...listFields('project'),
	{
		displayName: 'Filter',
		name: 'filters',
		type: 'collection',
		placeholder: 'Filter hinzufügen',
		default: {},
		displayOptions: show('project', ['getAll']),
		options: [{ displayName: 'Suche', name: 'search', type: 'string', default: '' }],
	},
	{
		displayName: 'Titel',
		name: 'title',
		type: 'string',
		required: true,
		default: '',
		displayOptions: show('project', ['createTask']),
	},
	{
		displayName: 'Weitere Felder',
		name: 'additionalFields',
		type: 'collection',
		placeholder: 'Feld hinzufügen',
		default: {},
		displayOptions: show('project', ['createTask']),
		options: [
			{ displayName: 'Beschreibung', name: 'description', type: 'string', typeOptions: { rows: 3 }, default: '' },
			{ displayName: 'Fällig Am', name: 'dueDate', type: 'dateTime', default: '', description: 'Fälligkeitsdatum; die Uhrzeit wird ignoriert' },
			{ displayName: 'Für Kunden Sichtbar', name: 'public', type: 'boolean', default: false, description: 'Ob die Aufgabe im Kundenportal erscheint' },
			{ ...ticketPriority },
			{
				displayName: 'Status',
				name: 'status',
				type: 'options',
				default: 'todo',
				options: [
					{ name: 'Offen', value: 'todo' },
					{ name: 'In Arbeit', value: 'doing' },
					{ name: 'Prüfung', value: 'review' },
					{ name: 'Erledigt', value: 'done' },
				],
			},
			{ displayName: 'Zuständige Person (ID)', name: 'assigneeId', type: 'string', default: '' },
		],
	},
];

/* ------------------------------- Rechnung ------------------------------- */

const invoiceProperties: INodeProperties[] = [
	{
		displayName: 'Vorgang',
		name: 'operation',
		type: 'options',
		noDataExpression: true,
		displayOptions: { show: { resource: ['invoice'] } },
		options: [
			{ name: 'Abrufen', value: 'get', action: 'Rechnung abrufen', description: 'Eine Rechnung oder einen Entwurf abrufen' },
			{ name: 'Alle Abrufen', value: 'getAll', action: 'Rechnungen auflisten', description: 'Mehrere Rechnungen abrufen' },
		],
		default: 'get',
	},
	idField('invoice', ['get'], 'invoiceId', 'Rechnungs-ID'),
	...listFields('invoice'),
	{
		displayName: 'Filter',
		name: 'filters',
		type: 'collection',
		placeholder: 'Filter hinzufügen',
		default: {},
		displayOptions: show('invoice', ['getAll']),
		options: [
			{
				displayName: 'Status',
				name: 'status',
				type: 'options',
				default: 'open',
				options: [
					{ name: 'Bezahlt', value: 'paid' },
					{ name: 'Entwurf', value: 'draft' },
					{ name: 'Offen', value: 'open' },
					{ name: 'Storniert', value: 'cancelled' },
					{ name: 'Teilweise Bezahlt', value: 'partially_paid' },
				],
			},
			{ displayName: 'Suche', name: 'search', type: 'string', default: '' },
		],
	},
];

/* ---------------------------- Automatisierung ---------------------------- */

const automationProperties: INodeProperties[] = [
	{
		displayName: 'Vorgang',
		name: 'operation',
		type: 'options',
		noDataExpression: true,
		displayOptions: { show: { resource: ['automation'] } },
		options: [
			{ name: 'Alle Abrufen', value: 'getAll', action: 'Automatisierungen auflisten', description: 'Flows des Mandanten abrufen' },
			{ name: 'Lauf Abrufen', value: 'getRun', action: 'Automatisierungslauf abrufen', description: 'Einen Lauf mit Zustand und Protokoll abrufen (Verwaltungsrecht nötig)' },
			{ name: 'Starten', value: 'run', action: 'Automatisierung starten', description: 'Einen Flow manuell mit Eingabedaten starten' },
		],
		default: 'run',
	},
	{
		displayName: 'Automatisierung Name or ID',
		name: 'automationId',
		type: 'options',
		required: true,
		default: '',
		typeOptions: { loadOptionsMethod: 'getAutomations' },
		description: 'Choose from the list, or specify an ID using an <a href="https://docs.n8n.io/code/expressions/">expression</a>',
		displayOptions: show('automation', ['run']),
	},
	{
		displayName: 'Eingabe (JSON)',
		name: 'input',
		type: 'json',
		default: '{}',
		description: 'Steht im Flow unter trigger.data bereit, jedes Feld zusätzlich direkt als trigger.feldname',
		displayOptions: show('automation', ['run']),
	},
	idField('automation', ['getRun'], 'runId', 'Lauf-ID'),
	{
		displayName: 'Nur Aktive',
		name: 'activeOnly',
		type: 'boolean',
		default: false,
		description: 'Ob nur eingeschaltete Flows zurückgegeben werden',
		displayOptions: show('automation', ['getAll']),
	},
];

export const nodeProperties: INodeProperties[] = [
	resourceProperty,
	...customerProperties,
	...contactProperties,
	...requestProperties,
	...ticketProperties,
	...projectProperties,
	...invoiceProperties,
	...automationProperties,
];

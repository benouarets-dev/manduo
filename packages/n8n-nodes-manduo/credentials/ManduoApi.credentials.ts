import type {
	IAuthenticateGeneric,
	ICredentialTestRequest,
	ICredentialType,
	INodeProperties,
} from 'n8n-workflow';

export class ManduoApi implements ICredentialType {
	name = 'manduoApi';

	displayName = 'Manduo API';

	documentationUrl = 'https://github.com/benouarets-dev/manduo/tree/main/packages/n8n-nodes-manduo#zugangsdaten';

	icon = 'file:manduo.svg' as const;

	properties: INodeProperties[] = [
		{
			displayName: 'Basis-URL',
			name: 'baseUrl',
			type: 'string',
			default: 'https://api.manduo.app',
			placeholder: 'https://api.manduo.app',
			description:
				'Adresse der Manduo-API ohne abschließenden Schrägstrich, lokal etwa http://localhost:8787',
			required: true,
		},
		{
			displayName: 'API-Schlüssel',
			name: 'apiKey',
			type: 'string',
			typeOptions: { password: true },
			default: '',
			description:
				'Unter Einstellungen → API & Sicherheit angelegter Schlüssel. Für den Trigger ist die Berechtigung Verwaltung nötig.',
			required: true,
		},
		{
			displayName: 'Mandanten-ID',
			name: 'tenantId',
			type: 'string',
			default: '',
			placeholder: '00000000-0000-0000-0000-000000000000',
			description:
				'Optional. Wird als X-Manduo-Tenant gesendet. Ohne Angabe bestimmt der Schlüssel den Mandanten.',
		},
	];

	authenticate: IAuthenticateGeneric = {
		type: 'generic',
		properties: {
			headers: {
				Authorization: '=Bearer {{$credentials.apiKey}}',
			},
		},
	};

	test: ICredentialTestRequest = {
		request: {
			baseURL: '={{$credentials.baseUrl.replace(/\\/+$/, "")}}',
			url: '/v1/me',
			method: 'GET',
		},
	};
}

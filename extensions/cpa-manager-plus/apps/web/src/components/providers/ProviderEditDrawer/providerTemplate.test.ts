import { describe, expect, it } from 'vitest';
import { buildProviderRows } from '../ProviderTable/rowData';
import { createProviderTemplate } from './providerTemplate';

const emptyInput = {
  gemini: [],
  codex: [],
  claude: [],
  vertex: [],
  openai: [],
  usageByProvider: new Map(),
};

describe('createProviderTemplate', () => {
  it('keeps the Decisions protocol and auth type without copying authentication headers', () => {
    const [row] = buildProviderRows({
      ...emptyInput,
      decisions: [
        {
          apiKey: 'source',
          protocol: 'gemini',
          authType: 'api-key',
          headers: { 'X-Goog-Api-Key': 'source', 'X-Region': 'west' },
        },
      ],
    });
    expect(createProviderTemplate(row)).toEqual({
      kind: 'decisions',
      config: {
        apiKey: '',
        protocol: 'gemini',
        authType: 'api-key',
        headers: { 'X-Region': 'west' },
      },
    });
  });

  it('clears the OpenAI provider name and credentials while preserving per-key policies', () => {
    const identity = { authIndex: 'source', credentialStatus: { id: 'old', disabled: true } };
    const policy = { 'disable-status-codes': [401] };
    const [row] = buildProviderRows({
      ...emptyInput,
      openai: [
        {
          ...identity,
          name: 'Route',
          baseUrl: 'https://example.test/v1',
          apiKeyEntries: [
            { ...identity, apiKey: 'first', errorPolicy: policy },
            { apiKey: 'second', headers: { 'X-API-Key': 'second' }, proxyUrl: 'direct' },
          ],
        },
      ],
    });
    expect(createProviderTemplate(row)).toEqual({
      kind: 'openai',
      config: {
        name: '',
        baseUrl: 'https://example.test/v1',
        apiKeyEntries: [
          { apiKey: '', errorPolicy: policy },
          { apiKey: '', headers: {}, proxyUrl: 'direct' },
        ],
      },
    });
  });
});

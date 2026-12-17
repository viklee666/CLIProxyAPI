import { beforeEach, describe, expect, it, vi } from 'vitest';
const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), patch: vi.fn(), delete: vi.fn() }));
vi.mock('./client', () => ({ apiClient: mocks }));
import { providersApi } from './providers';
import { normalizeConfigResponse } from './transformers';
import type { DecisionsKeyConfig } from '@/types';

beforeEach(() => vi.clearAllMocks());

describe('Decisions provider configuration', () => {
  const config: DecisionsKeyConfig = {
    protocol: 'typesafe',
    apiKey: 'local-key',
    baseUrl: 'http://localhost:9100/custom/v1',
    models: [{ name: 'jev-latest', alias: 'jev' }],
    authIndex: 'local-index',
  };
  it('loads protocol, authentication and live credential status', async () => {
    const raw = {
      protocol: 'gemini',
      'auth-type': 'bearer',
      'api-key': 'local-token',
      'base-url': 'http://localhost:9100/cloud/decisions',
      'auth-index': 'local-index',
      'credential-status': { id: 'credential', disabled: true },
    };
    mocks.get.mockResolvedValue({ 'decisions-api-key': [raw] });
    const [loaded] = await providersApi.getDecisionsKeys();
    expect(loaded).toMatchObject({
      protocol: 'gemini',
      authType: 'bearer',
      apiKey: 'local-token',
      baseUrl: raw['base-url'],
      authIndex: 'local-index',
      credentialStatus: { disabled: true },
    });
    expect(normalizeConfigResponse({ 'decisions-api-key': [raw] }).decisionsApiKeys).toEqual([
      loaded,
    ]);
  });
  it('creates credentials and targets partial edits by their native protocol', async () => {
    await providersApi.createDecisionsKey(config);
    expect(mocks.post).toHaveBeenCalledWith(
      '/decisions-api-key',
      expect.objectContaining({
        protocol: 'typesafe',
        'base-url': config.baseUrl,
        'api-key': config.apiKey,
      })
    );
    await providersApi.updateDecisionsKey(config, { priority: 7 });
    expect(mocks.patch).toHaveBeenCalledWith(
      '/decisions-api-key',
      expect.objectContaining({
        'match-auth-index': 'local-index',
        'match-protocol': 'typesafe',
        'match-base-url': config.baseUrl,
        value: expect.objectContaining({
          protocol: 'typesafe',
          models: [{ name: 'jev-latest', alias: 'jev' }],
          priority: 7,
        }),
      })
    );
    expect(mocks.patch.mock.calls[0][1].value).not.toHaveProperty('credential-status');
  });
  it('deletes the selected protocol even when another credential shares its key and URL', async () => {
    await providersApi.deleteDecisionsKey(config);
    const query = new URL(mocks.delete.mock.calls[0][0], 'http://localhost').searchParams;
    expect(query.get('protocol')).toBe('typesafe');
    expect(query.get('auth-index')).toBe('local-index');
    expect(query.get('base-url')).toBe(config.baseUrl);
  });
});

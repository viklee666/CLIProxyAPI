import { beforeEach, describe, expect, it, vi } from 'vitest';
const mocks = vi.hoisted(() => ({ request: vi.fn() }));
vi.mock('@/services/api/apiCall', () => ({
  apiCallApi: { request: mocks.request },
  getApiCallErrorMessage: () => 'upstream rejected request',
}));
import { buildProviderRows } from '../ProviderTable/rowData';
import { buildProviderHealthCheckItems, runProviderHealthCheckItem } from './healthCheck';
import type { DecisionsKeyConfig } from '@/types';

beforeEach(() => {
  vi.clearAllMocks();
  mocks.request.mockResolvedValue({ statusCode: 200, body: { answers: { ready: { noul: 1 } } } });
});

describe('Decisions native health checks', () => {
  it.each(['openai', 'typesafe', 'gemini'] as const)(
    'uses the %s endpoint and envelope',
    async (protocol) => {
      const config: DecisionsKeyConfig = {
        protocol,
        apiKey: 'local-key',
        baseUrl: 'http://localhost:9100/proxy/v1?tenant=local',
        models: [{ name: 'native-model' }],
      };
      const rows = buildProviderRows({
        gemini: [],
        codex: [],
        claude: [],
        vertex: [],
        openai: [],
        decisions: [config],
        usageByProvider: new Map(),
      });
      const result = await runProviderHealthCheckItem(rows, buildProviderHealthCheckItems(rows)[0]);
      expect(result.status).toBe('success');
      const request = mocks.request.mock.calls[0][0];
      expect(request.url).toBe(
        `http://localhost:9100/proxy/v1/${protocol === 'typesafe' ? 'systemone' : 'decisions'}?tenant=local`
      );
      const body = JSON.parse(request.data);
      expect(body.model).toBe('native-model');
      expect(body[protocol === 'typesafe' ? 'state' : 'input']).toBe('ready');
      expect(Array.isArray(body.questions)).toBe(protocol === 'openai');
      expect(
        protocol === 'gemini' ? request.header['x-goog-api-key'] : request.header.Authorization
      ).toBe(protocol === 'gemini' ? 'local-key' : 'Bearer local-key');
    }
  );
  it('uses Google Cloud Bearer authentication on a full project endpoint', async () => {
    const config: DecisionsKeyConfig = {
      protocol: 'gemini',
      authType: 'bearer',
      apiKey: 'local-token',
      baseUrl: 'http://localhost:9100/v1beta1/projects/local/locations/global/decisions',
      models: [{ name: 'gemini-decision-2' }],
    };
    const rows = buildProviderRows({
      gemini: [],
      codex: [],
      claude: [],
      vertex: [],
      openai: [],
      decisions: [config],
      usageByProvider: new Map(),
    });
    await runProviderHealthCheckItem(rows, buildProviderHealthCheckItems(rows)[0]);
    expect(mocks.request).toHaveBeenCalledWith(
      expect.objectContaining({
        url: config.baseUrl,
        header: expect.objectContaining({ Authorization: 'Bearer local-token' }),
      })
    );
  });
  it('reports upstream errors instead of marking the provider healthy', async () => {
    mocks.request.mockResolvedValue({ statusCode: 401, body: { error: 'invalid key' } });
    const rows = buildProviderRows({
      gemini: [],
      codex: [],
      claude: [],
      vertex: [],
      openai: [],
      decisions: [{ protocol: 'openai', apiKey: 'key', models: [{ name: 'model' }] }],
      usageByProvider: new Map(),
    });
    expect(
      (await runProviderHealthCheckItem(rows, buildProviderHealthCheckItems(rows)[0])).status
    ).toBe('error');
  });
});

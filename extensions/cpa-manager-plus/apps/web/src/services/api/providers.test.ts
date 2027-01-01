import { beforeEach, describe, expect, it, vi } from 'vitest';

const { mocks } = vi.hoisted(() => ({
  mocks: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    patch: vi.fn(),
  },
}));

vi.mock('./client', () => ({
  apiClient: {
    get: mocks.get,
    post: mocks.post,
    put: mocks.put,
    patch: mocks.patch,
  },
}));

import { providersApi } from './providers';
import type { ProviderKeyConfig } from '@/types';

beforeEach(() => {
  mocks.get.mockReset();
  mocks.post.mockReset();
  mocks.put.mockReset();
  mocks.patch.mockReset();
});

describe('provider custom error retries', () => {
  const cases = [
    { section: 'codex-api-key', load: providersApi.getCodexConfigs, save: providersApi.updateCodexConfig },
    { section: 'claude-api-key', load: providersApi.getClaudeConfigs, save: providersApi.updateClaudeConfig },
    { section: 'gemini-api-key', load: providersApi.getGeminiKeys, save: providersApi.updateGeminiKey },
    { section: 'interactions-api-key', load: providersApi.getInteractionsKeys, save: providersApi.updateInteractionsKey },
    { section: 'vertex-api-key', load: providersApi.getVertexConfigs, save: providersApi.updateVertexConfig },
    ...(['xai', 'meta'] as const).map((kind) => ({
      section: `${kind}-api-key`,
      load: () => providersApi.getNativeProviderLimits(kind),
      save: (original: ProviderKeyConfig, value: ProviderKeyConfig) => providersApi.updateNativeProviderLimits(kind, original, value),
    })),
  ];
  it.each(cases)('isolates turn guard settings for $section', async ({ section, load, save }) => {
    const guard = { enabled: true, 'max-turns': 47, 'keep-recent-turns': 5, 'token-budget': 91000 };
    mocks.get.mockResolvedValue({ [section]: [{ 'api-key': 'a', 'turn-guard': guard }, { 'api-key': 'b' }] });
    const [first, other] = await load();
    expect(first.turnGuard).toEqual(guard);
    expect(other.turnGuard).toBeUndefined();
    await save(first, { ...first, turnGuard: { ...guard, enabled: false } });
    expect(mocks.patch.mock.calls[0][1].value['turn-guard']).toEqual({ ...guard, enabled: false });
  });

  it('preserves an omitted OpenAI turn guard on PUT and clears it explicitly on PATCH', async () => {
    const guard = { enabled: true, 'token-budget': 48000, 'fold-step': 5400 };
    const raw = { name: 'custom', 'base-url': 'https://custom.example', 'api-key-entries': [], 'turn-guard': guard };
    mocks.get.mockResolvedValue({ 'openai-compatibility': [raw] });
    const [first] = await providersApi.getOpenAIProviders();
    expect(first.turnGuard).toEqual(guard);
    await providersApi.saveOpenAIProviders([{ ...first, turnGuard: undefined }]);
    expect(mocks.put.mock.calls[0][1][0]['turn-guard']).toEqual(guard);
    await providersApi.updateOpenAIProvider('custom', 0, { ...first, turnGuard: null });
    expect(mocks.patch.mock.calls[0][1].value['turn-guard']).toBeNull();
  });

  it('round-trips the Codex stream interruption budget independently of HTTP retries', async () => {
    const rule = { status: 502, action: 'continue', 'retry-count': 10, 'stream-retry-count': 2 };
    mocks.get.mockResolvedValue({ 'codex-api-key': [{ 'api-key': 'key', 'request-scoped-errors': [rule] }] });
    const [record] = await providersApi.getCodexConfigs();
    expect(record.requestScopedErrors?.[0]).toMatchObject({ retryCount: 10, streamRetryCount: 2 });
    await providersApi.updateCodexConfig(record, record, 0);
    expect(mocks.patch.mock.calls[0][1].value['request-scoped-errors']).toEqual([rule]);
  });

  it.each(cases)('preserves status-only rules for $section', async ({ section, load, save }) => {
    const rule = { status: 401, action: 'stop', 'retry-count': 5, 'retry-interval-seconds': 1 };
    mocks.get.mockResolvedValue({ [section]: [{ 'api-key': 'key', 'request-scoped-errors': [rule] }] });
    const [record] = await load();
    expect(record.requestScopedErrors).toEqual([{ status: 401, action: 'stop', retryCount: 5, retryIntervalSeconds: 1 }]);
    await save(record, record);
    expect(mocks.patch).toHaveBeenLastCalledWith(`/${section}`, expect.objectContaining({ value: expect.objectContaining({ 'request-scoped-errors': [rule] }) }));
  });
  it.each(cases)('loads, saves and clears retry rules for $section', async ({ section, load, save }) => {
    const rawRule = { status: 503, match: ['busy'], 'match-regexr': ['overload.*'], action: 'continue', 'retry-count': 2, 'retry-interval-seconds': 3 };
    mocks.get.mockResolvedValue({ [section]: [{ 'api-key': 'key', 'request-scoped-errors': [rawRule] }] });
    const [record] = await load();
    expect(record.requestScopedErrors).toEqual([{ status: 503, match: ['busy'], matchRegexr: ['overload.*'], action: 'continue', retryCount: 2, retryIntervalSeconds: 3 }]);
    await save(record, record);
    expect(mocks.patch).toHaveBeenLastCalledWith(`/${section}`, expect.objectContaining({ value: expect.objectContaining({ 'request-scoped-errors': [rawRule] }) }));
    await save(record, { ...record, requestScopedErrors: [] });
    expect(mocks.patch).toHaveBeenLastCalledWith(`/${section}`, expect.objectContaining({ value: expect.objectContaining({ 'request-scoped-errors': [] }) }));
  });
});

describe('provider credential policies', () => {
  it('loads live disabled state without writing runtime status back as provider configuration', async () => {
    const status = { id: 'codex:disabled', disabled: true, 'status-message': 'automatically disabled after HTTP 503' };
    const raw = { 'api-key': 'key', 'auth-index': 'index', 'credential-status': status };
    mocks.get.mockResolvedValue({ 'codex-api-key': [raw] });
    const [record] = await providersApi.getCodexConfigs();
    expect(record.credentialStatus).toEqual({ id: status.id, disabled: true, statusMessage: status['status-message'] });
    await providersApi.updateCodexConfig(record, { ...record, priority: 2 });
    expect(mocks.patch.mock.calls[0][1].value).not.toHaveProperty('credential-status');
    await providersApi.saveCodexConfigs([{ ...record, priority: 3 }]);
    const saved = mocks.put.mock.calls[0][1][0];
    expect(saved).not.toHaveProperty('credential-status');
    expect(saved).not.toHaveProperty('credentialStatus');
  });

  it.each([[true, false], [false, true], [false, false], [true, true]])(
    'round-trips independent cooldown=%s and disable=%s switches',
    async (cooldown, disable) => {
      const policy = { 'cooldown-enabled': cooldown, 'disable-enabled': disable, 'cooldown-status-codes': [418], 'disable-status-codes': [403], 'cooldown-seconds': 90 };
      mocks.get.mockResolvedValueOnce({ 'codex-api-key': [{ 'api-key': 'key', 'error-policy': policy }] });
      const [record] = await providersApi.getCodexConfigs();
      expect(record.errorPolicy).toEqual(policy);
      await providersApi.updateCodexConfig(record, record);
      expect(mocks.patch).toHaveBeenCalledWith('/codex-api-key', expect.objectContaining({ value: expect.objectContaining({ 'error-policy': policy }) }));
    }
  );
  it('round-trips forced Codex tiers and explicit empty status lists', async () => {
    const policy = { 'cooldown-status-codes': [], 'disable-status-codes': [], 'cooldown-seconds': 75 };
    mocks.get.mockResolvedValueOnce({ 'codex-api-key': [{ 'api-key': 'key', 'force-fast': true, 'force-ultrafast': true, 'error-policy': policy }] });
    const [record] = await providersApi.getCodexConfigs();
    expect(record).toMatchObject({ forceFast: true, forceUltrafast: true, errorPolicy: policy });
    await providersApi.updateCodexConfig(record, { ...record, forceFast: false, forceUltrafast: false, errorPolicy: null });
    expect(mocks.patch).toHaveBeenCalledWith('/codex-api-key', expect.objectContaining({ value: expect.objectContaining({ 'force-fast': false, 'force-ultrafast': false, 'error-policy': null }) }));
  });

  it('keeps separate OpenAI provider and key policies', async () => {
    const keyPolicy = { 'disable-status-codes': [], 'cooldown-status-codes': [503] };
    mocks.get.mockResolvedValueOnce({ 'openai-compatibility': [{ name: 'test', 'base-url': 'https://example.com', 'error-policy': {}, 'api-key-entries': [{ 'api-key': 'key', 'error-policy': keyPolicy }] }] });
    const [record] = await providersApi.getOpenAIProviders();
    expect(record.errorPolicy).toEqual({});
    expect(record.apiKeyEntries[0].errorPolicy).toEqual(keyPolicy);
    await providersApi.updateOpenAIProvider(record.name, 0, record);
    expect(mocks.patch).toHaveBeenCalledWith('/openai-compatibility', expect.objectContaining({ value: expect.objectContaining({ 'error-policy': {}, 'api-key-entries': [expect.objectContaining({ 'error-policy': keyPolicy })] }) }));
  });
});

describe('providersApi request limits', () => {
  it('loads limits and explicitly resets them through record updates', async () => {
    mocks.get.mockResolvedValueOnce({ 'codex-api-key': [{ 'api-key': 'limited', 'base-url': 'https://example.com', 'concurrency-limit': 2, 'rpm-limit': 30 }] });
    const [record] = await providersApi.getCodexConfigs();
    expect(record).toMatchObject({ concurrencyLimit: 2, rpmLimit: 30 });
    await providersApi.updateCodexConfig(record, { ...record, concurrencyLimit: 0, rpmLimit: 0 });
    expect(mocks.patch).toHaveBeenCalledWith('/codex-api-key', expect.objectContaining({ value: expect.objectContaining({ 'concurrency-limit': 0, 'rpm-limit': 0 }) }));
  });

  it('preserves omitted limits during a full-list save', async () => {
    mocks.get.mockResolvedValueOnce({ 'codex-api-key': [{ 'api-key': 'limited', 'concurrency-limit': 2, 'rpm-limit': 30 }] });
    await providersApi.saveCodexConfigs([{ apiKey: 'limited', priority: 4 }]);
    expect(mocks.put).toHaveBeenCalledWith('/codex-api-key', [expect.objectContaining({ 'concurrency-limit': 2, 'rpm-limit': 30, priority: 4 })]);
  });
});

describe('Codex encrypted history recovery', () => {
  const route = { 'api-key': 'first', 'base-url': 'https://relay.example', 'alpha-search': true };
  const other = { ...route, 'api-key': 'second', 'encrypted-history-recovery': true };

  it('includes the opt-in setting on create', async () => {
    await providersApi.createCodexConfig({ apiKey: 'test', encryptedHistoryRecovery: true });
    expect(mocks.post).toHaveBeenCalledWith('/codex-api-key', expect.objectContaining({
      'encrypted-history-recovery': true,
    }));
  });

  it.each([false, true])('persists the toggle from %s and reloads the selected key', async (initial) => {
    const raw = { ...route, 'auth-index': 'id-1', 'encrypted-history-recovery': initial };
    mocks.get.mockResolvedValueOnce({ 'codex-api-key': [raw, other] });
    const [original] = await providersApi.getCodexConfigs();
    expect(original.encryptedHistoryRecovery).toBe(initial);
    const changedOther = { ...other, priority: 9 };
    mocks.get.mockResolvedValueOnce({ 'codex-api-key': [raw, changedOther] });
    await providersApi.updateCodexConfig(original, { ...original, encryptedHistoryRecovery: !initial, name: 'updated' }, 0);
    expect(mocks.patch).not.toHaveBeenCalled();
    expect(mocks.put).toHaveBeenCalledWith('/codex-api-key', [
      { ...route, name: 'updated', 'encrypted-history-recovery': !initial }, changedOther,
    ]);
    mocks.get.mockResolvedValueOnce({ 'codex-api-key': mocks.put.mock.calls[0][1] });
    const [reloaded] = await providersApi.getCodexConfigs();
    expect(reloaded.encryptedHistoryRecovery).toBe(!initial);
  });

  it('refuses to overwrite a replaced provider', async () => {
    mocks.get.mockResolvedValueOnce({ 'codex-api-key': [other] });
    const original = { apiKey: 'first', baseUrl: route['base-url'] };
    await expect(providersApi.updateCodexConfig(original, { ...original, encryptedHistoryRecovery: true }, 0)).rejects.toThrow('refresh');
    expect(mocks.put).not.toHaveBeenCalled();
  });
});

describe('providersApi auth-index preservation', () => {
  it('sends the original record index when updating a duplicate identity', async () => {
    const original: ProviderKeyConfig = {
      apiKey: 'same-key',
      baseUrl: 'https://same.example',
      authIndex: 'shared-auth',
    };
    await providersApi.updateCodexConfig(original, { ...original, name: 'second' }, 1);

    expect(mocks.patch).toHaveBeenCalledWith(
      '/codex-api-key',
      expect.objectContaining({ index: 1, 'match-auth-index': 'shared-auth' })
    );
  });

  it('normalizes provider remark names from management responses', async () => {
    mocks.get
      .mockResolvedValueOnce({
        'gemini-api-key': [{ name: '  Gemini primary  ', 'api-key': 'gemini-1' }],
      })
      .mockResolvedValueOnce({
        'codex-api-key': [{ name: '  Codex backup  ', 'api-key': 'codex-1' }],
      });

    await expect(providersApi.getGeminiKeys()).resolves.toEqual([
      expect.objectContaining({ name: 'Gemini primary', apiKey: 'gemini-1' }),
    ]);
    await expect(providersApi.getCodexConfigs()).resolves.toEqual([
      expect.objectContaining({ name: 'Codex backup', apiKey: 'codex-1' }),
    ]);
  });

  it('continues bounded provider pages returned by the management API', async () => {
    mocks.get
      .mockResolvedValueOnce({
        'gemini-api-key': [{ 'api-key': 'gemini-1' }],
        page: 1,
        page_size: 1,
        total_pages: 2,
        has_more: true,
      })
      .mockResolvedValueOnce({
        'gemini-api-key': [{ 'api-key': 'gemini-2' }],
        page: 2,
        page_size: 1,
        total_pages: 2,
        has_more: false,
      });

    await expect(providersApi.getGeminiKeys()).resolves.toEqual([
      expect.objectContaining({ apiKey: 'gemini-1' }),
      expect.objectContaining({ apiKey: 'gemini-2' }),
    ]);
    expect(mocks.get).toHaveBeenNthCalledWith(1, '/gemini-api-key');
    expect(mocks.get).toHaveBeenNthCalledWith(2, '/gemini-api-key', {
      params: { page: 2, page_size: 1 },
    });
  });

  it('loads and saves native Interactions API keys through their management endpoint', async () => {
    mocks.get.mockResolvedValueOnce({
      'interactions-api-key': [
        {
          'api-key': 'interactions-key',
          prefix: 'native',
          'base-url': 'https://generativelanguage.googleapis.com',
          'disable-cooling': true,
        },
      ],
    });

    await expect(providersApi.getInteractionsKeys()).resolves.toEqual([
      expect.objectContaining({
        apiKey: 'interactions-key',
        prefix: 'native',
        disableCooling: true,
      }),
    ]);

    mocks.get.mockResolvedValueOnce({ 'interactions-api-key': [] });
    mocks.put.mockResolvedValue({});
    await providersApi.saveInteractionsKeys([
      {
        apiKey: 'interactions-key',
        authIndex: 'runtime-only-index',
        prefix: 'native',
        disableCooling: true,
      },
    ]);

    expect(mocks.put).toHaveBeenCalledWith('/interactions-api-key', [
      {
        'api-key': 'interactions-key',
        prefix: 'native',
        'disable-cooling': true,
      },
    ]);
  });

  it('rejects auth-index-only Gemini-compatible provider entries', async () => {
    await expect(
      providersApi.saveInteractionsKeys([
        {
          apiKey: '',
          authIndex: 'runtime-only-index',
        },
      ])
    ).rejects.toThrow('API key is required for Gemini and Interactions providers');

    expect(mocks.get).not.toHaveBeenCalled();
    expect(mocks.put).not.toHaveBeenCalled();
  });

  it('serializes auth-index-only provider keys and preserves unknown raw fields', async () => {
    mocks.get.mockResolvedValue({
      'codex-api-key': [
        {
          'auth-index': 'auth-1',
          'api-key': 'old-key',
          'base-url': 'https://old.example.com/v1',
          'raw-field': 'keep',
          models: [{ name: 'old-model', 'raw-model-field': true }],
        },
      ],
    });
    mocks.put.mockResolvedValue({});

    await providersApi.saveCodexConfigs([
      {
        apiKey: '',
        authIndex: 'auth-1',
        baseUrl: 'https://new.example.com/v1',
        models: [{ name: 'new-model', alias: 'alias' }],
      },
    ]);

    expect(mocks.put).toHaveBeenCalledWith('/codex-api-key', [
      {
        'raw-field': 'keep',
        'auth-index': 'auth-1',
        'base-url': 'https://new.example.com/v1',
        models: [{ name: 'new-model', alias: 'alias', 'raw-model-field': true }],
      },
    ]);
  });

  it('serializes OpenAI auth-index entries and preserves raw provider fields', async () => {
    mocks.get.mockResolvedValue({
      'openai-compatibility': [
        {
          name: 'openai-compatible',
          'base-url': 'https://api.example.com/v1',
          'api-key-entries': [
            {
              'auth-index': 'auth-2',
              'api-key': 'old-key',
              'raw-entry-field': 'keep-entry',
            },
          ],
          'raw-provider-field': 'keep-provider',
        },
      ],
    });
    mocks.put.mockResolvedValue({});

    await providersApi.saveOpenAIProviders([
      {
        name: 'openai-compatible',
        baseUrl: 'https://api.example.com/v1',
        apiKeyEntries: [{ apiKey: '', authIndex: 'auth-2' }],
      },
    ]);

    expect(mocks.put).toHaveBeenCalledWith('/openai-compatibility', [
      {
        'raw-provider-field': 'keep-provider',
        name: 'openai-compatible',
        'base-url': 'https://api.example.com/v1',
        'api-key-entries': [{ 'raw-entry-field': 'keep-entry', 'auth-index': 'auth-2' }],
      },
    ]);
  });

  it('falls back to serialized payload when the raw provider page cannot be loaded', async () => {
    mocks.get.mockRejectedValue(new Error('forbidden'));
    mocks.put.mockResolvedValue({});

    await providersApi.saveGeminiKeys([{ apiKey: 'gemini-key', authIndex: 'runtime-only-index' }]);

    expect(mocks.put).toHaveBeenCalledWith('/gemini-api-key', [{ 'api-key': 'gemini-key' }]);
  });
});

describe('providersApi v1.16 provider fields', () => {
  it('normalizes OpenAI model image/thinking and provider disable-cooling fields', async () => {
    mocks.get.mockResolvedValue({
      'openai-compatibility': [
        {
          name: 'openai-compatible',
          'base-url': 'https://api.example.com/v1',
          'disable-cooling': true,
          'nim-compat': true,
          models: [
            {
              name: 'gpt-image',
              image: true,
              thinking: { effort: 'high' },
            },
          ],
        },
      ],
    });

    const providers = await providersApi.getOpenAIProviders();

    expect(providers[0]).toMatchObject({
      name: 'openai-compatible',
      disableCooling: true,
      nimCompat: true,
      models: [{ name: 'gpt-image', image: true, thinking: { effort: 'high' } }],
    });
  });

  it('defaults missing OpenAI disable-cooling without downloading full config', async () => {
    mocks.get.mockResolvedValue({
      'openai-compatibility': [
        {
          name: 'openai-compatible',
          'base-url': 'https://api.example.com/v1',
          'api-key-entries': [],
        },
      ],
    });

    const providers = await providersApi.getOpenAIProviders();

    expect(providers[0]).toMatchObject({
      name: 'openai-compatible',
      disableCooling: false,
      nimCompat: false,
    });
    expect(mocks.get).toHaveBeenCalledTimes(1);
    expect(mocks.get).toHaveBeenCalledWith('/openai-compatibility');
  });

  it('serializes custom request-scoped error rules for OpenAI-compatible providers', async () => {
    mocks.get.mockResolvedValueOnce({ 'openai-compatibility': [] });
    mocks.put.mockResolvedValue({});

    await providersApi.saveOpenAIProviders([
      {
        name: 'openai-compatible',
        baseUrl: 'https://api.example.com/v1',
        apiKeyEntries: [],
        requestScopedErrors: [
          {
            status: 429,
            match: ['quota exhausted'],
            matchRegexr: ['weekly.*limit'],
            action: 'stop-and-cooldown',
            retryCount: 2,
            retryIntervalSeconds: 3,
          },
        ],
      },
    ]);

    expect(mocks.put).toHaveBeenLastCalledWith('/openai-compatibility', [
      {
        name: 'openai-compatible',
        'base-url': 'https://api.example.com/v1',
        'api-key-entries': [],
        'request-scoped-errors': [
          {
            status: 429,
            match: ['quota exhausted'],
            'match-regexr': ['weekly.*limit'],
            action: 'stop-and-cooldown',
            'retry-count': 2,
            'retry-interval-seconds': 3,
          },
        ],
      },
    ]);
  });

  it('serializes Claude disable-cooling, cch signing, cloak cache, and model metadata', async () => {
    mocks.get.mockResolvedValue({
      'claude-api-key': [
        {
          'auth-index': 'auth-4',
          'raw-field': 'keep',
          cloak: { 'raw-cloak-field': 'keep-cloak' },
          models: [{ name: 'claude-sonnet', 'raw-model-field': true }],
        },
      ],
    });
    mocks.put.mockResolvedValue({});

    await providersApi.saveClaudeConfigs([
      {
        apiKey: '',
        authIndex: 'auth-4',
        disableCooling: true,
        experimentalCchSigning: true,
        rebuildMidSystemMessage: true,
        cloak: { mode: 'auto', cacheUserId: true },
        models: [
          {
            name: 'claude-sonnet',
            alias: 'sonnet',
            image: true,
            forceMapping: true,
            thinking: { budget_tokens: 1024 },
          },
        ],
      },
    ]);

    expect(mocks.put).toHaveBeenCalledWith('/claude-api-key', [
      {
        'raw-field': 'keep',
        'auth-index': 'auth-4',
        'disable-cooling': true,
        'experimental-cch-signing': true,
        'rebuild-mid-system-message': true,
        cloak: {
          'raw-cloak-field': 'keep-cloak',
          mode: 'auto',
          'cache-user-id': true,
        },
        models: [
          {
            'raw-model-field': true,
            name: 'claude-sonnet',
            alias: 'sonnet',
            image: true,
            'force-mapping': true,
            thinking: { budget_tokens: 1024 },
          },
        ],
      },
    ]);
  });

  it('serializes Gemini key disable-cooling and OpenAI provider model metadata', async () => {
    mocks.get.mockResolvedValueOnce({ 'gemini-api-key': [] });
    mocks.put.mockResolvedValue({});

    await providersApi.saveGeminiKeys([{ apiKey: 'gemini-key', disableCooling: true }]);

    expect(mocks.put).toHaveBeenLastCalledWith('/gemini-api-key', [
      { 'api-key': 'gemini-key', 'disable-cooling': true },
    ]);

    mocks.get.mockResolvedValueOnce({ 'openai-compatibility': [] });

    await providersApi.saveOpenAIProviders([
      {
        name: 'openai-compatible',
        baseUrl: 'https://api.example.com/v1',
        disableCooling: true,
        nimCompat: true,
        apiKeyEntries: [],
        models: [
          {
            name: 'gpt-image',
            image: true,
            forceMapping: true,
            inputModalities: ['text', 'image'],
            outputModalities: ['image'],
            thinking: { mode: 'auto' },
          },
        ],
      },
    ]);

    expect(mocks.put).toHaveBeenLastCalledWith('/openai-compatibility', [
      {
        name: 'openai-compatible',
        'base-url': 'https://api.example.com/v1',
        'api-key-entries': [],
        'disable-cooling': true,
        'nim-compat': true,
        models: [
          {
            name: 'gpt-image',
            image: true,
            'force-mapping': true,
            'input-modalities': ['text', 'image'],
            'output-modalities': ['image'],
            thinking: { mode: 'auto' },
          },
        ],
      },
    ]);
  });

  it('preserves raw provider fields when section payloads omit them', async () => {
    mocks.put.mockResolvedValue({});

    mocks.get.mockResolvedValueOnce({
      'gemini-api-key': [
        {
          'api-key': 'gemini-key',
          'disable-cooling': true,
          models: [{ name: 'gemini-model', image: true, thinking: { mode: 'auto' } }],
        },
      ],
    });

    await providersApi.saveGeminiKeys([
      {
        apiKey: 'gemini-key',
        models: [{ name: 'gemini-model', alias: 'gemini-alias' }],
      },
    ]);

    expect(mocks.put).toHaveBeenLastCalledWith('/gemini-api-key', [
      {
        'api-key': 'gemini-key',
        'disable-cooling': true,
        models: [
          {
            name: 'gemini-model',
            alias: 'gemini-alias',
            image: true,
            thinking: { mode: 'auto' },
          },
        ],
      },
    ]);

    mocks.get.mockResolvedValueOnce({
      'codex-api-key': [
        {
          'auth-index': 'codex-auth',
          'disable-cooling': true,
          models: [{ name: 'codex-model', image: true, thinking: { budget_tokens: 2048 } }],
        },
      ],
    });

    await providersApi.saveCodexConfigs([
      {
        apiKey: '',
        authIndex: 'codex-auth',
        models: [{ name: 'codex-model', alias: 'codex-alias' }],
      },
    ]);

    expect(mocks.put).toHaveBeenLastCalledWith('/codex-api-key', [
      {
        'auth-index': 'codex-auth',
        'disable-cooling': true,
        models: [
          {
            name: 'codex-model',
            alias: 'codex-alias',
            image: true,
            thinking: { budget_tokens: 2048 },
          },
        ],
      },
    ]);

    mocks.get.mockResolvedValueOnce({
      'claude-api-key': [
        {
          'auth-index': 'claude-auth',
          'disable-cooling': true,
          'experimental-cch-signing': true,
          cloak: { mode: 'auto', 'cache-user-id': true },
          models: [{ name: 'claude-model', image: true, thinking: { enabled: true } }],
        },
      ],
    });

    await providersApi.saveClaudeConfigs([
      {
        apiKey: '',
        authIndex: 'claude-auth',
        cloak: { mode: 'always' },
        models: [{ name: 'claude-model', alias: 'claude-alias' }],
      },
    ]);

    expect(mocks.put).toHaveBeenLastCalledWith('/claude-api-key', [
      {
        'auth-index': 'claude-auth',
        'disable-cooling': true,
        'experimental-cch-signing': true,
        cloak: { mode: 'always', 'cache-user-id': true },
        models: [
          {
            name: 'claude-model',
            alias: 'claude-alias',
            image: true,
            thinking: { enabled: true },
          },
        ],
      },
    ]);

    mocks.get.mockResolvedValueOnce({
      'openai-compatibility': [
        {
          name: 'openai-compatible',
          'base-url': 'https://api.example.com/v1',
          'api-key-entries': [],
          'disable-cooling': true,
          'nim-compat': true,
          models: [
            {
              name: 'openai-model',
              image: true,
              'force-mapping': true,
              'input-modalities': ['text', 'image'],
              'output-modalities': ['text'],
              thinking: { effort: 'medium' },
            },
          ],
        },
      ],
    });

    await providersApi.saveOpenAIProviders([
      {
        name: 'openai-compatible',
        baseUrl: 'https://api.example.com/v1',
        apiKeyEntries: [],
        models: [{ name: 'openai-model', alias: 'openai-alias' }],
      },
    ]);

    expect(mocks.put).toHaveBeenLastCalledWith('/openai-compatibility', [
      {
        name: 'openai-compatible',
        'base-url': 'https://api.example.com/v1',
        'api-key-entries': [],
        'disable-cooling': true,
        'nim-compat': true,
        models: [
          {
            name: 'openai-model',
            alias: 'openai-alias',
            image: true,
            'force-mapping': true,
            'input-modalities': ['text', 'image'],
            'output-modalities': ['text'],
            thinking: { effort: 'medium' },
          },
        ],
      },
    ]);
  });

  it('lets explicit empty modality arrays clear preserved raw values', async () => {
    mocks.get.mockResolvedValueOnce({
      'openai-compatibility': [
        {
          name: 'openai-compatible',
          'base-url': 'https://api.example.com/v1',
          'api-key-entries': [{ 'api-key': 'test-key' }],
          models: [
            {
              name: 'openai-model',
              'input-modalities': ['text', 'image'],
              'output-modalities': ['image'],
            },
          ],
        },
      ],
    });
    mocks.put.mockResolvedValue({});

    await providersApi.saveOpenAIProviders([
      {
        name: 'openai-compatible',
        baseUrl: 'https://api.example.com/v1',
        apiKeyEntries: [{ apiKey: 'test-key' }],
        models: [
          {
            name: 'openai-model',
            inputModalities: [],
            outputModalities: [],
          },
        ],
      },
    ]);

    expect(mocks.put).toHaveBeenCalledWith('/openai-compatibility', [
      {
        name: 'openai-compatible',
        'base-url': 'https://api.example.com/v1',
        'api-key-entries': [{ 'api-key': 'test-key' }],
        models: [
          {
            name: 'openai-model',
            'input-modalities': [],
            'output-modalities': [],
          },
        ],
      },
    ]);
  });

  it('lets explicit false values override preserved raw booleans', async () => {
    mocks.get.mockResolvedValueOnce({
      'openai-compatibility': [
        {
          name: 'openai-compatible',
          'base-url': 'https://api.example.com/v1',
          'api-key-entries': [],
          'disable-cooling': true,
          'nim-compat': true,
        },
      ],
    });
    mocks.put.mockResolvedValue({});

    await providersApi.saveOpenAIProviders([
      {
        name: 'openai-compatible',
        baseUrl: 'https://api.example.com/v1',
        apiKeyEntries: [],
        disableCooling: false,
        nimCompat: false,
      },
    ]);

    expect(mocks.put).toHaveBeenLastCalledWith('/openai-compatibility', [
      {
        name: 'openai-compatible',
        'base-url': 'https://api.example.com/v1',
        'api-key-entries': [],
        'disable-cooling': false,
        'nim-compat': false,
      },
    ]);
  });

  it('preserves model metadata by index when model names change', async () => {
    mocks.get.mockResolvedValueOnce({
      'openai-compatibility': [
        {
          name: 'openai-compatible',
          'base-url': 'https://api.example.com/v1',
          'api-key-entries': [],
          models: [
            {
              name: 'old-model',
              image: true,
              thinking: { effort: 'high' },
            },
          ],
        },
      ],
    });
    mocks.put.mockResolvedValue({});

    await providersApi.saveOpenAIProviders([
      {
        name: 'openai-compatible',
        baseUrl: 'https://api.example.com/v1',
        apiKeyEntries: [],
        models: [{ name: 'new-model', alias: 'new-alias' }],
      },
    ]);

    expect(mocks.put).toHaveBeenLastCalledWith('/openai-compatibility', [
      {
        name: 'openai-compatible',
        'base-url': 'https://api.example.com/v1',
        'api-key-entries': [],
        models: [
          {
            name: 'new-model',
            alias: 'new-alias',
            image: true,
            thinking: { effort: 'high' },
          },
        ],
      },
    ]);
  });
});

describe('providersApi record-level provider mutations', () => {
  it('loads, patches and clears per-provider Codex cloaking without flattening inheritance', async () => {
    mocks.get.mockResolvedValueOnce({ 'codex-api-key': [
      { 'api-key': 'a', 'codex-cloaking': false },
      { 'api-key': 'b', 'codex-cloaking': true },
      { 'api-key': 'c' },
    ] });
    const configs = await providersApi.getCodexConfigs();
    expect(configs.map((entry) => entry.codexCloaking)).toEqual([false, true, undefined]);
    for (const policy of [false, true, undefined]) {
      await providersApi.updateCodexConfig(configs[0], { ...configs[0], codexCloaking: policy });
      expect(mocks.patch).toHaveBeenLastCalledWith('/codex-api-key', expect.objectContaining({
        match: 'a', value: expect.objectContaining({ 'codex-cloaking': policy ?? null }),
      }));
    }
  });

  it('creates one Gemini record without downloading or replacing the provider list', async () => {
    mocks.post.mockResolvedValue({});

    await providersApi.createGeminiKey({ name: '  Primary  ', apiKey: 'new-key' });

    expect(mocks.post).toHaveBeenCalledWith('/gemini-api-key', {
      name: 'Primary',
      'api-key': 'new-key',
    });
    expect(mocks.get).not.toHaveBeenCalled();
    expect(mocks.put).not.toHaveBeenCalled();
  });

  it('patches only the matching auth-index record without replacing unrelated records', async () => {
    mocks.patch.mockResolvedValue({});

    await providersApi.updateCodexConfig(
      { apiKey: '', authIndex: 'auth-1', baseUrl: 'https://codex.example/v1' },
      {
        apiKey: '',
        authIndex: 'auth-1',
        baseUrl: 'https://codex.example/v1',
        name: '  Backup  ',
        prefix: 'updated',
      }
    );

    expect(mocks.patch).toHaveBeenCalledWith('/codex-api-key', {
      match: '',
      'match-base-url': 'https://codex.example/v1',
      'match-auth-index': 'auth-1',
      value: expect.objectContaining({
        'auth-index': 'auth-1',
        name: 'Backup',
        prefix: 'updated',
        'base-url': 'https://codex.example/v1',
      }),
    });
    expect(mocks.get).not.toHaveBeenCalled();
    expect(mocks.put).not.toHaveBeenCalled();
  });

  it('propagates a record-level conflict without a fallback full-list write', async () => {
    mocks.patch.mockRejectedValueOnce(new Error('item not found'));

    await expect(
      providersApi.updateInteractionsKey({ apiKey: 'removed' }, { apiKey: 'updated' })
    ).rejects.toThrow('item not found');
    expect(mocks.get).not.toHaveBeenCalled();
    expect(mocks.put).not.toHaveBeenCalled();
  });

  it('patches OpenAI by original name without an index-sensitive full-list write', async () => {
    mocks.patch.mockResolvedValue({});

    await providersApi.updateOpenAIProvider('target', 0, {
      name: 'renamed',
      baseUrl: 'https://new.example/v1',
      apiKeyEntries: [],
    });

    expect(mocks.patch).toHaveBeenCalledWith('/openai-compatibility', {
      name: 'target',
      value: expect.objectContaining({
        name: 'renamed',
        'base-url': 'https://new.example/v1',
        'api-key-entries': [],
      }),
    });
    expect(mocks.get).not.toHaveBeenCalled();
    expect(mocks.put).not.toHaveBeenCalled();
  });
});

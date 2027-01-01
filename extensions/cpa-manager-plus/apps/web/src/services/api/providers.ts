/**
 * AI provider API.
 */

import { apiClient } from './client';
import {
  normalizeDecisionsKeyConfig,
  normalizeGeminiKeyConfig,
  normalizeOpenAIProvider,
  normalizeProviderKeyConfig,
} from './transformers';
import type {
  DecisionsKeyConfig,
  GeminiKeyConfig,
  OpenAIProviderConfig,
  ProviderKeyConfig,
  ApiKeyEntry,
  ModelAlias,
  RequestLimits,
} from '@/types';

const serializeHeaders = (headers?: Record<string, string>) =>
  headers && Object.keys(headers).length ? headers : undefined;

const isRecord = (value: unknown): value is Record<string, unknown> =>
  value !== null && typeof value === 'object' && !Array.isArray(value);

const CREDENTIAL_STATUS_FIELDS = ['credential-status', 'credentialStatus'] as const;
const AUTH_INDEX_FIELDS = ['auth-index', 'authIndex', 'auth_index'] as const;
const DISABLE_COOLING_FIELDS = ['disable-cooling', 'disableCooling', 'disable_cooling'] as const;
const NIM_COMPAT_FIELDS = ['nim-compat', 'nimCompat', 'nim_compat'] as const;

const TURN_GUARD_FIELDS = ['turn-guard', 'turnGuard', 'turn_guard'] as const;
const REQUEST_LIMIT_FIELDS = [...TURN_GUARD_FIELDS, 'error-policy', 'errorPolicy', 'error_policy', 'force-fast', 'forceFast', 'force_fast', 'force-ultrafast', 'forceUltrafast', 'force_ultrafast', 'concurrency-limit', 'concurrencyLimit', 'concurrency_limit', 'rpm-limit', 'rpmLimit', 'rpm_limit'] as const;

const REQUEST_SCOPED_ERROR_FIELDS = ['request-scoped-errors', 'requestScopedErrors', 'request_scoped_errors'] as const;

const COMMON_PROVIDER_KEY_FIELDS = [
  ...REQUEST_SCOPED_ERROR_FIELDS,
  ...CREDENTIAL_STATUS_FIELDS,
  ...REQUEST_LIMIT_FIELDS,
  'name',
  'api-key',
  'apiKey',
  ...AUTH_INDEX_FIELDS,
  'priority',
  'prefix',
  'base-url',
  'baseUrl',
  'base_url',
  'websockets',
  'proxy-url',
  'proxyUrl',
  'proxy_url',
  'headers',
  'models',
  'excluded-models',
  'excludedModels',
  'excluded_models',
] as const;

const COOLING_PROVIDER_KEY_FIELDS = [
  ...COMMON_PROVIDER_KEY_FIELDS,
  ...DISABLE_COOLING_FIELDS,
] as const;
const CODEX_KEY_FIELDS = [...COOLING_PROVIDER_KEY_FIELDS, 'websockets', 'codex-cloaking', 'codexCloaking', 'codex_cloaking'] as const;
const CLAUDE_KEY_FIELDS = [
  ...COOLING_PROVIDER_KEY_FIELDS,
  'cloak',
  'experimental-cch-signing',
  'experimentalCchSigning',
  'experimental_cch_signing',
  'rebuild-mid-system-message',
  'rebuildMidSystemMessage',
  'rebuild_mid_system_message',
] as const;
const GEMINI_KEY_FIELDS = COOLING_PROVIDER_KEY_FIELDS;
const VERTEX_KEY_FIELDS = COMMON_PROVIDER_KEY_FIELDS;

const OPENAI_PROVIDER_FIELDS = [
  ...CREDENTIAL_STATUS_FIELDS,
  ...REQUEST_LIMIT_FIELDS,
  'name',
  'priority',
  'disabled',
  'prefix',
  'base-url',
  'baseUrl',
  'base_url',
  'api-key-entries',
  'apiKeyEntries',
  'api_key_entries',
  'api-keys',
  'apiKeys',
  'api_keys',
  ...AUTH_INDEX_FIELDS,
  'headers',
  'models',
  'test-model',
  'testModel',
  'test_model',
  'disable-cooling',
  'disableCooling',
  'disable_cooling',
  ...NIM_COMPAT_FIELDS,
  'request-scoped-errors',
  'requestScopedErrors',
  'request_scoped_errors',
] as const;

const MODEL_ALIAS_FIELDS = [
  'name',
  'id',
  'model',
  'alias',
  'display_name',
  'displayName',
  'priority',
  'test-model',
  'testModel',
  'test_model',
  'image',
  'force-mapping',
  'forceMapping',
  'force_mapping',
  'input-modalities',
  'inputModalities',
  'input_modalities',
  'output-modalities',
  'outputModalities',
  'output_modalities',
  'thinking',
] as const;

const API_KEY_ENTRY_FIELDS = [
  ...CREDENTIAL_STATUS_FIELDS,
  'api-key',
  'apiKey',
  'key',
  ...AUTH_INDEX_FIELDS,
  'proxy-url',
  'proxyUrl',
  'proxy_url',
  'headers',
] as const;

const CLOAK_FIELDS = [
  'mode',
  'strict-mode',
  'strictMode',
  'strict_mode',
  'sensitive-words',
  'sensitiveWords',
  'sensitive_words',
  'cache-user-id',
  'cacheUserId',
  'cache_user_id',
] as const;

const getStringField = (record: Record<string, unknown>, keys: readonly string[]) => {
  for (const key of keys) {
    const value = record[key];
    if (value === undefined || value === null) continue;
    const text = String(value).trim();
    if (text) return text;
  }
  return '';
};

const providerKeyIdentity = (record: Record<string, unknown>) => {
  const authIndex = getStringField(record, AUTH_INDEX_FIELDS);
  if (authIndex) return `auth-index\u0000${authIndex}`;
  const apiKey = getStringField(record, ['api-key', 'apiKey']);
  if (!apiKey) return '';
  const baseUrl = getStringField(record, ['base-url', 'baseUrl', 'base_url']);
  return `${apiKey}\u0000${baseUrl}`;
};

const openAIProviderIdentity = (record: Record<string, unknown>) =>
  getStringField(record, ['name', 'id']);

const modelIdentity = (record: Record<string, unknown>) =>
  getStringField(record, ['name', 'id', 'model']);

const apiKeyEntryIdentity = (record: Record<string, unknown>) =>
  getStringField(record, AUTH_INDEX_FIELDS) || getStringField(record, ['api-key', 'apiKey', 'key']);

const cloneWithoutKnownFields = (
  raw: unknown,
  knownFields: readonly string[]
): Record<string, unknown> => {
  const next: Record<string, unknown> = isRecord(raw) ? { ...raw } : {};
  knownFields.forEach((field) => {
    delete next[field];
  });
  return next;
};

const mergeKnownFields = (
  raw: unknown,
  payload: Record<string, unknown>,
  knownFields: readonly string[]
) => {
  const next = cloneWithoutKnownFields(raw, knownFields);
  Object.entries(payload).forEach(([key, value]) => {
    if (value !== undefined) {
      next[key] = value;
    }
  });
  return next;
};

const hasDefinedField = (record: Record<string, unknown>, fields: readonly string[]) =>
  fields.some((field) => record[field] !== undefined);

const preserveOmittedRawField = (
  raw: unknown,
  payload: Record<string, unknown>,
  next: Record<string, unknown>,
  fields: readonly string[]
) => {
  if (!isRecord(raw) || hasDefinedField(payload, fields)) return;
  const rawField = fields.find((field) => raw[field] !== undefined);
  if (rawField) {
    next[rawField] = raw[rawField];
  }
};

const findRawRecord = (
  rawRecords: Array<Record<string, unknown> | undefined>,
  usedIndexes: Set<number>,
  payload: Record<string, unknown>,
  index: number,
  getIdentity: (record: Record<string, unknown>) => string
) => {
  const identity = getIdentity(payload);
  if (identity) {
    for (let i = 0; i < rawRecords.length; i += 1) {
      const candidate = rawRecords[i];
      if (!candidate || usedIndexes.has(i)) continue;
      if (getIdentity(candidate) === identity) {
        usedIndexes.add(i);
        return candidate;
      }
    }
  }

  const fallback = rawRecords[index];
  if (fallback && !usedIndexes.has(index)) {
    usedIndexes.add(index);
    return fallback;
  }

  return undefined;
};

const mergeKnownRecordList = (
  rawItems: unknown,
  payloadItems: Record<string, unknown>[],
  knownFields: readonly string[],
  getIdentity: (record: Record<string, unknown>) => string
) => {
  const rawRecords = Array.isArray(rawItems)
    ? rawItems.map((item) => (isRecord(item) ? item : undefined))
    : [];
  const usedIndexes = new Set<number>();

  return payloadItems.map((payload, index) => {
    const raw = findRawRecord(rawRecords, usedIndexes, payload, index, getIdentity);
    return mergeKnownFields(raw, payload, knownFields);
  });
};

const mergeModelPayloads = (raw: unknown, models: unknown) =>
  Array.isArray(models)
    ? (() => {
        const payloadItems = models.filter(isRecord);
        const rawItems = isRecord(raw) ? raw.models : undefined;
        const rawRecords = Array.isArray(rawItems)
          ? rawItems.map((item) => (isRecord(item) ? item : undefined))
          : [];
        const usedIndexes = new Set<number>();

        return payloadItems.map((payload, index) => {
          const rawModel = findRawRecord(rawRecords, usedIndexes, payload, index, modelIdentity);
          const next = mergeKnownFields(rawModel, payload, MODEL_ALIAS_FIELDS);
          preserveOmittedRawField(rawModel, payload, next, ['image']);
          preserveOmittedRawField(rawModel, payload, next, [
            'force-mapping',
            'forceMapping',
            'force_mapping',
          ]);
          preserveOmittedRawField(rawModel, payload, next, [
            'input-modalities',
            'inputModalities',
            'input_modalities',
          ]);
          preserveOmittedRawField(rawModel, payload, next, [
            'output-modalities',
            'outputModalities',
            'output_modalities',
          ]);
          preserveOmittedRawField(rawModel, payload, next, ['thinking']);
          return next;
        });
      })()
    : undefined;

const mergeProviderKeyPayload = (
  raw: unknown,
  payload: Record<string, unknown>,
  knownFields: readonly string[]
) => {
  const next = mergeKnownFields(raw, payload, knownFields);
  for (const fields of [['error-policy', 'errorPolicy', 'error_policy'], ['force-fast', 'forceFast', 'force_fast'], ['force-ultrafast', 'forceUltrafast', 'force_ultrafast']]) preserveOmittedRawField(raw, payload, next, fields);
  preserveOmittedRawField(raw, payload, next, TURN_GUARD_FIELDS);
  preserveOmittedRawField(raw, payload, next, ['concurrency-limit', 'concurrencyLimit', 'concurrency_limit']);
  preserveOmittedRawField(raw, payload, next, ['rpm-limit', 'rpmLimit', 'rpm_limit']);
  preserveOmittedRawField(raw, payload, next, DISABLE_COOLING_FIELDS);
  preserveOmittedRawField(raw, payload, next, [
    'experimental-cch-signing',
    'experimentalCchSigning',
    'experimental_cch_signing',
  ]);
  preserveOmittedRawField(raw, payload, next, REQUEST_SCOPED_ERROR_FIELDS);
  const models = mergeModelPayloads(raw, payload.models);
  if (models) next.models = models;
  if (isRecord(payload.cloak)) {
    const rawCloak = isRecord(raw) ? raw.cloak : undefined;
    const cloak = mergeKnownFields(rawCloak, payload.cloak, CLOAK_FIELDS);
    preserveOmittedRawField(rawCloak, payload.cloak, cloak, [
      'cache-user-id',
      'cacheUserId',
      'cache_user_id',
    ]);
    next.cloak = cloak;
  }
  return next;
};

const mergeOpenAIProviderPayload = (raw: unknown, payload: Record<string, unknown>) => {
  const next = mergeKnownFields(raw, payload, OPENAI_PROVIDER_FIELDS);
  preserveOmittedRawField(raw, payload, next, ['error-policy', 'errorPolicy', 'error_policy']);
  preserveOmittedRawField(raw, payload, next, TURN_GUARD_FIELDS);
  preserveOmittedRawField(raw, payload, next, ['concurrency-limit', 'concurrencyLimit', 'concurrency_limit']);
  preserveOmittedRawField(raw, payload, next, ['rpm-limit', 'rpmLimit', 'rpm_limit']);
  preserveOmittedRawField(raw, payload, next, DISABLE_COOLING_FIELDS);
  preserveOmittedRawField(raw, payload, next, NIM_COMPAT_FIELDS);
  preserveOmittedRawField(raw, payload, next, [
    'request-scoped-errors',
    'requestScopedErrors',
    'request_scoped_errors',
  ]);
  const rawApiKeyEntries = isRecord(raw)
    ? (raw['api-key-entries'] ?? raw.apiKeyEntries)
    : undefined;
  const apiKeyEntries = payload['api-key-entries'];
  if (Array.isArray(apiKeyEntries)) {
    next['api-key-entries'] = mergeKnownRecordList(
      rawApiKeyEntries,
      apiKeyEntries.filter(isRecord),
      API_KEY_ENTRY_FIELDS,
      apiKeyEntryIdentity
    );
  }
  const models = mergeModelPayloads(raw, payload.models);
  if (models) next.models = models;
  return next;
};

const buildPreservedList = async <T>(
  section: string,
  configs: T[],
  serialize: (item: T) => Record<string, unknown>,
  mergePayload: (raw: unknown, payload: Record<string, unknown>) => Record<string, unknown>,
  getIdentity: (record: Record<string, unknown>) => string
) => {
  const payloads = configs.map((item) => serialize(item));

  let rawItems: unknown[];
  try {
    rawItems = await fetchAllProviderRecords(`/${section}`, section);
  } catch {
    return payloads;
  }

  const rawRecords = rawItems.map((item) => (isRecord(item) ? item : undefined));
  const usedIndexes = new Set<number>();

  return payloads.map((payload, index) => {
    const raw = findRawRecord(rawRecords, usedIndexes, payload, index, getIdentity);
    return mergePayload(raw, payload);
  });
};

type ProviderRecordMerger = (
  raw: unknown,
  payload: Record<string, unknown>
) => Record<string, unknown>;

export const appendLatestProviderRecord = (
  latestItems: unknown[],
  payload: Record<string, unknown>,
  mergePayload: ProviderRecordMerger
): unknown[] => [...latestItems, mergePayload(undefined, payload)];

export const replaceLatestProviderRecord = (
  latestItems: unknown[],
  isTarget: (record: Record<string, unknown>, index: number) => boolean,
  payload: Record<string, unknown>,
  mergePayload: ProviderRecordMerger
): unknown[] => {
  const targetIndex = latestItems.findIndex(
    (item, index) => isRecord(item) && isTarget(item, index)
  );
  if (targetIndex < 0) {
    throw new Error('Provider configuration changed; refresh and try again.');
  }
  return latestItems.map((item, index) =>
    index === targetIndex ? mergePayload(item, payload) : item
  );
};

const extractArrayPayload = (data: unknown, key: string): unknown[] => {
  if (Array.isArray(data)) return data;
  if (!isRecord(data)) return [];
  const candidate = data[key] ?? data.items ?? data.data ?? data;
  return Array.isArray(candidate) ? candidate : [];
};

const readPositiveInteger = (value: unknown): number | null => {
  const parsed = Number(value);
  return Number.isInteger(parsed) && parsed > 0 ? parsed : null;
};

async function fetchAllProviderRecords(endpoint: string, key: string): Promise<unknown[]> {
  let payload = await apiClient.get(endpoint);
  const records = extractArrayPayload(payload, key);
  if (!isRecord(payload) || payload.has_more !== true) return records;

  let page = readPositiveInteger(payload.page) ?? 1;
  const pageSize = readPositiveInteger(payload.page_size) ?? 100;
  const totalPages = readPositiveInteger(payload.total_pages);
  while (payload.has_more === true && (!totalPages || page < totalPages)) {
    page += 1;
    payload = await apiClient.get(endpoint, { params: { page, page_size: pageSize } });
    records.push(...extractArrayPayload(payload, key));
    if (!isRecord(payload)) break;
  }
  return records;
}

const buildProviderDeleteQuery = (apiKey: string, baseUrl?: string) => {
  const params = new URLSearchParams();
  params.set('api-key', apiKey.trim());
  params.set('base-url', (baseUrl ?? '').trim());
  return `?${params.toString()}`;
};

const serializeModelAliases = (models?: ModelAlias[]) =>
  Array.isArray(models)
    ? models
        .map((model) => {
          if (!model?.name) return null;
          const payload: Record<string, unknown> = { name: model.name };
          if (model.alias && model.alias !== model.name) {
            payload.alias = model.alias;
          }
          if (model.priority !== undefined) {
            payload.priority = model.priority;
          }
          if (model.testModel) {
            payload['test-model'] = model.testModel;
          }
          if (model.image !== undefined) {
            payload.image = model.image;
          }
          if (model.forceMapping !== undefined) {
            payload['force-mapping'] = model.forceMapping;
          }
          if (model.inputModalities !== undefined) {
            payload['input-modalities'] = model.inputModalities;
          }
          if (model.outputModalities !== undefined) {
            payload['output-modalities'] = model.outputModalities;
          }
          if (isRecord(model.thinking)) {
            payload.thinking = model.thinking;
          }
          return payload;
        })
        .filter(Boolean)
    : undefined;

const serializeAuthIndex = (value?: string) => {
  const trimmed = String(value ?? '').trim();
  return trimmed || undefined;
};

const serializeApiKeyEntry = (entry: ApiKeyEntry) => {
  const payload: Record<string, unknown> = {};
  if (entry.errorPolicy !== undefined) payload['error-policy'] = entry.errorPolicy;
  const apiKey = entry.apiKey?.trim();
  if (apiKey) payload['api-key'] = apiKey;
  const authIndex = serializeAuthIndex(entry.authIndex);
  if (authIndex) payload['auth-index'] = authIndex;
  if (entry.proxyUrl) payload['proxy-url'] = entry.proxyUrl;
  const headers = serializeHeaders(entry.headers);
  if (headers) payload.headers = headers;
  return payload;
};

const serializeRequestLimits = (value: RequestLimits): Record<string, unknown> => ({
  ...(value.requestScopedErrors === undefined ? {} : {
    'request-scoped-errors': value.requestScopedErrors.map((rule) => ({
      ...(rule.status === undefined ? {} : { status: rule.status }),
      ...(rule.match === undefined ? {} : { match: rule.match }),
      ...(rule.matchRegexr === undefined ? {} : { 'match-regexr': rule.matchRegexr }),
      ...(rule.action === undefined ? {} : { action: rule.action }),
      ...(rule.retryCount === undefined ? {} : { 'retry-count': rule.retryCount }),
      ...(rule.status === 502 && rule.streamRetryCount
        ? { 'stream-retry-count': rule.streamRetryCount }
        : {}),
      ...(rule.retryIntervalSeconds === undefined ? {} : { 'retry-interval-seconds': rule.retryIntervalSeconds }),
    })),
  }),
  ...(value.turnGuard === undefined ? {} : { 'turn-guard': value.turnGuard }),
  ...(value.errorPolicy === undefined ? {} : { 'error-policy': value.errorPolicy }),
  ...(value.forceFast === undefined ? {} : { 'force-fast': value.forceFast }),
  ...(value.forceUltrafast === undefined ? {} : { 'force-ultrafast': value.forceUltrafast }),
  ...(value.concurrencyLimit === undefined ? {} : { 'concurrency-limit': value.concurrencyLimit }),
  ...(value.rpmLimit === undefined ? {} : { 'rpm-limit': value.rpmLimit }),
});

const serializeProviderKey = (config: ProviderKeyConfig) => {
  const payload: Record<string, unknown> = { ...serializeRequestLimits(config) };
  const name = config.name?.trim();
  if (name) payload.name = name;
  const apiKey = config.apiKey?.trim();
  if (apiKey) payload['api-key'] = apiKey;
  const authIndex = serializeAuthIndex(config.authIndex);
  if (authIndex) payload['auth-index'] = authIndex;
  if (config.priority !== undefined) payload.priority = config.priority;
  if (config.prefix?.trim()) payload.prefix = config.prefix.trim();
  if (config.baseUrl) payload['base-url'] = config.baseUrl;
  if (config.websockets !== undefined) payload.websockets = config.websockets;
  if (config.codexCloaking !== undefined) payload['codex-cloaking'] = config.codexCloaking;
  if (config.encryptedHistoryRecovery !== undefined) {
    payload['encrypted-history-recovery'] = config.encryptedHistoryRecovery;
  }
  if (config.disableCooling !== undefined) payload['disable-cooling'] = config.disableCooling;
  if (config.experimentalCchSigning !== undefined) {
    payload['experimental-cch-signing'] = config.experimentalCchSigning;
  }
  if (config.rebuildMidSystemMessage !== undefined) {
    payload['rebuild-mid-system-message'] = config.rebuildMidSystemMessage;
  }
  if (config.proxyUrl) payload['proxy-url'] = config.proxyUrl;
  const headers = serializeHeaders(config.headers);
  if (headers) payload.headers = headers;
  const models = serializeModelAliases(config.models);
  if (models && models.length) payload.models = models;
  if (config.excludedModels && config.excludedModels.length) {
    payload['excluded-models'] = config.excludedModels;
  }
  if (config.cloak) {
    const cloakPayload: Record<string, unknown> = {};
    const mode = config.cloak.mode?.trim();
    if (mode) cloakPayload.mode = mode;
    if (config.cloak.strictMode !== undefined)
      cloakPayload['strict-mode'] = config.cloak.strictMode;
    if (config.cloak.sensitiveWords && config.cloak.sensitiveWords.length) {
      cloakPayload['sensitive-words'] = config.cloak.sensitiveWords;
    }
    if (config.cloak.cacheUserId !== undefined) {
      cloakPayload['cache-user-id'] = config.cloak.cacheUserId;
    }
    if (Object.keys(cloakPayload).length) {
      payload.cloak = cloakPayload;
    }
  }
  return payload;
};

const serializeVertexModelAliases = (models?: ModelAlias[]) =>
  Array.isArray(models)
    ? models
        .map((model) => {
          const name = typeof model?.name === 'string' ? model.name.trim() : '';
          const alias = typeof model?.alias === 'string' ? model.alias.trim() : '';
          if (!name || !alias) return null;
          return { name, alias };
        })
        .filter(Boolean)
    : undefined;

const serializeVertexKey = (config: ProviderKeyConfig) => {
  const payload: Record<string, unknown> = { ...serializeRequestLimits(config) };
  const name = config.name?.trim();
  if (name) payload.name = name;
  const apiKey = config.apiKey?.trim();
  if (apiKey) payload['api-key'] = apiKey;
  const authIndex = serializeAuthIndex(config.authIndex);
  if (authIndex) payload['auth-index'] = authIndex;
  if (config.priority !== undefined) payload.priority = config.priority;
  if (config.prefix?.trim()) payload.prefix = config.prefix.trim();
  if (config.baseUrl) payload['base-url'] = config.baseUrl;
  if (config.proxyUrl) payload['proxy-url'] = config.proxyUrl;
  const headers = serializeHeaders(config.headers);
  if (headers) payload.headers = headers;
  const models = serializeVertexModelAliases(config.models);
  if (models && models.length) payload.models = models;
  if (config.excludedModels && config.excludedModels.length) {
    payload['excluded-models'] = config.excludedModels;
  }
  return payload;
};

const serializeGeminiKey = (config: GeminiKeyConfig) => {
  const payload: Record<string, unknown> = { ...serializeRequestLimits(config) };
  const name = config.name?.trim();
  if (name) payload.name = name;
  const apiKey = config.apiKey?.trim();
  if (!apiKey) {
    throw new Error('API key is required for Gemini and Interactions providers');
  }
  payload['api-key'] = apiKey;
  if (config.priority !== undefined) payload.priority = config.priority;
  if (config.prefix?.trim()) payload.prefix = config.prefix.trim();
  if (config.baseUrl) payload['base-url'] = config.baseUrl;
  if (config.proxyUrl) payload['proxy-url'] = config.proxyUrl;
  if (config.disableCooling !== undefined) payload['disable-cooling'] = config.disableCooling;
  const headers = serializeHeaders(config.headers);
  if (headers) payload.headers = headers;
  const models = serializeModelAliases(config.models);
  if (models && models.length) payload.models = models;
  if (config.excludedModels && config.excludedModels.length) {
    payload['excluded-models'] = config.excludedModels;
  }
  return payload;
};

const serializeGeminiKeyPatch = (config: GeminiKeyConfig) => ({
  ...serializeGeminiKey(config),
  name: config.name?.trim() ?? '',
  priority: config.priority ?? 0,
  prefix: config.prefix?.trim() ?? '',
  'base-url': config.baseUrl ?? '',
  'proxy-url': config.proxyUrl ?? '',
  headers: serializeHeaders(config.headers) ?? {},
  models: serializeModelAliases(config.models) ?? [],
  'excluded-models': config.excludedModels ?? [],
  'disable-cooling': config.disableCooling ?? false,
});

const serializeProviderKeyPatch = (config: ProviderKeyConfig) => ({
  ...serializeProviderKey(config),
  name: config.name?.trim() ?? '',
  priority: config.priority ?? 0,
  prefix: config.prefix?.trim() ?? '',
  'base-url': config.baseUrl ?? '',
  websockets: config.websockets ?? false,
  'proxy-url': config.proxyUrl ?? '',
  headers: serializeHeaders(config.headers) ?? {},
  models: serializeModelAliases(config.models) ?? [],
  'excluded-models': config.excludedModels ?? [],
  'disable-cooling': config.disableCooling ?? false,
  'experimental-cch-signing': config.experimentalCchSigning ?? false,
  'rebuild-mid-system-message': config.rebuildMidSystemMessage ?? false,
  cloak: config.cloak ?? null,
});

const serializeVertexKeyPatch = (config: ProviderKeyConfig) => ({
  ...serializeVertexKey(config),
  name: config.name?.trim() ?? '',
  priority: config.priority ?? 0,
  prefix: config.prefix?.trim() ?? '',
  'base-url': config.baseUrl ?? '',
  'proxy-url': config.proxyUrl ?? '',
  headers: serializeHeaders(config.headers) ?? {},
  models: serializeVertexModelAliases(config.models) ?? [],
  'excluded-models': config.excludedModels ?? [],
});

const serializeOpenAIProvider = (provider: OpenAIProviderConfig) => {
  const payload: Record<string, unknown> = {
    ...serializeRequestLimits(provider),
    name: provider.name,
    'base-url': provider.baseUrl,
    'api-key-entries': Array.isArray(provider.apiKeyEntries)
      ? provider.apiKeyEntries.map((entry) => serializeApiKeyEntry(entry))
      : [],
  };
  const authIndex = serializeAuthIndex(provider.authIndex);
  if (authIndex) payload['auth-index'] = authIndex;
  if (provider.prefix?.trim()) payload.prefix = provider.prefix.trim();
  if (provider.disabled !== undefined) payload.disabled = provider.disabled;
  if (provider.disableCooling !== undefined) payload['disable-cooling'] = provider.disableCooling;
  if (provider.nimCompat !== undefined) payload['nim-compat'] = provider.nimCompat;
  const headers = serializeHeaders(provider.headers);
  if (headers) payload.headers = headers;
  const models = serializeModelAliases(provider.models);
  if (models && models.length) payload.models = models;
  if (provider.priority !== undefined) payload.priority = provider.priority;
  if (provider.testModel) payload['test-model'] = provider.testModel;
  return payload;
};

const serializeOpenAIProviderPatch = (provider: OpenAIProviderConfig) => ({
  ...serializeOpenAIProvider(provider),
  priority: provider.priority ?? 0,
  disabled: provider.disabled ?? false,
  prefix: provider.prefix?.trim() ?? '',
  headers: serializeHeaders(provider.headers) ?? {},
  models: serializeModelAliases(provider.models) ?? [],
  'disable-cooling': provider.disableCooling ?? false,
  'nim-compat': provider.nimCompat ?? false,
});

export const providersApi = {
  async getNativeProviderLimits(kind: 'xai' | 'meta'): Promise<ProviderKeyConfig[]> {
    const section = `${kind}-api-key`;
    const list = await fetchAllProviderRecords(`/${section}`, section);
    return list.map(normalizeProviderKeyConfig).filter(Boolean) as ProviderKeyConfig[];
  },

  updateNativeProviderLimits: (kind: 'xai' | 'meta', original: ProviderKeyConfig, limits: RequestLimits) =>
    apiClient.patch(`/${kind}-api-key`, {
      match: original.apiKey,
      'match-base-url': original.baseUrl ?? '',
      'match-auth-index': original.authIndex,
      value: serializeRequestLimits(limits),
    }),
  async getGeminiKeys(): Promise<GeminiKeyConfig[]> {
    const list = await fetchAllProviderRecords('/gemini-api-key', 'gemini-api-key');
    return list.map((item) => normalizeGeminiKeyConfig(item)).filter(Boolean) as GeminiKeyConfig[];
  },

  saveGeminiKeys: async (configs: GeminiKeyConfig[]) =>
    apiClient.put(
      '/gemini-api-key',
      await buildPreservedList(
        'gemini-api-key',
        configs,
        serializeGeminiKey,
        (raw, payload) => mergeProviderKeyPayload(raw, payload, GEMINI_KEY_FIELDS),
        providerKeyIdentity
      )
    ),

  createGeminiKey: (config: GeminiKeyConfig) =>
    apiClient.post('/gemini-api-key', serializeGeminiKey(config)),

  updateGeminiKey: (original: GeminiKeyConfig, value: GeminiKeyConfig, index?: number) =>
    apiClient.patch('/gemini-api-key', {
      ...(index !== undefined ? { index } : {}),
      match: original.apiKey,
      'match-base-url': original.baseUrl ?? '',
      'match-auth-index': original.authIndex,
      value: serializeGeminiKeyPatch(value),
    }),

  deleteGeminiKey: (apiKey: string, baseUrl?: string) =>
    apiClient.delete(`/gemini-api-key${buildProviderDeleteQuery(apiKey, baseUrl)}`),

  async getDecisionsKeys(): Promise<DecisionsKeyConfig[]> {
    const list = await fetchAllProviderRecords('/decisions-api-key', 'decisions-api-key');
    return list.map(normalizeDecisionsKeyConfig).filter(Boolean) as DecisionsKeyConfig[];
  },

  createDecisionsKey: (config: DecisionsKeyConfig) =>
    apiClient.post('/decisions-api-key', { ...serializeGeminiKey(config), protocol: config.protocol, 'auth-type': config.authType ?? (config.protocol === 'gemini' ? 'api-key' : 'bearer') }),

  updateDecisionsKey: (original: DecisionsKeyConfig, value: Partial<DecisionsKeyConfig>) =>
    apiClient.patch('/decisions-api-key', {
      match: original.apiKey,
      'match-base-url': original.baseUrl ?? '',
      'match-protocol': original.protocol,
      'match-auth-index': original.authIndex,
      value: { ...serializeGeminiKeyPatch({ ...original, ...value }), protocol: value.protocol ?? original.protocol, 'auth-type': value.authType ?? original.authType ?? (original.protocol === 'gemini' ? 'api-key' : 'bearer') },
    }),

  deleteDecisionsKey: (config: DecisionsKeyConfig) => {
    const query = new URLSearchParams({ 'api-key': config.apiKey, 'base-url': config.baseUrl ?? '', protocol: config.protocol });
    if (config.authIndex) query.set('auth-index', config.authIndex);
    return apiClient.delete(`/decisions-api-key?${query}`);
  },

  async getInteractionsKeys(): Promise<GeminiKeyConfig[]> {
    const list = await fetchAllProviderRecords('/interactions-api-key', 'interactions-api-key');
    return list.map((item) => normalizeGeminiKeyConfig(item)).filter(Boolean) as GeminiKeyConfig[];
  },

  saveInteractionsKeys: async (configs: GeminiKeyConfig[]) =>
    apiClient.put(
      '/interactions-api-key',
      await buildPreservedList(
        'interactions-api-key',
        configs,
        serializeGeminiKey,
        (raw, payload) => mergeProviderKeyPayload(raw, payload, GEMINI_KEY_FIELDS),
        providerKeyIdentity
      )
    ),

  createInteractionsKey: (config: GeminiKeyConfig) =>
    apiClient.post('/interactions-api-key', serializeGeminiKey(config)),

  updateInteractionsKey: (original: GeminiKeyConfig, value: GeminiKeyConfig, index?: number) =>
    apiClient.patch('/interactions-api-key', {
      ...(index !== undefined ? { index } : {}),
      match: original.apiKey,
      'match-base-url': original.baseUrl ?? '',
      'match-auth-index': original.authIndex,
      value: serializeGeminiKeyPatch(value),
    }),

  deleteInteractionsKey: (apiKey: string, baseUrl?: string) =>
    apiClient.delete(`/interactions-api-key${buildProviderDeleteQuery(apiKey, baseUrl)}`),

  async getCodexConfigs(): Promise<ProviderKeyConfig[]> {
    const list = await fetchAllProviderRecords('/codex-api-key', 'codex-api-key');
    return list
      .map((item) => normalizeProviderKeyConfig(item))
      .filter(Boolean) as ProviderKeyConfig[];
  },

  saveCodexConfigs: async (configs: ProviderKeyConfig[]) =>
    apiClient.put(
      '/codex-api-key',
      await buildPreservedList(
        'codex-api-key',
        configs,
        serializeProviderKey,
        (raw, payload) => mergeProviderKeyPayload(raw, payload, CODEX_KEY_FIELDS),
        providerKeyIdentity
      )
    ),

  createCodexConfig: (config: ProviderKeyConfig) =>
    apiClient.post('/codex-api-key', serializeProviderKey(config)),

  updateCodexConfig: async (original: ProviderKeyConfig, value: ProviderKeyConfig, index?: number) => {
    // The legacy single-key PATCH ignores encrypted-history-recovery. Only use the
    // collection write when this toggle changes, and preserve the latest raw records.
    if (
      value.encryptedHistoryRecovery !== undefined &&
      value.encryptedHistoryRecovery !== Boolean(original.encryptedHistoryRecovery)
    ) {
      const latest = await fetchAllProviderRecords('/codex-api-key', 'codex-api-key');
      const identity = providerKeyIdentity(serializeProviderKey(original));
      if (
        !identity ||
        latest.some((row) => !isRecord(row) || !row['api-key'] || !row['base-url'])
      ) {
        throw new Error('Incomplete Codex configuration. Refresh and try again.');
      }
      const updated = replaceLatestProviderRecord(
        latest,
        (row, i) => (index === undefined || i === index) && providerKeyIdentity(row) === identity,
        serializeProviderKey(value),
        (raw, payload) => mergeProviderKeyPayload(raw, payload, CODEX_KEY_FIELDS)
      );
      const readOnly = [...CREDENTIAL_STATUS_FIELDS, ...AUTH_INDEX_FIELDS];
      return apiClient.put(
        '/codex-api-key',
        updated.map((row) => cloneWithoutKnownFields(row, readOnly))
      );
    }
    return apiClient.patch('/codex-api-key', {
      ...(index !== undefined ? { index } : {}),
      match: original.apiKey,
      'match-base-url': original.baseUrl ?? '',
      'match-auth-index': original.authIndex,
      value: { ...serializeProviderKeyPatch(value), 'codex-cloaking': value.codexCloaking ?? null },
    });
  },

  deleteCodexConfig: (apiKey: string, baseUrl?: string) =>
    apiClient.delete(`/codex-api-key${buildProviderDeleteQuery(apiKey, baseUrl)}`),

  async getClaudeConfigs(): Promise<ProviderKeyConfig[]> {
    const list = await fetchAllProviderRecords('/claude-api-key', 'claude-api-key');
    return list
      .map((item) => normalizeProviderKeyConfig(item))
      .filter(Boolean) as ProviderKeyConfig[];
  },

  saveClaudeConfigs: async (configs: ProviderKeyConfig[]) =>
    apiClient.put(
      '/claude-api-key',
      await buildPreservedList(
        'claude-api-key',
        configs,
        serializeProviderKey,
        (raw, payload) => mergeProviderKeyPayload(raw, payload, CLAUDE_KEY_FIELDS),
        providerKeyIdentity
      )
    ),

  createClaudeConfig: (config: ProviderKeyConfig) =>
    apiClient.post('/claude-api-key', serializeProviderKey(config)),

  updateClaudeConfig: (original: ProviderKeyConfig, value: ProviderKeyConfig, index?: number) =>
    apiClient.patch('/claude-api-key', {
      ...(index !== undefined ? { index } : {}),
      match: original.apiKey,
      'match-base-url': original.baseUrl ?? '',
      'match-auth-index': original.authIndex,
      value: serializeProviderKeyPatch(value),
    }),

  deleteClaudeConfig: (apiKey: string, baseUrl?: string) =>
    apiClient.delete(`/claude-api-key${buildProviderDeleteQuery(apiKey, baseUrl)}`),

  async getVertexConfigs(): Promise<ProviderKeyConfig[]> {
    const list = await fetchAllProviderRecords('/vertex-api-key', 'vertex-api-key');
    return list
      .map((item) => normalizeProviderKeyConfig(item))
      .filter(Boolean) as ProviderKeyConfig[];
  },

  saveVertexConfigs: async (configs: ProviderKeyConfig[]) =>
    apiClient.put(
      '/vertex-api-key',
      await buildPreservedList(
        'vertex-api-key',
        configs,
        serializeVertexKey,
        (raw, payload) => mergeProviderKeyPayload(raw, payload, VERTEX_KEY_FIELDS),
        providerKeyIdentity
      )
    ),

  createVertexConfig: (config: ProviderKeyConfig) =>
    apiClient.post('/vertex-api-key', serializeVertexKey(config)),

  updateVertexConfig: (original: ProviderKeyConfig, value: ProviderKeyConfig, index?: number) =>
    apiClient.patch('/vertex-api-key', {
      ...(index !== undefined ? { index } : {}),
      match: original.apiKey,
      'match-base-url': original.baseUrl ?? '',
      'match-auth-index': original.authIndex,
      value: serializeVertexKeyPatch(value),
    }),

  deleteVertexConfig: (apiKey: string, baseUrl?: string) =>
    apiClient.delete(`/vertex-api-key${buildProviderDeleteQuery(apiKey, baseUrl)}`),

  async getOpenAIProviders(): Promise<OpenAIProviderConfig[]> {
    const list = await fetchAllProviderRecords('/openai-compatibility', 'openai-compatibility');
    const providers = list
      .map((item) => normalizeOpenAIProvider(item))
      .filter(Boolean) as OpenAIProviderConfig[];
    return providers.map((provider) => ({
      ...provider,
      disableCooling: provider.disableCooling ?? false,
      nimCompat: provider.nimCompat ?? false,
    }));
  },

  saveOpenAIProviders: async (providers: OpenAIProviderConfig[]) =>
    apiClient.put(
      '/openai-compatibility',
      await buildPreservedList(
        'openai-compatibility',
        providers,
        serializeOpenAIProvider,
        mergeOpenAIProviderPayload,
        openAIProviderIdentity
      )
    ),

  createOpenAIProvider: (provider: OpenAIProviderConfig) =>
    apiClient.post('/openai-compatibility', serializeOpenAIProvider(provider)),

  updateOpenAIProvider: (
    originalName: string,
    _originalIndex: number,
    value: OpenAIProviderConfig
  ) =>
    apiClient.patch('/openai-compatibility', {
      name: originalName.trim(),
      value: serializeOpenAIProviderPatch(value),
    }),

  deleteOpenAIProvider: (name: string) =>
    apiClient.delete(`/openai-compatibility?name=${encodeURIComponent(name)}`),
};

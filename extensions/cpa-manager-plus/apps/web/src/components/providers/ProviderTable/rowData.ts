import type { DecisionsKeyConfig, GeminiKeyConfig, OpenAIProviderConfig, ProviderKeyConfig } from '@/types';
import { maskApiKey } from '@/utils/format';
import type { StatusBarData } from '@/utils/recentRequests';
import {
  getOpenAIProviderKey,
  getOpenAIProviderRecentStatusData,
  getOpenAIProviderRecentWindowStats,
  getOpenAIProviderTotalStats,
  getProviderConfigKey,
  getProviderRecentStatusData,
  getProviderRecentWindowStats,
  getProviderTotalStats,
  hasDisableAllModelsRule,
  type ProviderRecentUsageMap,
} from '../utils';

export type ProviderKind = 'gemini' | 'interactions' | 'decisions' | 'codex' | 'claude' | 'vertex' | 'openai';

export const PROVIDER_KINDS: readonly ProviderKind[] = [
  'gemini',
  'interactions',
  'decisions',
  'codex',
  'claude',
  'vertex',
  'openai',
];

interface ProviderRowBase {
  /** Stable render key derived from kind and configuration identity. */
  key: string;
  kind: ProviderKind;
  /** Index in the provider's original array for edit, delete, and toggle actions. */
  originalIndex: number;
  /** Configured name, falling back to the masked API key. */
  label: string;
  /** Name sort key, falling back to prefix, URLs, or auth index. */
  sortName: string;
  baseUrl: string;
  priority?: number;
  modelNames: string[];
  modelCount: number;
  /** Number of OpenAI key entries; other providers use one. */
  keyCount: number;
  enabled: boolean;
  disabledReason?: string;
  stats: { success: number; failure: number };
  /** Recent successful requests for recent-success sorting. */
  recentSuccess: number;
  statusData: StatusBarData;
  /** Lowercase search text. */
  haystack: string;
}

export type ProviderRow =
  | (ProviderRowBase & { kind: 'gemini'; raw: GeminiKeyConfig })
  | (ProviderRowBase & { kind: 'interactions'; raw: GeminiKeyConfig })
  | (ProviderRowBase & { kind: 'decisions'; raw: DecisionsKeyConfig })
  | (ProviderRowBase & { kind: 'codex' | 'claude' | 'vertex'; raw: ProviderKeyConfig })
  | (ProviderRowBase & { kind: 'openai'; raw: OpenAIProviderConfig });

export interface BuildProviderRowsInput {
  gemini: GeminiKeyConfig[];
  interactions?: GeminiKeyConfig[];
  decisions?: DecisionsKeyConfig[];
  codex: ProviderKeyConfig[];
  claude: ProviderKeyConfig[];
  vertex: ProviderKeyConfig[];
  openai: OpenAIProviderConfig[];
  usageByProvider: ProviderRecentUsageMap;
}

const collectModelNames = (models?: { name: string }[]): string[] =>
  (models ?? []).map((model) => model.name).filter(Boolean);

const buildHaystack = (parts: Array<string | undefined>): string =>
  parts
    .map((part) =>
      String(part ?? '')
        .trim()
        .toLowerCase()
    )
    .filter(Boolean)
    .join('\n');

const getKeyConfigSortName = (config: GeminiKeyConfig | ProviderKeyConfig): string =>
  [config.name, config.prefix, config.baseUrl, config.proxyUrl, config.authIndex]
    .map((value) => String(value ?? '').trim())
    .find(Boolean) ?? '';

function buildKeyConfigRow(
  kind: 'gemini' | 'interactions' | 'decisions' | 'codex' | 'claude' | 'vertex',
  config: DecisionsKeyConfig | GeminiKeyConfig | ProviderKeyConfig,
  originalIndex: number,
  usageByProvider: ProviderRecentUsageMap
): ProviderRow {
  const modelNames = collectModelNames(config.models);
  const name = String(config.name ?? '').trim();
  const protocol = kind === 'decisions' && 'protocol' in config ? config.protocol : '';
  const usageProvider = protocol ? `decisions-${protocol}` : kind;
  return {
    key: `${kind}:${getProviderConfigKey(config, originalIndex)}`,
    kind,
    originalIndex,
    label: name || maskApiKey(config.apiKey),
    sortName: getKeyConfigSortName(config),
    baseUrl: config.baseUrl ?? '',
    priority: config.priority,
    modelNames,
    modelCount: modelNames.length,
    keyCount: 1,
    enabled:
      !hasDisableAllModelsRule(config.excludedModels) && config.credentialStatus?.disabled !== true,
    disabledReason: config.credentialStatus?.disabled
      ? config.credentialStatus.statusMessage
      : undefined,
    stats: getProviderTotalStats(usageByProvider, usageProvider, config.apiKey, config.baseUrl),
    recentSuccess: getProviderRecentWindowStats(
      usageByProvider,
      usageProvider,
      config.apiKey,
      config.baseUrl
    ).success,
    statusData: getProviderRecentStatusData(usageByProvider, usageProvider, config.apiKey, config.baseUrl),
    haystack: buildHaystack([
      protocol,
      config.name,
      config.apiKey,
      config.prefix,
      config.baseUrl,
      config.proxyUrl,
      config.authIndex,
    ]),
    raw: config,
  } as ProviderRow;
}

function buildOpenAIRow(
  provider: OpenAIProviderConfig,
  originalIndex: number,
  usageByProvider: ProviderRecentUsageMap
): ProviderRow {
  const modelNames = collectModelNames(provider.models);
  const apiKeyEntries = provider.apiKeyEntries ?? [];
  const statuses = apiKeyEntries.length
    ? apiKeyEntries.map((entry) => entry.credentialStatus)
    : [provider.credentialStatus];
  const disabledReason = [
    ...new Set(
      statuses
        .filter((status) => status?.disabled)
        .map((status) => status?.statusMessage)
        .filter(Boolean)
    ),
  ].join('; ');
  return {
    key: `openai:${getOpenAIProviderKey(provider, originalIndex)}`,
    kind: 'openai',
    originalIndex,
    label: provider.name,
    sortName: provider.name,
    baseUrl: provider.baseUrl ?? '',
    priority: provider.priority,
    modelNames,
    modelCount: modelNames.length,
    keyCount: apiKeyEntries.length,
    enabled: provider.disabled !== true && statuses.some((status) => status?.disabled !== true),
    disabledReason: disabledReason || undefined,
    stats: getOpenAIProviderTotalStats(provider, usageByProvider),
    recentSuccess: getOpenAIProviderRecentWindowStats(provider, usageByProvider).success,
    statusData: getOpenAIProviderRecentStatusData(provider, usageByProvider),
    haystack: buildHaystack([
      provider.name,
      provider.prefix,
      provider.baseUrl,
      provider.authIndex,
      ...apiKeyEntries.flatMap((entry) => [entry.apiKey, entry.proxyUrl]),
    ]),
    raw: provider,
  };
}

export function buildProviderRows({
  gemini,
  interactions = [],
  decisions = [],
  codex,
  claude,
  vertex,
  openai,
  usageByProvider,
}: BuildProviderRowsInput): ProviderRow[] {
  return [
    ...gemini.map((config, index) => buildKeyConfigRow('gemini', config, index, usageByProvider)),
    ...interactions.map((config, index) =>
      buildKeyConfigRow('interactions', config, index, usageByProvider)
    ),
    ...decisions.map((config, index) => buildKeyConfigRow('decisions', config, index, usageByProvider)),
    ...codex.map((config, index) => buildKeyConfigRow('codex', config, index, usageByProvider)),
    ...claude.map((config, index) => buildKeyConfigRow('claude', config, index, usageByProvider)),
    ...vertex.map((config, index) => buildKeyConfigRow('vertex', config, index, usageByProvider)),
    ...openai.map((provider, index) => buildOpenAIRow(provider, index, usageByProvider)),
  ];
}

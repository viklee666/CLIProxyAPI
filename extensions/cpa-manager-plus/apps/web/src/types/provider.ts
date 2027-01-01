/**
 * AI provider types.
 * Based on the original src/modules/ai-providers.js.
 */

export interface ModelAlias {
  name: string;
  alias?: string;
  priority?: number;
  testModel?: string;
  image?: boolean;
  forceMapping?: boolean;
  inputModalities?: string[];
  outputModalities?: string[];
  thinking?: Record<string, unknown>;
}

export interface CredentialStatus {
  id: string;
  disabled: boolean;
  statusMessage?: string;
}

export interface ApiKeyEntry {
  credentialStatus?: CredentialStatus;
  errorPolicy?: CredentialErrorPolicy | null;
  apiKey: string;
  proxyUrl?: string;
  headers?: Record<string, string>;
  authIndex?: string;
}

export interface CloakConfig {
  mode?: string;
  strictMode?: boolean;
  sensitiveWords?: string[];
  cacheUserId?: boolean;
}

export interface CredentialErrorPolicy {
  'cooldown-enabled'?: boolean | null;
  'disable-enabled'?: boolean | null;
  'cooldown-status-codes'?: number[] | null;
  'cooldown-seconds'?: number;
  'disable-status-codes'?: number[] | null;
}

export interface TurnGuard {
  enabled: boolean;
  mode?: 'checkpoint' | 'handoff';
  'max-turns'?: number;
  'keep-recent-turns'?: number;
  'token-budget'?: number;
  'fold-step'?: number;
  'max-digest-chars'?: number;
  'rotate-cache-key'?: boolean;
  'log-compactions'?: boolean;
}

export interface RequestLimits {
  turnGuard?: TurnGuard | null;
  requestScopedErrors?: RequestScopedErrorRule[];
  credentialStatus?: CredentialStatus;
  errorPolicy?: CredentialErrorPolicy | null;
  forceFast?: boolean;
  forceUltrafast?: boolean;
  concurrencyLimit?: number;
  rpmLimit?: number;
}

export interface GeminiKeyConfig extends RequestLimits {
  name?: string;
  apiKey: string;
  priority?: number;
  prefix?: string;
  baseUrl?: string;
  proxyUrl?: string;
  models?: ModelAlias[];
  headers?: Record<string, string>;
  excludedModels?: string[];
  authIndex?: string;
  disableCooling?: boolean;
}

export type DecisionsProtocol = 'openai' | 'typesafe' | 'gemini';

export interface DecisionsKeyConfig extends GeminiKeyConfig {
  protocol: DecisionsProtocol;
  authType?: 'bearer' | 'api-key';
}

export interface ProviderKeyConfig extends RequestLimits {
  name?: string;
  apiKey: string;
  priority?: number;
  prefix?: string;
  baseUrl?: string;
  websockets?: boolean;
  codexCloaking?: boolean;
  encryptedHistoryRecovery?: boolean;
  proxyUrl?: string;
  headers?: Record<string, string>;
  models?: ModelAlias[];
  excludedModels?: string[];
  cloak?: CloakConfig;
  authIndex?: string;
  disableCooling?: boolean;
  experimentalCchSigning?: boolean;
  rebuildMidSystemMessage?: boolean;
}

export interface RequestScopedErrorRule {
  status?: number;
  match?: string[];
  matchRegexr?: string[];
  action?: string;
  retryCount?: number;
  streamRetryCount?: number;
  retryIntervalSeconds?: number;
}

export interface OpenAIProviderConfig extends RequestLimits {
  name: string;
  prefix?: string;
  baseUrl: string;
  apiKeyEntries: ApiKeyEntry[];
  disabled?: boolean;
  headers?: Record<string, string>;
  models?: ModelAlias[];
  priority?: number;
  testModel?: string;
  authIndex?: string;
  disableCooling?: boolean;
  nimCompat?: boolean;
  [key: string]: unknown;
}

import type { ApiKeyEntry, OpenAIProviderConfig } from '@/types';
import type { ProviderRow } from '../ProviderTable/rowData';

// Keep routing and policy settings, but never reuse a credential's identity.
function clearCredential(config: ApiKeyEntry | OpenAIProviderConfig) {
  delete config.authIndex;
  delete config.credentialStatus;
  if ('apiKey' in config) config.apiKey = '';
  if (config.headers) {
    for (const name of Object.keys(config.headers)) {
      if (
        /^(authorization|proxy-authorization|x-api-key|api-key|x-goog-api-key|cookie)$/i.test(
          name.trim()
        )
      ) {
        delete config.headers[name];
      }
    }
  }
}

// Snapshot the selected record, not its list index: the page refreshes while editing.
export function createProviderTemplate(row: ProviderRow) {
  if (row.kind === 'openai') {
    const config = structuredClone(row.raw);
    clearCredential(config);
    config.name = '';
    config.apiKeyEntries.forEach(clearCredential);
    return { kind: row.kind, config } as const;
  }
  if (row.kind === 'decisions') {
    const config = structuredClone(row.raw);
    clearCredential(config);
    return { kind: row.kind, config } as const;
  }
  const config = structuredClone(row.raw);
  clearCredential(config);
  return { kind: row.kind, config } as const;
}

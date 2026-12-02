import { apiClient } from './client';

export type CredentialCooldown = {
  scope: 'credential' | 'model';
  model_key?: string;
  reason: string;
  retry_at: string;
  remaining_seconds: number;
};

export type CoolingCredential = {
  auth_index: string;
  name: string;
  provider: string;
  cooldowns: CredentialCooldown[];
};

export const credentialCooldownApi = {
  list: () => apiClient.get<{ items: CoolingCredential[] }>('/credential-error-policy/cooling'),
  unfreeze: (authIndex: string) =>
    apiClient.post('/credential-error-policy/unfreeze', { auth_index: authIndex }),
};

export function activeCooldownUntil(cooldowns: unknown, now = Date.now()): string | undefined {
  if (!Array.isArray(cooldowns)) return undefined;
  let latest = now;
  let retryAt: string | undefined;
  for (const cooldown of cooldowns) {
    if (cooldown && typeof cooldown.retry_at === 'string') {
      const timestamp = Date.parse(cooldown.retry_at);
      if (timestamp > latest) {
        latest = timestamp;
        retryAt = cooldown.retry_at;
      }
    }
  }
  return retryAt;
}

import { beforeEach, describe, expect, it, vi } from 'vitest';

const { reenableProvider } = vi.hoisted(() => ({ reenableProvider: vi.fn() }));
vi.mock('@/services/api/authFiles', () => ({ authFilesApi: { reenableProvider } }));
vi.mock('@/services/credentialStatusSync', () => ({ refreshCredentialStatuses: vi.fn() }));

import { reenableProviderCredentials } from './credentialStatusActions';

beforeEach(() => reenableProvider.mockReset());

describe('manual provider enable switch', () => {
  it('restores the exact disabled provider and its model routes', async () => {
    await reenableProviderCredentials({
      authIndex: 'index',
      credentialStatus: { id: 'codex:disabled', disabled: true, statusMessage: 'automatically disabled after HTTP 503' },
    });
    expect(reenableProvider).toHaveBeenCalledExactlyOnceWith('codex:disabled', 'index');
  });

  it('re-enables only disabled OpenAI keys and supports keyless providers', async () => {
    await reenableProviderCredentials({
      apiKeyEntries: [
        { apiKey: 'one', authIndex: 'first', credentialStatus: { id: 'disabled', disabled: true } },
        { apiKey: 'two', credentialStatus: { id: 'available', disabled: false } },
      ],
    });
    await reenableProviderCredentials({ credentialStatus: { id: 'keyless', disabled: true } });
    expect(reenableProvider.mock.calls).toEqual([['disabled', 'first'], ['keyless', undefined]]);
  });

  it('keeps failures visible to the switch and does not report success', async () => {
    reenableProvider.mockRejectedValueOnce(new Error('save failed'));
    await expect(reenableProviderCredentials({ credentialStatus: { id: 'disabled', disabled: true } })).rejects.toThrow('save failed');
  });
});

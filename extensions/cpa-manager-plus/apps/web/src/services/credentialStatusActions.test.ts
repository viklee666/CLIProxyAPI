import { beforeEach, describe, expect, it, vi } from 'vitest';

const { setStatus } = vi.hoisted(() => ({ setStatus: vi.fn() }));
vi.mock('@/services/api/authFiles', () => ({ authFilesApi: { setStatus } }));
vi.mock('@/services/credentialStatusSync', () => ({ refreshCredentialStatuses: vi.fn() }));

import { reenableProviderCredentials } from './credentialStatusActions';

beforeEach(() => setStatus.mockReset());

describe('manual provider enable switch', () => {
  it('uses the existing credential status API to clear the whole disabled state', async () => {
    await reenableProviderCredentials({
      authIndex: 'index',
      credentialStatus: { id: 'codex:disabled', disabled: true, statusMessage: 'automatically disabled after HTTP 503' },
    });
    expect(setStatus).toHaveBeenCalledExactlyOnceWith('codex:disabled', false, 'index');
  });

  it('re-enables only disabled OpenAI keys and supports keyless providers', async () => {
    await reenableProviderCredentials({
      apiKeyEntries: [
        { apiKey: 'one', authIndex: 'first', credentialStatus: { id: 'disabled', disabled: true } },
        { apiKey: 'two', credentialStatus: { id: 'available', disabled: false } },
      ],
    });
    await reenableProviderCredentials({ credentialStatus: { id: 'keyless', disabled: true } });
    expect(setStatus.mock.calls).toEqual([['disabled', false, 'first'], ['keyless', false, undefined]]);
  });

  it('keeps failures visible to the switch and does not report success', async () => {
    setStatus.mockRejectedValueOnce(new Error('save failed'));
    await expect(reenableProviderCredentials({ credentialStatus: { id: 'disabled', disabled: true } })).rejects.toThrow('save failed');
  });
});

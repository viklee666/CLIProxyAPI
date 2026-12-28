import { beforeEach, describe, expect, it, vi } from 'vitest';

const { mocks } = vi.hoisted(() => ({
  mocks: {
    get: vi.fn(),
    post: vi.fn(),
    getV8: vi.fn(),
    postV8: vi.fn(),
  },
}));

vi.mock('./client', () => ({
  apiClient: {
    get: mocks.get,
    post: mocks.post,
    getV8: mocks.getV8,
    postV8: mocks.postV8,
  },
}));

import { oauthApi } from './oauth';

beforeEach(() => {
  mocks.get.mockReset();
  mocks.post.mockReset();
  mocks.getV8.mockReset();
  mocks.postV8.mockReset();
});

describe('oauthApi', () => {
  it('marks built-in web UI OAuth starts with is_webui', async () => {
    mocks.get.mockResolvedValue({ url: 'https://auth.example/codex', state: 'state-1' });

    await oauthApi.startAuth('codex');

    expect(mocks.get).toHaveBeenCalledWith('/codex-auth-url', {
      params: { is_webui: true },
    });
  });

  it('starts SIWC binding against a selected Codex credential', async () => {
    mocks.postV8.mockResolvedValue({ url: 'https://auth.example/siwc', state: 'siwc-state' });

    await oauthApi.startSIWCBind('codex.json');

    expect(mocks.postV8).toHaveBeenCalledWith('/v8/management/oauth/siwc/bind', {
      name: 'codex.json',
    });
  });

  it('lists only eligible Codex SIWC targets', async () => {
    mocks.getV8.mockResolvedValue({
      files: [
        { name: 'codex.json', type: 'codex', siwc_bind_supported: true },
        { name: 'api-key.json', type: 'codex', siwc_bind_supported: false },
        { name: 'claude.json', type: 'claude', siwc_bind_supported: true },
      ],
    });

    await expect(oauthApi.listSIWCTargets()).resolves.toEqual([
      { name: 'codex.json', type: 'codex', siwc_bind_supported: true },
    ]);
  });
});

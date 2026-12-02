import { act } from 'react';
import { create, type ReactTestRenderer } from 'react-test-renderer';
import { expect, it, vi } from 'vitest';
import { CoolingCredentials } from './CoolingCredentials';
import { CredentialUnfreezeButton } from './CredentialUnfreezeButton';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('@/services/api/client', () => ({ apiClient: mocks }));
vi.mock('react-i18next', () => ({ useTranslation: () => ({ t: (key: string) => key }) }));

it('unfreezes the exact credential and refreshes the cooling list', async () => {
  mocks.get
    .mockResolvedValueOnce({
      items: [
        {
          auth_index: 'cooling-index',
          name: 'Codex',
          provider: 'codex',
          cooldowns: [{ retry_at: new Date(Date.now() + 600000).toISOString() }],
        },
      ],
    })
    .mockResolvedValue({ items: [] });
  mocks.post.mockResolvedValue({ status: 'ok' });
  let renderer!: ReactTestRenderer;
  await act(async () => {
    renderer = create(<CoolingCredentials disabled={false} refreshVersion={0} />);
  });
  const action = renderer.root.findByType(CredentialUnfreezeButton);
  await act(async () => {
    await action.props.onUnfreeze();
    await action.props.onComplete();
  });
  expect(mocks.post).toHaveBeenCalledWith('/credential-error-policy/unfreeze', {
    auth_index: 'cooling-index',
  });
  expect(renderer.toJSON()).toBeNull();
  act(() => renderer.unmount());
});

import { act, type ReactNode } from 'react';
import { create, type ReactTestRenderer } from 'react-test-renderer';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Button } from '@/components/ui/Button';
import { apiClient } from '@/services/api/client';
import { ChatSchedulesDrawer } from './ChatSchedulesDrawer';

vi.mock('react-i18next', () => ({ useTranslation: () => ({ t: (key: string) => key }) }));
vi.mock('@/components/ui/Drawer', () => ({
  Drawer: ({ children, footer }: { children: ReactNode; footer: ReactNode }) => (
    <div>
      {children}
      {footer}
    </div>
  ),
}));
vi.mock('@/services/api/client', () => ({ apiClient: { getV8: vi.fn(), postV8: vi.fn() } }));

const endpoint = '/v8/management/requests/chat-schedules';
let renderer: ReactTestRenderer;
afterEach(() => {
  if (renderer) act(() => renderer.unmount());
  vi.resetAllMocks();
});
const button = (key: string) => renderer.root.findAllByType(Button).find((b) => b.props.children === key)!;

describe('Scheduled chats', () => {
  it('submits only exact selected identities with a common model and edited message', async () => {
    const state = { tasks: [], default_prompt: 'Default message' };
    vi.mocked(apiClient.getV8)
      .mockResolvedValueOnce(state)
      .mockResolvedValueOnce({ auth_id: 'a', models: ['a-only', 'shared'] })
      .mockResolvedValueOnce({ auth_id: 'b', models: ['shared', 'b-only'] });
    vi.mocked(apiClient.postV8).mockResolvedValue(state);
    await act(async () => {
      renderer = create(
        <ChatSchedulesDrawer
          files={[
            { id: 'a', name: 'a.json' },
            { id: 'b', name: 'b.json' },
          ]}
          disabled={false}
          onClose={() => {}}
        />
      );
    });
    expect(
      renderer.root
        .findAllByType('select')[0]
        .findAllByType('option')
        .map((n) => n.children[0])
    ).toEqual(['shared']);
    expect(renderer.root.findByType('textarea').props.value).toBe(state.default_prompt);
    act(() => renderer.root.findByType('textarea').props.onChange({ target: { value: 'new message' } }));
    act(() => renderer.root.findAllByType('select')[1].props.onChange({ target: { value: 'daily' } }));
    await act(async () => {
      button('common.save').props.onClick();
    });
    expect(apiClient.postV8).toHaveBeenCalledWith(
      endpoint,
      expect.objectContaining({
        action: 'save',
        plan: expect.objectContaining({
          auth_ids: ['a', 'b'],
          prompt: 'new message',
          model: 'shared',
          repeat: 'daily',
        }),
      })
    );
  });

  it('does not silently drop an invalid batch member', async () => {
    vi.mocked(apiClient.getV8)
      .mockResolvedValueOnce({ tasks: [], default_prompt: 'Hello' })
      .mockResolvedValueOnce({ auth_id: 'a', models: ['shared'] })
      .mockRejectedValueOnce(new Error('disabled'));
    await act(async () => {
      renderer = create(
        <ChatSchedulesDrawer
          files={[
            { id: 'a', name: 'a' },
            { id: 'b', name: 'b' },
          ]}
          disabled={false}
          onClose={() => {}}
        />
      );
    });
    expect(button('common.save').props.disabled).toBe(true);
    expect(apiClient.postV8).not.toHaveBeenCalled();
  });
});

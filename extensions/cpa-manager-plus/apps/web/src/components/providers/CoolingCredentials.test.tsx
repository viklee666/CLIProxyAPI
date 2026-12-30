import { act } from 'react';
import { create, type ReactTestRenderer } from 'react-test-renderer';
import { expect, it, vi } from 'vitest';
import { CredentialUnfreezeButton } from './CredentialUnfreezeButton';
import { ProviderTable } from './ProviderTable/ProviderTable';
import { buildProviderRows } from './ProviderTable/rowData';
import { useCoolingCredentials } from './useCoolingCredentials';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('@/services/api/client', () => ({ apiClient: mocks }));
vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string, args?: { time?: string }) => args?.time || key }),
}));

function Table() {
  const cooling = useCoolingCredentials(false, 0);
  const rows = buildProviderRows({
    gemini: [],
    claude: [],
    vertex: [],
    usageByProvider: new Map(),
    codex: ['first', 'second'].map((authIndex) => ({
      apiKey: 'same-key',
      name: authIndex,
      baseUrl: 'https://example.invalid',
      authIndex,
    })),
    openai: [
      {
        name: 'compat',
        baseUrl: 'https://example.invalid',
        apiKeyEntries: [
          { apiKey: 'a', authIndex: 'a' },
          { apiKey: 'b', authIndex: 'b' },
        ],
      },
    ],
  });
  return (
    <ProviderTable
      rows={rows}
      cooling={cooling}
      loading={false}
      toggleDisabled={false}
      actionsDisabled={false}
      resolvedTheme="light"
      emptyState={null}
      onShowDetail={vi.fn()}
      onToggle={vi.fn()}
      onEdit={vi.fn()}
      onDelete={vi.fn()}
      onPriorityChange={vi.fn()}
    />
  );
}

it('shows only matching active cooldowns in their rows and unfreezes the exact key', async () => {
  const until = new Date(Date.now() + 600000);
  const item = (auth_index: string, retry = until) => ({
    auth_index,
    name: 'codex-apikey',
    provider: 'codex',
    cooldowns: [{ retry_at: retry.toISOString() }],
  });
  mocks.get
    .mockResolvedValueOnce({
      items: [item('first', new Date(0)), item('second'), item('b'), item('unrelated')],
    })
    .mockResolvedValue({ items: [item('b')] });
  mocks.post.mockResolvedValue({ status: 'ok' });
  let renderer!: ReactTestRenderer;
  await act(async () => {
    renderer = create(<Table />);
  });
  const row = (label: string) => renderer.root.findByProps({ role: 'row', 'aria-label': label });
  expect(mocks.get).toHaveBeenCalledTimes(1);
  expect(row('Codex first').findAllByType(CredentialUnfreezeButton)).toHaveLength(0);
  const second = row('Codex second');
  expect(
    second.findAllByType('span').some((span) => span.children.includes(until.toLocaleString()))
  ).toBe(true);
  const action = second.findByType(CredentialUnfreezeButton);
  await act(async () => {
    await action.props.onUnfreeze();
    await action.props.onComplete();
  });
  expect(mocks.post).toHaveBeenCalledWith('/credential-error-policy/unfreeze', {
    auth_index: 'second',
  });
  expect(row('Codex second').findAllByType(CredentialUnfreezeButton)).toHaveLength(0);
  const remaining = renderer.root.findByType(CredentialUnfreezeButton);
  expect(JSON.stringify(renderer.toJSON())).toContain('#2');
  await remaining.props.onUnfreeze();
  expect(mocks.post).toHaveBeenLastCalledWith('/credential-error-policy/unfreeze', {
    auth_index: 'b',
  });
  act(() => renderer.unmount());
});

it('removes an expired badge without waiting for another page refresh', async () => {
  vi.useFakeTimers();
  let renderer: ReactTestRenderer | undefined;
  try {
    mocks.get.mockResolvedValueOnce({
      items: [
        {
          auth_index: 'first',
          cooldowns: [{ retry_at: new Date(Date.now() + 1000).toISOString() }],
        },
      ],
    });
    await act(async () => {
      renderer = create(<Table />);
    });
    expect(renderer!.root.findAllByType(CredentialUnfreezeButton)).toHaveLength(1);
    act(() => {
      vi.advanceTimersByTime(1000);
    });
    expect(renderer!.root.findAllByType(CredentialUnfreezeButton)).toHaveLength(0);
  } finally {
    act(() => renderer?.unmount());
    vi.useRealTimers();
  }
});

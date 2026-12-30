import { act, type ReactNode } from 'react';
import { create, type ReactTestRenderer } from 'react-test-renderer';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ToggleSwitch } from '@/components/ui/ToggleSwitch';
import { Button } from '@/components/ui/Button';
import { CodexServiceTierInput } from '@/components/providers/CodexServiceTierInput';
import { CredentialErrorPolicyInput } from '@/components/providers/CredentialErrorPolicyInput';
import { CodexCloakingSelect } from '@/components/providers/CodexCloakingSelect';
import { Input } from '@/components/ui/Input';
import { ModelInputList } from '@/components/ui/ModelInputList';
import { CodexEditDrawer } from './CodexEditDrawer';
import { RequestScopedErrorsEditor } from '@/features/aiProviders/RequestScopedErrorsEditor';

const mocks = vi.hoisted(() => ({
  t: (key: string) => key,
  getCodexConfigs: vi.fn(),
  updateCodexConfig: vi.fn(),
  updateConfigValue: vi.fn(),
  clearCache: vi.fn(),
  showNotification: vi.fn(),
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: mocks.t,
  }),
}));

vi.mock('@/components/ui/Drawer', () => ({
  Drawer: ({ open, children, footer }: { open: boolean; children: ReactNode; footer: ReactNode }) =>
    open ? <div>{children}{footer}</div> : null,
}));

vi.mock('@/services/api', () => ({
  apiCallApi: { request: vi.fn() },
  getApiCallErrorMessage: vi.fn(),
  modelsApi: { fetchV1ModelsViaApiCall: vi.fn() },
  providersApi: {
    getCodexConfigs: mocks.getCodexConfigs,
    updateCodexConfig: mocks.updateCodexConfig,
  },
}));

vi.mock('@/stores', () => ({
  useConfigStore: (selector: (state: Record<string, unknown>) => unknown) =>
    selector({
      updateConfigValue: mocks.updateConfigValue,
      clearCache: mocks.clearCache,
    }),
  useNotificationStore: () => ({ showNotification: mocks.showNotification }),
}));

describe('CodexEditDrawer', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('keeps turn guard off by default and saves only the edited provider settings', async () => {
    const original = { apiKey: 'key', baseUrl: 'https://custom.example' };
    mocks.getCodexConfigs.mockResolvedValue([original]);
    mocks.updateCodexConfig.mockResolvedValue({});
    let renderer!: ReactTestRenderer;
    await act(async () => { renderer = create(<CodexEditDrawer open editIndex={0} disabled={false} onClose={vi.fn()} onSaved={vi.fn()} />); });
    const toggle = () => renderer.root.findAllByType(ToggleSwitch).find((item) => item.props.label === 'turn_guard.enabled')!;
    const save = () => renderer.root.findAllByType(Button).find((button) => button.props.children === 'common.save')!;
    const edit = (field: string, value: string) => act(() => {
      renderer.root.findAllByType(Input).find((item) => item.props.label === 'turn_guard.' + field)!.props.onChange({ target: { value } });
    });
    expect(toggle().props.checked).toBe(false);
    act(() => toggle().props.onChange(true));
    edit('max-turns', '8');
    expect(save().props.disabled).toBe(true);
    edit('keep-recent-turns', '2');
    edit('token-budget', '32000');
    expect(save().props.disabled).toBe(false);
    act(() => toggle().props.onChange(false));
    await act(async () => { await save().props.onClick(); });
    expect(mocks.updateCodexConfig).toHaveBeenCalledWith(original, expect.objectContaining({
      turnGuard: { enabled: false, 'max-turns': 8, 'keep-recent-turns': 2, 'token-budget': 32000 },
    }), 0);
    act(() => renderer.unmount());
  });

  it('loads, edits, validates and clears custom retry rules', async () => {
    const rule = { status: 503, match: ['busy'], action: 'continue', retryCount: 2, retryIntervalSeconds: 3 };
    const original = { apiKey: 'key', baseUrl: 'https://example.com', requestScopedErrors: [rule] };
    mocks.getCodexConfigs.mockResolvedValue([original]);
    mocks.updateCodexConfig.mockResolvedValue({});
    let renderer!: ReactTestRenderer;
    await act(async () => { renderer = create(<CodexEditDrawer open editIndex={0} disabled={false} onClose={vi.fn()} onSaved={vi.fn()} />); });
    const editor = () => renderer.root.findByType(RequestScopedErrorsEditor);
    const save = () => renderer.root.findAllByType(Button).find((button) => button.props.children === 'common.save')!;
    expect(JSON.parse(editor().props.value)).toEqual([rule]);
    act(() => editor().props.onChange(JSON.stringify([{ ...rule, retryCount: -1 }])));
    expect(save().props.disabled).toBe(true);
    const updated = { ...rule, retryCount: 4 };
    act(() => editor().props.onChange(JSON.stringify([updated])));
    expect(save().props.disabled).toBe(false);
    await act(async () => { await save().props.onClick(); });
    expect(mocks.updateCodexConfig).toHaveBeenLastCalledWith(original, expect.objectContaining({ requestScopedErrors: [updated] }), 0);
    act(() => editor().props.onChange('[]'));
    await act(async () => { await save().props.onClick(); });
    expect(mocks.updateCodexConfig).toHaveBeenLastCalledWith(original, expect.objectContaining({ requestScopedErrors: [] }), 0);
    act(() => renderer.unmount());
  });

  it('loads and saves forced service tiers and error policy', async () => {
    const original = { apiKey: 'key', baseUrl: 'https://example.com', forceFast: true, forceUltrafast: false, errorPolicy: {} };
    mocks.getCodexConfigs.mockResolvedValue([original]);
    mocks.updateCodexConfig.mockResolvedValue({});
    let renderer!: ReactTestRenderer;
    await act(async () => { renderer = create(<CodexEditDrawer open editIndex={0} disabled={false} onClose={vi.fn()} onSaved={vi.fn()} />); });
    expect(renderer.root.findByType(CodexServiceTierInput).props.fast).toBe(true);
    expect(renderer.root.findByType(CredentialErrorPolicyInput).props.value).toEqual({});
    const policy = { 'disable-status-codes': [], 'cooldown-status-codes': [503], 'cooldown-seconds': 600 };
    act(() => { renderer.root.findByType(CodexServiceTierInput).props.onUltrafastChange(true); renderer.root.findByType(CredentialErrorPolicyInput).props.onChange(policy); });
    await act(async () => { await renderer.root.findAllByType(Button).find((button) => button.props.children === 'common.save')!.props.onClick(); });
    expect(mocks.updateCodexConfig).toHaveBeenCalledWith(original, expect.objectContaining({ forceFast: true, forceUltrafast: true, errorPolicy: policy }), 0);
    act(() => renderer.unmount());
  });

  it.each([true, false, undefined])('saves the selected cloaking policy %s', async (policy) => {
    const original = { apiKey: 'key', baseUrl: 'https://example.com', codexCloaking: false };
    mocks.getCodexConfigs.mockResolvedValue([original]);
    mocks.updateCodexConfig.mockResolvedValue({});
    let renderer!: ReactTestRenderer;
    await act(async () => {
      renderer = create(<CodexEditDrawer open editIndex={0} disabled={false} onClose={vi.fn()} onSaved={vi.fn()} />);
    });
    expect(renderer.root.findByType(CodexCloakingSelect).props.value).toBe(false);
    act(() => renderer.root.findByType(CodexCloakingSelect).props.onChange(policy));
    await act(async () => {
      const save = renderer.root.findAllByType(Button).find((button) => button.props.children === 'common.save');
      await save!.props.onClick();
    });
    expect(mocks.updateCodexConfig).toHaveBeenCalledWith(original, expect.objectContaining({ codexCloaking: policy }), 0);
    act(() => renderer.unmount());
  });

  it('loads full provider records so saved custom models are shown when reopened', async () => {
    mocks.getCodexConfigs.mockResolvedValue([
      {
        name: 'Primary route',
        apiKey: 'codex-key',
        baseUrl: 'https://codex.example/v1',
        models: [{ name: 'gpt-5.5-custom', alias: 'custom-codex' }],
      },
    ]);

    let renderer!: ReactTestRenderer;
    await act(async () => {
      renderer = create(
        <CodexEditDrawer open editIndex={0} disabled={false} onClose={vi.fn()} onSaved={vi.fn()} />
      );
      await Promise.resolve();
    });

    expect(mocks.getCodexConfigs).toHaveBeenCalledTimes(1);
    expect(
      renderer.root
        .findAllByType(Input)
        .find((input) => input.props.label === 'ai_providers.remark_name_label')?.props.value
    ).toBe('Primary route');
    expect(renderer.root.findByType(ModelInputList).props.entries).toEqual([
      { name: 'gpt-5.5-custom', alias: 'custom-codex' },
    ]);

    act(() => renderer.unmount());
  });
});

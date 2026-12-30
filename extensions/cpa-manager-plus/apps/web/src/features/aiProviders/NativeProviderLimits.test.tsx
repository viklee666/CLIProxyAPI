import { act } from 'react';
import { create, type ReactTestRenderer } from 'react-test-renderer';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Button } from '@/components/ui/Button';
import { ToggleSwitch } from '@/components/ui/ToggleSwitch';
import type { ProviderKeyConfig } from '@/types';
import { NativeProviderLimits } from './NativeProviderLimits';

const { getNativeProviderLimits, reenableProvider } = vi.hoisted(() => ({
  reenableProvider: vi.fn(),
  getNativeProviderLimits: vi.fn(async (kind: string): Promise<ProviderKeyConfig[]> => [
    { name: `${kind} first`, apiKey: `${kind}-secret`, authIndex: 'collision' },
    { name: `${kind} second`, apiKey: `${kind}-secret-2`, authIndex: 'collision' },
  ]),
}));
vi.mock('react-i18next', () => ({ useTranslation: () => ({ t: (key: string) => key }) }));
vi.mock('@/services/api', () => ({ providersApi: { getNativeProviderLimits }, authFilesApi: { reenableProvider } }));
vi.mock('@/stores', () => ({ useNotificationStore: () => ({ showNotification: vi.fn() }) }));
let renderer: ReactTestRenderer | undefined;
afterEach(() => { if (renderer) act(() => renderer?.unmount()); });

describe('native provider intelligence-test entry points', () => {
  it('restores an automatically disabled native credential through its enable switch', async () => {
    const original: ProviderKeyConfig = {
      apiKey: 'native-key',
      authIndex: 'native-index',
      credentialStatus: { id: 'native-disabled', disabled: true, statusMessage: 'automatically disabled after HTTP 503' },
    };
    getNativeProviderLimits
      .mockResolvedValueOnce([original])
      .mockResolvedValueOnce([])
      .mockResolvedValueOnce([{ ...original, credentialStatus: { id: 'native-disabled', disabled: false } }]);
    await act(async () => {
      renderer = create(<NativeProviderLimits disabled={false} onPelicanTargetsChange={vi.fn()} onPelicanTest={vi.fn()} />);
    });
    const findEnableToggle = () => renderer!.root.findAllByType(ToggleSwitch).find(
      (toggle) => toggle.props.label === 'ai_providers.config_toggle_label'
    )!;
    expect(findEnableToggle().props.checked).toBe(false);
    await act(async () => { await findEnableToggle().props.onChange(true); });
    expect(reenableProvider).toHaveBeenCalledWith('native-disabled', 'native-index');
    expect(findEnableToggle().props.checked).toBe(true);
  });

  it('publishes xAI and Meta targets for global selection and opens individual entries', async () => {
    const onPelicanTargetsChange = vi.fn();
    const onPelicanTest = vi.fn();
    await act(async () => { renderer = create(<NativeProviderLimits disabled={false} onPelicanTargetsChange={onPelicanTargetsChange} onPelicanTest={onPelicanTest} />); });
    const targets = onPelicanTargetsChange.mock.calls[0][0];
    expect(targets.map((target: { selector: unknown }) => target.selector)).toEqual([
      { provider_kind: 'xai', config_index: 0 }, { provider_kind: 'xai', config_index: 1 },
      { provider_kind: 'meta', config_index: 0 }, { provider_kind: 'meta', config_index: 1 },
    ]);
    const buttons = renderer!.root.findAllByType(Button).filter((button) => button.props.children === 'ai_providers.pelican_button');
    expect(buttons).toHaveLength(4);
    act(() => buttons[3].props.onClick());
    expect(onPelicanTest).toHaveBeenCalledWith([targets[3]]);
    expect(JSON.stringify(targets)).not.toContain('secret');
  });
});

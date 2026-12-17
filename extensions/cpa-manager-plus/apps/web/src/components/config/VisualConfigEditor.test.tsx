import { act, createElement } from 'react';
import { create, type ReactTestRenderer } from 'react-test-renderer';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Select } from '@/components/ui/Select';
import { ToggleSwitch } from '@/components/ui/ToggleSwitch';
import { DEFAULT_VISUAL_VALUES, type VisualConfigValues } from '@/types/visualConfig';
import { VisualConfigEditor } from './VisualConfigEditor';

vi.mock('react-i18next', () => ({ useTranslation: () => ({ t: (key: string) => key }) }));
vi.mock('@/hooks/useMediaQuery', () => ({ useMediaQuery: () => false }));
vi.mock('@/components/common/PageTransitionLayer', () => ({ usePageTransitionLayer: () => null }));
vi.mock('./VisualConfigEditorBlocks', () => ({
  ApiKeysCardEditor: () => null,
  PayloadFilterRulesEditor: () => null,
  PayloadRulesEditor: () => null,
  PluginStoreAuthEditor: () => null,
}));

let renderer: ReactTestRenderer | undefined;
afterEach(() => {
  act(() => renderer?.unmount());
  renderer = undefined;
});

const fingerprintLabel = 'config_management.visual.sections.headers.fingerprint_enabled';

function mount(mode: VisualConfigValues['codexFingerprintMode'], disabled = false) {
  const onChange = vi.fn();
  act(() => {
    renderer = create(createElement(VisualConfigEditor, {
      values: { ...DEFAULT_VISUAL_VALUES, codexFingerprintMode: mode },
      disabled,
      onChange,
    }));
  });
  const toggle = renderer!.root.findAllByType(ToggleSwitch).find((node) => node.props.ariaLabel === fingerprintLabel)!;
  const select = renderer!.root.findAllByType(Select).find((node) => node.props.options.some((option: { value: string }) => option.value === 'device'))!;
  return { onChange, toggle, select };
}

describe('Codex fingerprint configuration controls', () => {
  it('is off by default and enables Device + Session with the switch', () => {
    const { onChange, toggle, select } = mount('off');
    expect(toggle.props.checked).toBe(false);
    expect(select.props.disabled).toBe(true);
    act(() => toggle.props.onChange(true));
    expect(onChange).toHaveBeenLastCalledWith({ codexFingerprintMode: 'session' });
  });

  it('supports all strengths and an explicit off switch', () => {
    const { onChange, toggle, select } = mount('session');
    expect(toggle.props.checked).toBe(true);
    expect(select.props.disabled).toBe(false);
    expect(select.props.options.map((option: { value: string }) => option.value)).toEqual(['device', 'session', 'full']);
    act(() => select.props.onChange('full'));
    expect(onChange).toHaveBeenLastCalledWith({ codexFingerprintMode: 'full' });
    act(() => toggle.props.onChange(false));
    expect(onChange).toHaveBeenLastCalledWith({ codexFingerprintMode: 'off' });
  });

  it('respects read-only configuration state', () => {
    const { toggle, select } = mount('full', true);
    expect(toggle.props.disabled).toBe(true);
    expect(select.props.disabled).toBe(true);
  });
});

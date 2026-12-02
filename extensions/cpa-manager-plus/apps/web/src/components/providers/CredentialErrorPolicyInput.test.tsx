import { act, useState } from 'react';
import { create, type ReactTestRenderer } from 'react-test-renderer';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Button } from '@/components/ui/Button';
import { Input } from '@/components/ui/Input';
import { ToggleSwitch } from '@/components/ui/ToggleSwitch';
import type { CredentialErrorPolicy } from '@/types/provider';
import { CredentialErrorPolicyInput } from './CredentialErrorPolicyInput';
import { defaultCooldownCodes, defaultDisableCodes } from './credentialErrorPolicy';

vi.mock('react-i18next', () => ({ useTranslation: () => ({ t: (key: string) => key }) }));

let renderer: ReactTestRenderer;
const mountEditor = (initialValue?: CredentialErrorPolicy | null, disabled = false) => {
  const onChange = vi.fn();
  function Harness() {
    const [value, setValue] = useState(initialValue);
    return (
      <CredentialErrorPolicyInput
        value={value}
        disabled={disabled}
        onChange={(next) => {
          onChange(next);
          setValue(next);
        }}
      />
    );
  }
  act(() => {
    renderer = create(<Harness />);
  });
  return onChange;
};
const toggle = (action: 'cooldown' | 'disable') =>
  renderer.root
    .findAllByType(ToggleSwitch)
    .find((node) => node.props.label === `credential_policy.${action}_enabled`)!;
const input = (setting: string) =>
  renderer.root
    .findAllByType(Input)
    .find((node) => node.props.label === `credential_policy.${setting}`)!;

afterEach(() => {
  act(() => renderer.unmount());
});

describe('independent credential error policy switches', () => {
  it.each(['cooldown', 'disable'] as const)('enables only %s from an unset policy', (action) => {
    const onChange = mountEditor(null);
    expect(toggle('cooldown').props.checked).toBe(false);
    expect(toggle('disable').props.checked).toBe(false);
    act(() => toggle(action).props.onChange(true));
    expect(onChange).toHaveBeenLastCalledWith({
      'cooldown-enabled': action === 'cooldown',
      'disable-enabled': action === 'disable',
    });
    expect(toggle('cooldown').props.checked).toBe(action === 'cooldown');
    expect(toggle('disable').props.checked).toBe(action === 'disable');
    expect(input(`${action}_codes`).props.value).toBe(
      (action === 'cooldown' ? defaultCooldownCodes : defaultDisableCodes).join(', ')
    );
    expect(Boolean(input('cooldown_seconds'))).toBe(action === 'cooldown');
  });

  it.each([
    [{}, true, true],
    [{ 'cooldown-status-codes': [], 'disable-status-codes': [402] }, false, true],
    [{ 'cooldown-status-codes': [429], 'disable-status-codes': [] }, true, false],
    [{ 'cooldown-status-codes': [], 'disable-status-codes': [] }, false, false],
    [
      { 'cooldown-enabled': false, 'disable-enabled': true, 'cooldown-status-codes': [418] },
      false,
      true,
    ],
  ] as const)('preserves existing policy behavior for %j', (policy, cooldown, disable) => {
    mountEditor(JSON.parse(JSON.stringify(policy)));
    expect(toggle('cooldown').props.checked).toBe(cooldown);
    expect(toggle('disable').props.checked).toBe(disable);
  });

  it('retains both lists and duration when toggles are saved, reopened, and enabled again', () => {
    const original = {
      'cooldown-status-codes': [418, 429],
      'disable-status-codes': [403],
      'cooldown-seconds': 90,
    };
    const onChange = mountEditor(original);
    act(() => toggle('cooldown').props.onChange(false));
    expect(toggle('disable').props.checked).toBe(true);
    act(() => toggle('disable').props.onChange(false));
    const saved = onChange.mock.lastCall![0];
    expect(saved).toEqual({ ...original, 'cooldown-enabled': false, 'disable-enabled': false });
    act(() => renderer.unmount());
    mountEditor(JSON.parse(JSON.stringify(saved)));
    expect(toggle('cooldown').props.checked).toBe(false);
    expect(toggle('disable').props.checked).toBe(false);
    act(() => toggle('cooldown').props.onChange(true));
    expect(input('cooldown_codes').props.value).toBe('418, 429');
    expect(input('cooldown_seconds').props.value).toBe(90);
    expect(toggle('disable').props.checked).toBe(false);
    act(() => toggle('disable').props.onChange(true));
    expect(input('disable_codes').props.value).toBe('403');
  });

  it.each(['cooldown', 'disable'] as const)(
    'keeps the %s editor open when its list is cleared',
    (action) => {
      const onChange = mountEditor({});
      act(() => input(`${action}_codes`).props.onChange({ target: { value: '' } }));
      expect(toggle(action).props.checked).toBe(true);
      expect(input(`${action}_codes`).props.value).toBe('');
      expect(onChange).toHaveBeenLastCalledWith({
        [`${action}-enabled`]: true,
        [`${action}-status-codes`]: [],
      });
      act(() => input(`${action}_codes`).props.onChange({ target: { value: '418, 429' } }));
      expect(onChange).toHaveBeenLastCalledWith({
        [`${action}-enabled`]: true,
        [`${action}-status-codes`]: [418, 429],
      });
    }
  );

  it('can restore inherited or default handling after both switches are turned off', () => {
    const onChange = mountEditor({ 'cooldown-enabled': false, 'disable-enabled': false });
    act(() => renderer.root.findByType(Button).props.onClick());
    expect(onChange).toHaveBeenLastCalledWith(null);
    expect(renderer.root.findAllByType(Button)).toHaveLength(0);
    expect(toggle('cooldown').props.checked).toBe(false);
    expect(toggle('disable').props.checked).toBe(false);
  });

  it('disables both switches and inputs while saving', () => {
    mountEditor({}, true);
    for (const control of renderer.root.findAllByType(ToggleSwitch))
      expect(control.props.disabled).toBe(true);
    for (const control of renderer.root.findAllByType(Input))
      expect(control.props.disabled).toBe(true);
    expect(renderer.root.findByType(Button).props.disabled).toBe(true);
  });
});

import { act } from 'react';
import { create, type ReactTestRenderer } from 'react-test-renderer';
import { describe, expect, it, vi } from 'vitest';
import { ModelInputList } from '@/components/ui/ModelInputList';
import { ToggleSwitch } from '@/components/ui/ToggleSwitch';
import { ProviderEditor, ProviderSection } from './ProviderEditor';
import { OpenAIKeyActions } from './OpenAIKeyActions';
import { CredentialErrorPolicyInput } from './CredentialErrorPolicyInput';

vi.mock('react-i18next', () => ({ useTranslation: () => ({ t: (key: string) => key }) }));

describe('ProviderEditor', () => {
  it('keeps drafts when switching panels and marks invalid settings outside the visible tab', () => {
    let renderer!: ReactTestRenderer;
    const models = [
      { name: 'test', alias: '' },
      { name: '  ', alias: '' },
    ];
    act(() => {
      renderer = create(
        <ProviderEditor form={{ rpmLimit: -1 }} models={models}>
          <ProviderSection tab="connection">
            <OpenAIKeyActions onChange={vi.fn()} disabled={false}>
              Test
            </OpenAIKeyActions>
          </ProviderSection>
          <ProviderSection tab="policies">Limits</ProviderSection>
          <ProviderSection tab="models">Models</ProviderSection>
          <ProviderSection tab="advanced">Headers</ProviderSection>
        </ProviderEditor>
      );
    });
    const tabs = renderer.root.findAllByProps({ role: 'tab' });
    const panels = renderer.root.findAllByProps({ role: 'tabpanel' });
    expect(tabs[0].props['aria-selected']).toBe(true);
    expect(tabs[1].findAllByType('span').some((span) => span.children[0] === '1')).toBe(true);
    expect(tabs[2].findByProps({ role: 'img' }).props['aria-label']).toBe(
      'ai_providers.editor.invalid'
    );
    expect(renderer.root.findAllByType(CredentialErrorPolicyInput)).toHaveLength(0);
    act(() => panels[0].findByType('button').props.onClick());
    act(() => tabs[2].props.onClick());
    expect(panels.map((panel) => panel.props.hidden)).toEqual([true, true, false, true]);
    act(() => tabs[0].props.onClick());
    expect(panels[0].findAllByType(CredentialErrorPolicyInput)).toHaveLength(1);
    act(() => renderer.unmount());
  });

  it('edits model options and removes the original row when filtering by alias', () => {
    const models = Array.from({ length: 12 }, (_, i) => ({
      name: `model-${i}`,
      alias: `alias-${i}`,
    }));
    const onChange = vi.fn();
    let renderer!: ReactTestRenderer;
    act(() => {
      renderer = create(
        <ModelInputList compact entries={models} onChange={onChange} showForceMapping />
      );
    });
    expect(renderer.root.findAllByType(ToggleSwitch)).toHaveLength(0);
    act(() =>
      renderer.root.findByProps({ type: 'search' }).props.onChange({ target: { value: 'ALIAS-9' } })
    );
    const buttons = renderer.root.findAllByType('button');
    expect(buttons).toHaveLength(2);
    act(() => buttons[0].props.onClick());
    act(() => renderer.root.findByType(ToggleSwitch).props.onChange(true));
    expect(onChange.mock.lastCall?.[0][9]).toEqual({ ...models[9], forceMapping: true });
    act(() => buttons[1].props.onClick());
    expect(onChange.mock.lastCall?.[0]).toEqual(models.filter((_, index) => index !== 9));
    act(() => renderer.unmount());
  });
});

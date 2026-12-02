import { act } from 'react';
import { create, type ReactTestRenderer } from 'react-test-renderer';
import { describe, expect, it, vi } from 'vitest';
import { Button } from '@/components/ui/Button';
import { CredentialUnfreezeButton } from './CredentialUnfreezeButton';

vi.mock('react-i18next', () => ({ useTranslation: () => ({ t: (key: string) => key }) }));

describe('CredentialUnfreezeButton', () => {
  it('waits for the reset before refreshing and prevents repeated clicks', async () => {
    let resolve!: () => void;
    const reset = vi.fn(
      () =>
        new Promise<void>((done) => {
          resolve = done;
        })
    );
    const refresh = vi.fn();
    let renderer!: ReactTestRenderer;
    act(() => {
      renderer = create(<CredentialUnfreezeButton onUnfreeze={reset} onComplete={refresh} />);
    });
    let pending!: Promise<void>;
    act(() => {
      pending = renderer.root.findByType(Button).props.onClick();
    });
    expect(renderer.root.findByType(Button).props.disabled).toBe(true);
    expect(refresh).not.toHaveBeenCalled();
    await act(async () => {
      resolve();
      await pending;
    });
    expect(refresh).toHaveBeenCalledOnce();
    expect(renderer.root.findByType(Button).props.disabled).toBe(false);
    act(() => renderer.unmount());
  });

  it('shows failures without reporting a successful reset', async () => {
    const refresh = vi.fn();
    let renderer!: ReactTestRenderer;
    act(() => {
      renderer = create(
        <CredentialUnfreezeButton
          onUnfreeze={async () => {
            throw new Error('reset failed');
          }}
          onComplete={refresh}
        />
      );
    });
    await act(async () => {
      await renderer.root.findByType(Button).props.onClick();
    });
    expect(renderer.root.findByProps({ role: 'alert' }).children.join('')).toContain(
      'reset failed'
    );
    expect(refresh).not.toHaveBeenCalled();
    expect(renderer.root.findByType(Button).props.disabled).toBe(false);
    act(() => renderer.unmount());
  });
});

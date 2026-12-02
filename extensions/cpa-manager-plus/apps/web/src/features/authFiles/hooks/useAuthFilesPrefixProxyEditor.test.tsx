import { act, useLayoutEffect } from 'react';
import { create, type ReactTestRenderer } from 'react-test-renderer';
import { describe, expect, it, vi } from 'vitest';
import {
  useAuthFilesPrefixProxyEditor,
  type UseAuthFilesPrefixProxyEditorResult,
} from './useAuthFilesPrefixProxyEditor';

const mocks = vi.hoisted(() => ({
  downloadText: vi.fn(),
  patchFields: vi.fn(),
  notify: vi.fn(),
}));
vi.mock('react-i18next', () => ({ useTranslation: () => ({ t: (key: string) => key }) }));
vi.mock('@/services/api', () => ({ authFilesApi: mocks }));
vi.mock('@/stores', () => ({
  useNotificationStore: (select: (state: object) => unknown) =>
    select({ showNotification: mocks.notify }),
}));

describe('OAuth credential cloaking editor', () => {
  it('saves tier and independent error policy switches without rewriting tokens, and restores default handling', async () => {
    vi.clearAllMocks();
    mocks.downloadText.mockResolvedValue(JSON.stringify({ type: 'codex', refresh_token: 'keep' }));
    mocks.patchFields.mockResolvedValue({});
    let result!: UseAuthFilesPrefixProxyEditorResult;
    function Harness() {
      const editor = useAuthFilesPrefixProxyEditor({ disableControls: false, loadFiles: async () => {} });
      useLayoutEffect(() => { result = editor; });
      return null;
    }
    let renderer!: ReactTestRenderer;
    act(() => { renderer = create(<Harness />); });
    await act(async () => { await result.openPrefixProxyEditor({ name: 'codex.json', type: 'codex' }); });
    const policy = { 'cooldown-enabled': true, 'disable-enabled': false, 'cooldown-status-codes': [418], 'disable-status-codes': [503], 'cooldown-seconds': 90 };
    act(() => { result.handlePrefixProxyChange('forceFast', true); result.handlePrefixProxyChange('forceUltrafast', true); result.handlePrefixProxyChange('errorPolicy', policy); });
    expect(result.prefixProxyDirty).toBe(true);
    expect(JSON.parse(result.prefixProxyUpdatedText)).toMatchObject({ refresh_token: 'keep', error_policy: policy, force_fast: true, force_ultrafast: true });
    await act(async () => { await result.handlePrefixProxySave(); });
    expect(mocks.patchFields).toHaveBeenLastCalledWith('codex.json', { error_policy: policy, force_fast: true, force_ultrafast: true });
    mocks.downloadText.mockResolvedValue(JSON.stringify({ type: 'codex', error_policy: policy }));
    await act(async () => { await result.openPrefixProxyEditor({ name: 'codex.json', type: 'codex' }); });
    act(() => { result.handlePrefixProxyChange('errorPolicy', null); });
    expect(JSON.parse(result.prefixProxyUpdatedText).error_policy).toBeUndefined();
    await act(async () => { await result.handlePrefixProxySave(); });
    expect(mocks.patchFields).toHaveBeenLastCalledWith('codex.json', { error_policy: null });
    act(() => renderer.unmount());
  });
  it.each([true, false, 'inherit'] as const)(
    'previews and saves %s without rewriting OAuth tokens',
    async (policy) => {
      vi.clearAllMocks();
      mocks.downloadText.mockResolvedValue(
        JSON.stringify({ type: 'codex', codex_cloaking: policy !== true, refresh_token: 'keep' })
      );
      mocks.patchFields.mockResolvedValue({});
      let result!: UseAuthFilesPrefixProxyEditorResult;
      const loadFiles = vi.fn().mockResolvedValue(undefined);
      function Harness() {
        const editor = useAuthFilesPrefixProxyEditor({ disableControls: false, loadFiles });
        useLayoutEffect(() => { result = editor; });
        return null;
      }
      let renderer!: ReactTestRenderer;
      act(() => {
        renderer = create(<Harness />);
      });
      await act(async () => {
        await result.openPrefixProxyEditor({ name: 'codex.json', type: 'codex' });
      });
      expect(result.prefixProxyDirty).toBe(false);
      act(() => {
        result.handlePrefixProxyChange('codexCloaking', policy);
      });
      expect(result.prefixProxyDirty).toBe(true);
      const preview = JSON.parse(result.prefixProxyUpdatedText);
      expect(preview.codex_cloaking).toBe(policy === 'inherit' ? undefined : policy);
      expect(preview.refresh_token).toBe('keep');
      await act(async () => {
        await result.handlePrefixProxySave();
      });
      expect(mocks.patchFields).toHaveBeenCalledWith('codex.json', {
        codex_cloaking: policy === 'inherit' ? null : policy,
      });
      expect(loadFiles).toHaveBeenCalledOnce();
      act(() => renderer.unmount());
    }
  );
});

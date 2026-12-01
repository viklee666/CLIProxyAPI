import { act } from 'react';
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
        result = useAuthFilesPrefixProxyEditor({ disableControls: false, loadFiles });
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

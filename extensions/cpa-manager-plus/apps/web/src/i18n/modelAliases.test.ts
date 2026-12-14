import { createInstance } from 'i18next';
import { describe, expect, it } from 'vitest';
import authEditor from '@/features/authFiles/components/AuthFilesPrefixProxyEditorModal.tsx?raw';
import groupEditor from '@/features/clientAccess/ClientGroupsPage.tsx?raw';
import keyEditor from '@/features/clientAccess/ClientKeysPage.tsx?raw';
import en from './locales/en.json';
import ru from './locales/ru.json';
import zhCN from './locales/zh-CN.json';
import zhTW from './locales/zh-TW.json';

const locales = { 'zh-CN': zhCN, 'zh-TW': zhTW, en, ru };
const keys = new Set(
  [authEditor, groupEditor, keyEditor].flatMap((source) =>
    Array.from(source.matchAll(/\bt\(\s*['"]([\w.]+)['"]/g), (match) => match[1])
  )
);

describe('model mapping editors', () => {
  it.each(Object.entries(locales))('resolves labels in %s without fallback', async (lng, translation) => {
    const i18n = createInstance();
    await i18n.init({ lng, fallbackLng: false, resources: { [lng]: { translation } } });
    for (const key of keys) {
      const label = i18n.t(key);
      expect(label, key).not.toBe(key);
      expect(label, key).toMatch(/\S/);
    }
  });
});

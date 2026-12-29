import { act } from 'react';
import { create, type ReactTestInstance, type ReactTestRenderer } from 'react-test-renderer';
import { describe, expect, it, vi } from 'vitest';
import type { QuotaCooldownInfo } from '@/services/api/usageService';
import type { AuthFileItem } from '@/types';
import { CredentialUnfreezeButton } from '@/components/providers/CredentialUnfreezeButton';
import { AuthFileCard } from './AuthFileCard';

vi.mock('react-i18next', () => ({
  initReactI18next: { type: '3rdParty', init: () => {} },
  useTranslation: () => ({
    t: (key: string, options?: Record<string, unknown>) => {
      if (key === 'common.not_set') return 'Not set';
      return options ? `${key}:${JSON.stringify(options)}` : key;
    },
  }),
}));

const file: AuthFileItem = {
  name: 'credential.json',
  type: 'xai',
  disabled: true,
};

const renderCard = (quotaCooldown: QuotaCooldownInfo): ReactTestRenderer => {
  let renderer!: ReactTestRenderer;
  act(() => {
    renderer = create(
      <AuthFileCard
        file={{ ...file, type: quotaCooldown.provider ?? file.type }}
        compact
        selected={false}
        resolvedTheme="dark"
        disableControls={false}
        deleting={null}
        statusUpdating={{}}
        statusBarCache={new Map()}
        quotaCooldown={quotaCooldown}
        onShowModels={vi.fn()}
        onDownload={vi.fn()}
        onOpenPrefixProxyEditor={vi.fn()}
        onDelete={vi.fn()}
        onToggleStatus={vi.fn()}
        onToggleSelect={vi.fn()}
      />
    );
  });
  return renderer;
};

const findCooldownBadge = (renderer: ReactTestRenderer): ReactTestInstance => {
  const badge = renderer.root.findAllByType('span').find((node) => {
    const title = node.props.title;
    return typeof title === 'string' && title.startsWith('auth_files.quota_cooldown_badge_title_');
  });
  if (!badge) throw new Error('Quota cooldown badge not found');
  return badge;
};

const textContent = (node: ReactTestInstance): string =>
  node.children
    .map((child) => (typeof child === 'string' || typeof child === 'number' ? String(child) : ''))
    .join('');

describe('AuthFileCard quota cooldown presentation', () => {
  it('offers unfreeze only for enabled credentials with an active local cooldown', () => {
    let renderer!: ReactTestRenderer;
    const props = { compact: true, selected: false, resolvedTheme: 'dark' as const, disableControls: false, deleting: null, statusUpdating: {}, statusBarCache: new Map(), onShowModels: vi.fn(), onDownload: vi.fn(), onOpenPrefixProxyEditor: vi.fn(), onDelete: vi.fn(), onToggleStatus: vi.fn(), onToggleSelect: vi.fn(), onUnfrozen: vi.fn() };
    const coolingFile = { name: 'oauth.json', type: 'codex', auth_index: 'oauth-index', cooldowns: [{ retry_at: new Date(Date.now() + 600000).toISOString() }] };
    act(() => { renderer = create(<AuthFileCard {...props} file={coolingFile} />); });
    expect(renderer.root.findByType(CredentialUnfreezeButton).props.onComplete).toBe(props.onUnfrozen);
    act(() => { renderer.update(<AuthFileCard {...props} file={{ ...coolingFile, disabled: true }} />); });
    expect(renderer.root.findAllByType(CredentialUnfreezeButton)).toHaveLength(0);
    act(() => { renderer.update(<AuthFileCard {...props} file={{ ...coolingFile, cooldowns: [] }} />); });
    expect(renderer.root.findAllByType(CredentialUnfreezeButton)).toHaveLength(0);
    act(() => renderer.unmount());
  });
  it('renders xAI cooldown as event-driven xAI automation', () => {
    const badge = findCooldownBadge(
      renderCard({
        authFileName: file.name,
        provider: 'xai',
        owner: 'cpamp_xai_free_usage',
        disabledAtMs: 1_900_000_000_000,
        recoverAtMs: 2_000_000_000_000,
      })
    );

    expect(textContent(badge)).toContain('auth_files.quota_cooldown_badge_xai');
    expect(badge.props.title).toContain('auth_files.quota_cooldown_badge_title_xai');
    expect(badge.props.title).not.toContain('"disabledAt":"Not set"');
  });

  it('renders Codex cooldown with the Codex reset-time policy', () => {
    const badge = findCooldownBadge(
      renderCard({
        authFileName: file.name,
        provider: 'codex',
        owner: 'cpamp_usage_429',
        disabledAtMs: 1_900_000_000_000,
        recoverAtMs: 2_000_000_000_000,
      })
    );

    expect(textContent(badge)).toContain('auth_files.quota_cooldown_badge_codex');
    expect(badge.props.title).toContain('auth_files.quota_cooldown_badge_title_codex');
  });

  it('renders the provider name for generic quota cooldown automation', () => {
    const badge = findCooldownBadge(
      renderCard({
        authFileName: 'custom.json',
        provider: 'custom-upstream',
        owner: 'future-owner',
        recoverAtMs: 2_000_000_000_000,
      })
    );

    expect(textContent(badge)).toContain('auth_files.quota_cooldown_badge_provider');
    expect(textContent(badge)).toContain('"provider":"custom-upstream"');
    expect(badge.props.title).toContain('custom-upstream');
  });

  it('uses the localized not-set value when disabled time is absent', () => {
    const badge = findCooldownBadge(
      renderCard({
        authFileName: file.name,
        provider: 'xai',
        owner: 'cpamp_xai_free_usage',
        recoverAtMs: 2_000_000_000_000,
      })
    );

    expect(badge.props.title).toContain('"disabledAt":"Not set"');
  });
});

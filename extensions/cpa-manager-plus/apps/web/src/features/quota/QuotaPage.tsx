/**
 * Quota management page - coordinates the three quota sections.
 */

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useHeaderRefresh } from '@/hooks/useHeaderRefresh';
import { usePanelFeatureAvailability } from '@/hooks/usePanelFeatureAvailability';
import { useAuthStore } from '@/stores';
import {
  applyCredentialStatuses,
  useCredentialStatusStore,
} from '@/stores/useCredentialStatusStore';
import { authFilesApi, configFileApi } from '@/services/api';
import {
  monitoringAnalyticsApi,
  type UsageHeaderSnapshot,
} from '@/services/api/usageService';
import { buildUsageHeaderSnapshotLookup } from '@/utils/usageHeaderSnapshots';
import { Input } from '@/components/ui/Input';
import { Select } from '@/components/ui/Select';
import { IconSearch } from '@/components/ui/icons';
import {
  QuotaSection,
  ANTIGRAVITY_CONFIG,
  CLAUDE_CONFIG,
  CODEX_CONFIG,
  KIMI_CONFIG,
  XAI_CONFIG
} from '@/components/quota';
import { CodexReauthDialog } from '@/features/oauth/CodexReauthDialog';
import {
  createCodexReauthTargetFromAuthFile,
  type CodexReauthTarget,
} from '@/features/oauth/codexReauthModel';
import type { QuotaSortMode } from '@/components/quota/quotaConfigs';
import type { AuthFileItem } from '@/types';
import {
  DEFAULT_QUOTA_ACCOUNT_DISPLAY_MODE,
  readQuotaPageUiState,
  writeQuotaPageUiState,
  type QuotaSectionType,
  type QuotaSectionViewMode,
  type QuotaAccountDisplayMode,
} from './quotaPageUiState';
import styles from './QuotaPage.module.scss';

export function QuotaPage() {
  const { t } = useTranslation();
  const connectionStatus = useAuthStore((state) => state.connectionStatus);
  const managementKey = useAuthStore((state) => state.managementKey);
  const featureAvailability = usePanelFeatureAvailability();
  const managerServiceBase = featureAvailability.managerServiceBase;
  const initialUiState = useRef(readQuotaPageUiState());

  const [files, setFiles] = useState<AuthFileItem[]>([]);
  const credentialStatuses = useCredentialStatusStore((state) => state.snapshots);
  const syncedFiles = useMemo(
    () => applyCredentialStatuses(files, credentialStatuses),
    [credentialStatuses, files]
  );
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [searchQuery, setSearchQuery] = useState(() => initialUiState.current.searchQuery);
  const [sortMode, setSortMode] = useState<QuotaSortMode>(() => initialUiState.current.sortMode);
  const [sectionViewModes, setSectionViewModes] = useState(() => ({
    ...initialUiState.current.sectionViewModes,
  }));
  const [codexReauthTarget, setCodexReauthTarget] = useState<CodexReauthTarget | null>(null);
  const [headerSnapshots, setHeaderSnapshots] = useState<UsageHeaderSnapshot[]>([]);
  const [accountDisplayModes, setAccountDisplayModes] = useState(() => ({
    ...initialUiState.current.accountDisplayModes,
  }));

  const disableControls = connectionStatus !== 'connected';
  const sortOptions = useMemo(
    () => [
      { value: 'default', label: t('quota_management.sort_default') },
      { value: 'name-asc', label: t('quota_management.sort_name_asc') },
      { value: 'plan-desc', label: t('quota_management.sort_plan_desc') },
      { value: 'plan-asc', label: t('quota_management.sort_plan_asc') }
    ],
    [t]
  );

  const loadConfig = useCallback(async () => {
    try {
      await configFileApi.fetchConfigYaml();
    } catch (err: unknown) {
      const errorMessage = err instanceof Error ? err.message : t('notification.refresh_failed');
      setError((prev) => prev || errorMessage);
    }
  }, [t]);

  const loadFiles = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const data = await authFilesApi.listSummary();
      setFiles(data?.files || []);
    } catch (err: unknown) {
      const errorMessage = err instanceof Error ? err.message : t('notification.refresh_failed');
      setError(errorMessage);
    } finally {
      setLoading(false);
    }
  }, [t]);

  const loadHeaderSnapshots = useCallback(async () => {
    if (!managerServiceBase) {
      setHeaderSnapshots([]);
      return;
    }
    try {
      const response = await monitoringAnalyticsApi.getHeaderSnapshots(
        managerServiceBase,
        managementKey
      );
      setHeaderSnapshots(response.items ?? []);
    } catch {
      setHeaderSnapshots((current) => current);
    }
  }, [managementKey, managerServiceBase]);

  const handleHeaderRefresh = useCallback(async () => {
    await Promise.all([loadConfig(), loadFiles()]);
    void loadHeaderSnapshots();
  }, [loadConfig, loadFiles, loadHeaderSnapshots]);

  useHeaderRefresh(handleHeaderRefresh);

  useEffect(() => {
    void handleHeaderRefresh();
  }, [handleHeaderRefresh]);

  const headerSnapshotLookup = useMemo(
    () => buildUsageHeaderSnapshotLookup(headerSnapshots),
    [headerSnapshots]
  );

  useEffect(() => {
    writeQuotaPageUiState({
      searchQuery,
      sortMode,
      sectionViewModes,
      accountDisplayModes,
    });
  }, [accountDisplayModes, searchQuery, sectionViewModes, sortMode]);

  const getSectionViewMode = useCallback(
    (sectionType: QuotaSectionType): QuotaSectionViewMode =>
      sectionViewModes[sectionType] ?? 'paged',
    [sectionViewModes]
  );

  const setSectionViewMode = useCallback(
    (sectionType: QuotaSectionType, viewMode: QuotaSectionViewMode) => {
      setSectionViewModes((current) => ({
        ...current,
        [sectionType]: viewMode,
      }));
    },
    []
  );

  const handleCodexReauthSuccess = useCallback(async () => {
    await loadFiles();
  }, [loadFiles]);

  const getAccountDisplayMode = useCallback(
    (sectionType: QuotaSectionType): QuotaAccountDisplayMode =>
      accountDisplayModes[sectionType] ?? DEFAULT_QUOTA_ACCOUNT_DISPLAY_MODE,
    [accountDisplayModes]
  );

  const setAccountDisplayMode = useCallback(
    (sectionType: QuotaSectionType, mode: QuotaAccountDisplayMode) => {
      setAccountDisplayModes((current) => ({
        ...current,
        [sectionType]: mode,
      }));
    },
    []
  );

  const [activeProviderTab, setActiveProviderTab] = useState<string>('all');

  const quotaMeta = useMemo(
    () =>
      [
        { type: CODEX_CONFIG.type, i18nPrefix: CODEX_CONFIG.i18nPrefix, count: syncedFiles.filter((file) => CODEX_CONFIG.filterFn(file)).length },
        { type: CLAUDE_CONFIG.type, i18nPrefix: CLAUDE_CONFIG.i18nPrefix, count: syncedFiles.filter((file) => CLAUDE_CONFIG.filterFn(file)).length },
        { type: ANTIGRAVITY_CONFIG.type, i18nPrefix: ANTIGRAVITY_CONFIG.i18nPrefix, count: syncedFiles.filter((file) => ANTIGRAVITY_CONFIG.filterFn(file)).length },
        { type: KIMI_CONFIG.type, i18nPrefix: KIMI_CONFIG.i18nPrefix, count: syncedFiles.filter((file) => KIMI_CONFIG.filterFn(file)).length },
        { type: XAI_CONFIG.type, i18nPrefix: XAI_CONFIG.i18nPrefix, count: syncedFiles.filter((file) => XAI_CONFIG.filterFn(file)).length },
      ].sort((a, b) => (b.count > 0 ? 1 : 0) - (a.count > 0 ? 1 : 0)),
    [syncedFiles]
  );

  const allEmpty = quotaMeta.every((item) => item.count === 0);
  const shouldShowSection = (type: QuotaSectionType, count: number) =>
    activeProviderTab === 'all' ? count > 0 || loading || allEmpty : activeProviderTab === type;

  const renderSection = (type: QuotaSectionType) => {
    switch (type) {
      case CODEX_CONFIG.type:
        return (
          <QuotaSection
            key={CODEX_CONFIG.type}
            config={CODEX_CONFIG}
            files={syncedFiles}
            loading={loading}
            disabled={disableControls}
            searchQuery={searchQuery}
            sortMode={sortMode}
            viewMode={getSectionViewMode(CODEX_CONFIG.type)}
            onViewModeChange={(viewMode) => setSectionViewMode(CODEX_CONFIG.type, viewMode)}
            onReauthAccount={(file) => setCodexReauthTarget(createCodexReauthTargetFromAuthFile(file))}
            accountDisplayMode={getAccountDisplayMode(CODEX_CONFIG.type)}
            onAccountDisplayModeChange={(mode) => setAccountDisplayMode(CODEX_CONFIG.type, mode)}
            headerSnapshotLookup={headerSnapshotLookup}
          />
        );
      case CLAUDE_CONFIG.type:
        return (
          <QuotaSection
            key={CLAUDE_CONFIG.type}
            config={CLAUDE_CONFIG}
            files={syncedFiles}
            loading={loading}
            disabled={disableControls}
            searchQuery={searchQuery}
            sortMode={sortMode}
            viewMode={getSectionViewMode(CLAUDE_CONFIG.type)}
            onViewModeChange={(viewMode) => setSectionViewMode(CLAUDE_CONFIG.type, viewMode)}
            accountDisplayMode={getAccountDisplayMode(CLAUDE_CONFIG.type)}
            onAccountDisplayModeChange={(mode) => setAccountDisplayMode(CLAUDE_CONFIG.type, mode)}
          />
        );
      case ANTIGRAVITY_CONFIG.type:
        return (
          <QuotaSection
            key={ANTIGRAVITY_CONFIG.type}
            config={ANTIGRAVITY_CONFIG}
            files={syncedFiles}
            loading={loading}
            disabled={disableControls}
            searchQuery={searchQuery}
            sortMode={sortMode}
            viewMode={getSectionViewMode(ANTIGRAVITY_CONFIG.type)}
            onViewModeChange={(viewMode) => setSectionViewMode(ANTIGRAVITY_CONFIG.type, viewMode)}
            accountDisplayMode={getAccountDisplayMode(ANTIGRAVITY_CONFIG.type)}
            onAccountDisplayModeChange={(mode) => setAccountDisplayMode(ANTIGRAVITY_CONFIG.type, mode)}
          />
        );
      case KIMI_CONFIG.type:
        return (
          <QuotaSection
            key={KIMI_CONFIG.type}
            config={KIMI_CONFIG}
            files={syncedFiles}
            loading={loading}
            disabled={disableControls}
            searchQuery={searchQuery}
            sortMode={sortMode}
            viewMode={getSectionViewMode(KIMI_CONFIG.type)}
            onViewModeChange={(viewMode) => setSectionViewMode(KIMI_CONFIG.type, viewMode)}
            accountDisplayMode={getAccountDisplayMode(KIMI_CONFIG.type)}
            onAccountDisplayModeChange={(mode) => setAccountDisplayMode(KIMI_CONFIG.type, mode)}
          />
        );
      case XAI_CONFIG.type:
        return (
          <QuotaSection
            key={XAI_CONFIG.type}
            config={XAI_CONFIG}
            files={syncedFiles}
            loading={loading}
            disabled={disableControls}
            searchQuery={searchQuery}
            sortMode={sortMode}
            viewMode={getSectionViewMode(XAI_CONFIG.type)}
            onViewModeChange={(viewMode) => setSectionViewMode(XAI_CONFIG.type, viewMode)}
            accountDisplayMode={getAccountDisplayMode(XAI_CONFIG.type)}
            onAccountDisplayModeChange={(mode) => setAccountDisplayMode(XAI_CONFIG.type, mode)}
          />
        );
      default:
        return null;
    }
  };

  return (
    <div className={styles.container}>
      {error && <div className={styles.errorBox}>{error}</div>}

      <div
        style={{
          display: 'flex',
          flexWrap: 'wrap',
          gap: 8,
          alignItems: 'center',
        }}
      >
        <button
          type="button"
          className={`btn btn-sm ${activeProviderTab === 'all' ? 'btn-primary' : 'btn-secondary'}`}
          onClick={() => setActiveProviderTab('all')}
        >
          {t('common.all', { defaultValue: 'All' })} ({syncedFiles.length})
        </button>
        {quotaMeta.map(({ type, i18nPrefix, count }) => (
          <button
            key={type}
            type="button"
            className={`btn btn-sm ${activeProviderTab === type ? 'btn-primary' : 'btn-secondary'}`}
            onClick={() => setActiveProviderTab(type)}
            style={count === 0 && activeProviderTab !== type ? { opacity: 0.6 } : undefined}
          >
            {t(`${i18nPrefix}.title`, { defaultValue: type })} ({count})
          </button>
        ))}
      </div>

      <div className={styles.toolbar}>
        <div className={styles.toolbarField}>
          <Input
            label={t('quota_management.search_label')}
            value={searchQuery}
            onChange={(event) => setSearchQuery(event.target.value)}
            placeholder={t('quota_management.search_placeholder')}
            rightElement={<IconSearch size={16} />}
            aria-label={t('quota_management.search_label')}
          />
        </div>
        <div className={`${styles.toolbarField} ${styles.sortField}`}>
          <label htmlFor="quota-sort-mode" className={styles.toolbarLabel}>
            {t('quota_management.sort_label')}
          </label>
          <Select
            id="quota-sort-mode"
            value={sortMode}
            options={sortOptions}
            onChange={(value) => setSortMode(value as QuotaSortMode)}
            ariaLabel={t('quota_management.sort_label')}
            fullWidth
          />
        </div>
      </div>

      {quotaMeta
        .filter(({ type, count }) => shouldShowSection(type, count))
        .map(({ type }) => renderSection(type))}

      <CodexReauthDialog
        open={Boolean(codexReauthTarget)}
        target={codexReauthTarget}
        onClose={() => setCodexReauthTarget(null)}
        onSuccess={handleCodexReauthSuccess}
      />
    </div>
  );
}

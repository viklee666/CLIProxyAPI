import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useCoolingCredentials } from '@/components/providers/useCoolingCredentials';
import { DecisionsEditDrawer } from '@/components/providers/ProviderEditDrawer/DecisionsEditDrawer';
import { createProviderTemplate } from '@/components/providers/ProviderEditDrawer/providerTemplate';
import { groupProviderRows } from '@/components/providers/ProviderTable/group';
import { NativeProviderLimits } from './NativeProviderLimits';
import {
  buildProviderRows,
  ClaudeEditDrawer,
  CodexEditDrawer,
  filterAndSortProviderRows,
  GeminiEditDrawer,
  OpenAIEditDrawer,
  PROVIDER_KIND_LABELS,
  ProviderDetailDrawer,
  ProviderHealthCheckDrawer,
  PelicanTestDrawer,
  ProviderTable,
  ProviderToolbar,
  VertexEditDrawer,
  useProviderRecentRequests,
  type ProviderHealthCheckApplyAction,
  type ProviderKind,
  type ProviderKindFilter,
  type ProviderRow,
  type ProviderSortDirection,
  type ProviderSortOption,
} from '@/components/providers';
import {
  buildPelicanTestTargets,
  type PelicanTestTarget,
} from '@/components/providers/PelicanTestDrawer/pelicanTest';
import {
  hasDisableAllModelsRule,
  withDisableAllModelsRule,
  withoutDisableAllModelsRule,
} from '@/components/providers/utils';
import { usePageTransitionLayer } from '@/components/common/PageTransitionLayer';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { EmptyState } from '@/components/ui/EmptyState';
import { Select } from '@/components/ui/Select';
import { useHeaderRefresh } from '@/hooks/useHeaderRefresh';
import { authFilesApi, providersApi } from '@/services/api';
import { reenableProviderCredentials } from '@/services/credentialStatusActions';
import { useAuthStore, useConfigStore, useNotificationStore, useThemeStore } from '@/stores';
import type {
  CloakConfig,
  DecisionsKeyConfig,
  GeminiKeyConfig,
  OpenAIProviderConfig,
  ProviderKeyConfig,
} from '@/types';
import styles from './AiProvidersPage.module.scss';

const PROVIDER_TABLE_DEFAULT_PAGE_SIZE = 10;
const PROVIDER_TABLE_PAGE_SIZE_OPTIONS = [10, 20, 50] as const;

const DEFAULT_CLOAK_CONFIG: CloakConfig = {
  mode: 'auto',
  strictMode: false,
  sensitiveWords: [],
};

export function AiProvidersPage() {
  const { t } = useTranslation();
  const { showNotification, showConfirmation } = useNotificationStore();
  const resolvedTheme = useThemeStore((state) => state.resolvedTheme);
  const connectionStatus = useAuthStore((state) => state.connectionStatus);

  const config = useConfigStore((state) => state.config);
  const updateConfigValue = useConfigStore((state) => state.updateConfigValue);
  const clearCache = useConfigStore((state) => state.clearCache);
  const isCacheValid = useConfigStore((state) => state.isCacheValid);

  const hasMounted = useRef(false);
  const [loading, setLoading] = useState(() => !isCacheValid());
  const [error, setError] = useState('');

  const [geminiKeys, setGeminiKeys] = useState<GeminiKeyConfig[]>(
    () => config?.geminiApiKeys || []
  );
  const [interactionsKeys, setInteractionsKeys] = useState<GeminiKeyConfig[]>(
    () => config?.interactionsApiKeys || []
  );
  const [decisionsKeys, setDecisionsKeys] = useState<DecisionsKeyConfig[]>(() => config?.decisionsApiKeys || []);
  const [codexConfigs, setCodexConfigs] = useState<ProviderKeyConfig[]>(
    () => config?.codexApiKeys || []
  );
  const [claudeConfigs, setClaudeConfigs] = useState<ProviderKeyConfig[]>(
    () => config?.claudeApiKeys || []
  );
  const [vertexConfigs, setVertexConfigs] = useState<ProviderKeyConfig[]>(
    () => config?.vertexApiKeys || []
  );
  const [openaiProviders, setOpenaiProviders] = useState<OpenAIProviderConfig[]>(
    () => config?.openaiCompatibility || []
  );

  const [configSwitchingKey, setConfigSwitchingKey] = useState<string | null>(null);

  // Table filters, sorting, and detail state
  const [kindFilter, setKindFilter] = useState<ProviderKindFilter>('all');
  const [searchText, setSearchText] = useState('');
  const [selectedModels, setSelectedModels] = useState<Set<string>>(new Set());
  const [sortOption, setSortOption] = useState<ProviderSortOption>('priority');
  const [sortDirection, setSortDirection] = useState<ProviderSortDirection>('desc');
  const [detailRowKey, setDetailRowKey] = useState<string | null>(null);
  const [healthCheckOpen, setHealthCheckOpen] = useState(false);
  const [pelicanTargets, setPelicanTargets] = useState<PelicanTestTarget[] | null>(null);
  const [nativePelicanTargets, setNativePelicanTargets] = useState<PelicanTestTarget[] | null>(null);
  const closePelican = useCallback(() => setPelicanTargets(null), []);
  const [groupByEndpoint, setGroupByEndpoint] = useState(true);
  const [editor, setEditor] = useState<{
    kind: ProviderKind;
    index: number | null;
    template?: ReturnType<typeof createProviderTemplate>;
  } | null>(null);
  const editDrawerKind = editor?.kind;
  const editDrawerIndex = editor?.index ?? null;
  const template = editor?.template;
  const [page, setPage] = useState(1);
  const [credentialPolicyRefresh, setCredentialPolicyRefresh] = useState(0);
  const [pageSize, setPageSize] = useState(PROVIDER_TABLE_DEFAULT_PAGE_SIZE);

  const disableControls = connectionStatus !== 'connected';
  const isSwitching = Boolean(configSwitchingKey);
  const actionsDisabled = disableControls || loading || isSwitching;

  const pageTransitionLayer = usePageTransitionLayer();
  const isCurrentLayer = pageTransitionLayer ? pageTransitionLayer.status === 'current' : true;
  const cooling = useCoolingCredentials(actionsDisabled || !isCurrentLayer, credentialPolicyRefresh);

  const { usageByProvider, loadRecentRequests, refreshRecentRequests } = useProviderRecentRequests({
    enabled: isCurrentLayer,
  });

  const getErrorMessage = (err: unknown) => {
    if (err instanceof Error) return err.message;
    if (typeof err === 'string') return err;
    return '';
  };

  const loadConfigs = useCallback(async () => {
    const hasValidCache = isCacheValid();
    if (!hasValidCache) {
      setLoading(true);
    }
    setError('');
    try {
      const [gemini, interactions, decisions, codex, claude, vertex, openai] = await Promise.all([
        providersApi.getGeminiKeys(),
        providersApi.getInteractionsKeys(),
        providersApi.getDecisionsKeys(),
        providersApi.getCodexConfigs(),
        providersApi.getClaudeConfigs(),
        providersApi.getVertexConfigs(),
        providersApi.getOpenAIProviders(),
      ]);

      setGeminiKeys(gemini);
      setInteractionsKeys(interactions);
      setDecisionsKeys(decisions);
      setCodexConfigs(codex);
      setClaudeConfigs(claude);
      setVertexConfigs(vertex);
      setOpenaiProviders(openai);
      updateConfigValue('gemini-api-key', gemini);
      updateConfigValue('interactions-api-key', interactions);
      updateConfigValue('decisions-api-key', decisions);
      updateConfigValue('codex-api-key', codex);
      updateConfigValue('claude-api-key', claude);
      updateConfigValue('vertex-api-key', vertex);
      updateConfigValue('openai-compatibility', openai);
    } catch (err: unknown) {
      const message = getErrorMessage(err) || t('notification.refresh_failed');
      setError(message);
    } finally {
      setCredentialPolicyRefresh((value) => value + 1);
      setLoading(false);
    }
  }, [isCacheValid, t, updateConfigValue]);

  useEffect(() => {
    if (hasMounted.current) return;
    hasMounted.current = true;
    loadConfigs();
  }, [loadConfigs]);

  useEffect(() => {
    if (!isCurrentLayer) return;
    void loadRecentRequests().catch(() => {});
  }, [isCurrentLayer, loadRecentRequests]);

  useEffect(() => {
    if (!isCurrentLayer || disableControls || isSwitching) return;
    const timer = window.setInterval(() => void loadConfigs(), 15000);
    return () => window.clearInterval(timer);
  }, [disableControls, isCurrentLayer, isSwitching, loadConfigs]);

  const isUIConfigProjection = config?.raw?.projection === 'ui';

  useEffect(() => {
    if (isUIConfigProjection) return;
    if (config?.geminiApiKeys) setGeminiKeys(config.geminiApiKeys);
    if (config?.interactionsApiKeys) setInteractionsKeys(config.interactionsApiKeys);
    if (config?.decisionsApiKeys) setDecisionsKeys(config.decisionsApiKeys);
    if (config?.codexApiKeys) setCodexConfigs(config.codexApiKeys);
    if (config?.claudeApiKeys) setClaudeConfigs(config.claudeApiKeys);
    if (config?.vertexApiKeys) setVertexConfigs(config.vertexApiKeys);
    if (config?.openaiCompatibility) setOpenaiProviders(config.openaiCompatibility);
  }, [
    config?.geminiApiKeys,
    config?.interactionsApiKeys,
    config?.decisionsApiKeys,
    config?.codexApiKeys,
    config?.claudeApiKeys,
    config?.vertexApiKeys,
    config?.openaiCompatibility,
    isUIConfigProjection,
  ]);

  const handleHeaderRefresh = useCallback(async () => {
    await Promise.all([loadConfigs(), refreshRecentRequests()]);
  }, [loadConfigs, refreshRecentRequests]);

  useHeaderRefresh(handleHeaderRefresh, isCurrentLayer);

  const closeEditorDrawer = useCallback(() => setEditor(null), []);

  const handleDrawerSaved = useCallback(() => {
    void loadConfigs();
  }, [loadConfigs]);

  // Unified rows and derived data
  const rows = useMemo(
    () =>
      buildProviderRows({
        gemini: geminiKeys,
        interactions: interactionsKeys,
        decisions: decisionsKeys,
        codex: codexConfigs,
        claude: claudeConfigs,
        vertex: vertexConfigs,
        openai: openaiProviders,
        usageByProvider,
      }),
    [
      claudeConfigs,
      codexConfigs,
      geminiKeys,
      interactionsKeys,
      decisionsKeys,
      openaiProviders,
      usageByProvider,
      vertexConfigs,
    ]
  );

  const allModelNames = useMemo(() => {
    const names = new Set<string>();
    rows.forEach((row) => {
      row.modelNames.forEach((name) => names.add(name));
    });
    return Array.from(names).sort();
  }, [rows]);

  useEffect(() => {
    // Drop removed model filters after config changes to prevent an empty result.
    setSelectedModels((prev) => {
      if (prev.size === 0) return prev;

      const availableModels = new Set(allModelNames);
      const next = new Set(Array.from(prev).filter((name) => availableModels.has(name)));
      return next.size === prev.size ? prev : next;
    });
  }, [allModelNames]);

  const visibleRows = useMemo(
    () =>
      filterAndSortProviderRows(rows, {
        kind: kindFilter,
        searchText,
        selectedModels,
        sortOption,
        sortDirection,
      }),
    [kindFilter, rows, searchText, selectedModels, sortDirection, sortOption]
  );

  const tableItems = useMemo(
    () => (groupByEndpoint ? groupProviderRows(visibleRows) : visibleRows),
    [groupByEndpoint, visibleRows]
  );
  const totalPages = Math.max(1, Math.ceil(tableItems.length / pageSize));
  const currentPage = Math.min(page, totalPages);
  const pageStart = (currentPage - 1) * pageSize;
  const pagedRows = tableItems.slice(pageStart, pageStart + pageSize);
  const pageStartItem = tableItems.length === 0 ? 0 : pageStart + 1;
  const pageEndItem = Math.min(tableItems.length, pageStart + pageSize);

  useEffect(() => {
    setPage(1);
  }, [groupByEndpoint, kindFilter, searchText, selectedModels, sortDirection, sortOption]);

  useEffect(() => {
    if (page === currentPage) return;
    setPage(currentPage);
  }, [currentPage, page]);

  const kindCounts = useMemo(() => {
    const counts: Record<ProviderKindFilter, number> = {
      all: rows.length,
      gemini: 0,
      interactions: 0,
      decisions: 0,
      codex: 0,
      claude: 0,
      vertex: 0,
      openai: 0,
    };
    rows.forEach((row) => {
      counts[row.kind] += 1;
    });
    return counts;
  }, [rows]);

  const detailRow = useMemo(
    () => (detailRowKey ? (rows.find((row) => row.key === detailRowKey) ?? null) : null),
    [detailRowKey, rows]
  );

  const filtersActive = kindFilter !== 'all' || searchText.trim() !== '' || selectedModels.size > 0;

  const clearFilters = () => {
    setKindFilter('all');
    setSearchText('');
    setSelectedModels(new Set());
  };

  const applyProviderEnabledActions = async (
    actions: Map<string, ProviderHealthCheckApplyAction>
  ) => {
    if (actions.size === 0) return;

    const rowByKey = new Map(rows.map((row) => [row.key, row]));
    const previous = {
      gemini: geminiKeys,
      interactions: interactionsKeys,
      decisions: decisionsKeys,
      codex: codexConfigs,
      claude: claudeConfigs,
      vertex: vertexConfigs,
      openai: openaiProviders,
    };
    let nextGemini = geminiKeys;
    let nextInteractions = interactionsKeys;
    let nextDecisions = decisionsKeys;
    let nextCodex = codexConfigs;
    let nextClaude = claudeConfigs;
    let nextVertex = vertexConfigs;
    let nextOpenai = openaiProviders;
    const changed = {
      gemini: false,
      interactions: false,
      decisions: false,
      codex: false,
      claude: false,
      vertex: false,
      openai: false,
    };

    actions.forEach((action, providerKey) => {
      const row = rowByKey.get(providerKey);
      if (!row) return;
      const enabled = action === 'enable';
      if (row.enabled === enabled) return;

      if (row.kind === 'gemini') {
        const current = nextGemini[row.originalIndex];
        if (!current) return;
        const excludedModels = enabled
          ? withoutDisableAllModelsRule(current.excludedModels)
          : withDisableAllModelsRule(current.excludedModels);
        nextGemini = nextGemini.map((item, index) =>
          index === row.originalIndex ? { ...item, excludedModels } : item
        );
        changed.gemini = true;
      } else if (row.kind === 'interactions') {
        const current = nextInteractions[row.originalIndex];
        if (!current) return;
        const excludedModels = enabled
          ? withoutDisableAllModelsRule(current.excludedModels)
          : withDisableAllModelsRule(current.excludedModels);
        nextInteractions = nextInteractions.map((item, index) =>
          index === row.originalIndex ? { ...item, excludedModels } : item
        );
        changed.interactions = true;
      } else if (row.kind === 'decisions') {
        const current = nextDecisions[row.originalIndex];
        if (!current) return;
        const excludedModels = enabled ? withoutDisableAllModelsRule(current.excludedModels) : withDisableAllModelsRule(current.excludedModels);
        nextDecisions = nextDecisions.map((item, index) => index === row.originalIndex ? { ...item, excludedModels } : item);
        changed.decisions = true;
      } else if (row.kind === 'codex') {
        const current = nextCodex[row.originalIndex];
        if (!current) return;
        const excludedModels = enabled
          ? withoutDisableAllModelsRule(current.excludedModels)
          : withDisableAllModelsRule(current.excludedModels);
        nextCodex = nextCodex.map((item, index) =>
          index === row.originalIndex ? { ...item, excludedModels } : item
        );
        changed.codex = true;
      } else if (row.kind === 'claude') {
        const current = nextClaude[row.originalIndex];
        if (!current) return;
        const excludedModels = enabled
          ? withoutDisableAllModelsRule(current.excludedModels)
          : withDisableAllModelsRule(current.excludedModels);
        nextClaude = nextClaude.map((item, index) =>
          index === row.originalIndex ? { ...item, excludedModels } : item
        );
        changed.claude = true;
      } else if (row.kind === 'vertex') {
        const current = nextVertex[row.originalIndex];
        if (!current) return;
        const excludedModels = enabled
          ? withoutDisableAllModelsRule(current.excludedModels)
          : withDisableAllModelsRule(current.excludedModels);
        nextVertex = nextVertex.map((item, index) =>
          index === row.originalIndex ? { ...item, excludedModels } : item
        );
        changed.vertex = true;
      } else {
        const current = nextOpenai[row.originalIndex];
        if (!current) return;
        nextOpenai = nextOpenai.map((item, index) =>
          index === row.originalIndex ? { ...item, disabled: !enabled } : item
        );
        changed.openai = true;
      }
    });

    if (!Object.values(changed).some(Boolean)) {
      showNotification(t('ai_providers.health_check_no_changes'), 'success');
      return;
    }

    setConfigSwitchingKey('health-check');

    const applyLocalState = (
      gemini: GeminiKeyConfig[],
      interactions: GeminiKeyConfig[],
      codex: ProviderKeyConfig[],
      claude: ProviderKeyConfig[],
      vertex: ProviderKeyConfig[],
      openai: OpenAIProviderConfig[]
    ) => {
      if (changed.gemini) {
        setGeminiKeys(gemini);
        updateConfigValue('gemini-api-key', gemini);
        clearCache('gemini-api-key');
      }
      if (changed.interactions) {
        setInteractionsKeys(interactions);
        updateConfigValue('interactions-api-key', interactions);
        clearCache('interactions-api-key');
      }
      if (changed.codex) {
        setCodexConfigs(codex);
        updateConfigValue('codex-api-key', codex);
        clearCache('codex-api-key');
      }
      if (changed.claude) {
        setClaudeConfigs(claude);
        updateConfigValue('claude-api-key', claude);
        clearCache('claude-api-key');
      }
      if (changed.vertex) {
        setVertexConfigs(vertex);
        updateConfigValue('vertex-api-key', vertex);
        clearCache('vertex-api-key');
      }
      if (changed.openai) {
        setOpenaiProviders(openai);
        updateConfigValue('openai-compatibility', openai);
        clearCache('openai-compatibility');
      }
    };

    applyLocalState(nextGemini, nextInteractions, nextCodex, nextClaude, nextVertex, nextOpenai);
    if (changed.decisions) {
      setDecisionsKeys(nextDecisions);
      updateConfigValue('decisions-api-key', nextDecisions);
      clearCache('decisions-api-key');
    }

    try {
      const mutations: Array<() => Promise<unknown>> = [];
      if (changed.decisions) {
        nextDecisions.forEach((item, index) => {
          if (item !== previous.decisions[index]) mutations.push(() => providersApi.updateDecisionsKey(previous.decisions[index], item));
        });
      }
      if (changed.gemini) {
        nextGemini.forEach((item, index) => {
          if (item !== previous.gemini[index]) {
            mutations.push(() => providersApi.updateGeminiKey(previous.gemini[index], item, index));
          }
        });
      }
      if (changed.interactions) {
        nextInteractions.forEach((item, index) => {
          if (item !== previous.interactions[index]) {
            mutations.push(() =>
              providersApi.updateInteractionsKey(previous.interactions[index], item, index)
            );
          }
        });
      }
      if (changed.codex) {
        nextCodex.forEach((item, index) => {
          if (item !== previous.codex[index]) {
            mutations.push(() => providersApi.updateCodexConfig(previous.codex[index], item, index));
          }
        });
      }
      if (changed.claude) {
        nextClaude.forEach((item, index) => {
          if (item !== previous.claude[index]) {
            mutations.push(() => providersApi.updateClaudeConfig(previous.claude[index], item, index));
          }
        });
      }
      if (changed.vertex) {
        nextVertex.forEach((item, index) => {
          if (item !== previous.vertex[index]) {
            mutations.push(() => providersApi.updateVertexConfig(previous.vertex[index], item, index));
          }
        });
      }
      if (changed.openai) {
        nextOpenai.forEach((item, index) => {
          if (item !== previous.openai[index]) {
            mutations.push(() =>
              providersApi.updateOpenAIProvider(previous.openai[index].name, index, item)
            );
          }
        });
      }
      for (const mutate of mutations) {
        await mutate();
      }
      for (const [providerKey, action] of actions) {
        const row = rowByKey.get(providerKey);
        if (action === 'enable' && row) await reenableProviderCredentials(row.raw);
      }
      await loadConfigs();
      showNotification(t('ai_providers.health_check_apply_success'), 'success');
    } catch (err: unknown) {
      const message = getErrorMessage(err);
      await loadConfigs();
      showNotification(`${t('notification.update_failed')}: ${message}`, 'error');
      throw err;
    } finally {
      setConfigSwitchingKey(null);
    }
  };

  const setHealthCheckProviderEnabled = async (providerKey: string, enabled: boolean) => {
    await applyProviderEnabledActions(new Map([[providerKey, enabled ? 'enable' : 'disable']]));
  };

  const updateDecisions = async (current: DecisionsKeyConfig, value: Partial<DecisionsKeyConfig>, reenable = false) => {
    setConfigSwitchingKey(`decisions:${current.authIndex ?? current.apiKey}`);
    try {
      await providersApi.updateDecisionsKey(current, value);
      if (reenable) await reenableProviderCredentials(current);
      clearCache('decisions-api-key');
      await loadConfigs();
    } catch (err: unknown) {
      showNotification(`${t('notification.update_failed')}: ${getErrorMessage(err)}`, 'error');
    } finally { setConfigSwitchingKey(null); }
  };

  // Toggle providers; API-key providers use excludedModels rules.
  const setConfigEnabled = async (
    provider: Exclude<ProviderKind, 'openai'>,
    index: number,
    enabled: boolean
  ) => {
    if (provider === 'decisions') {
      const current = decisionsKeys[index];
      if (current) await updateDecisions(current, { excludedModels: enabled ? withoutDisableAllModelsRule(current.excludedModels) : withDisableAllModelsRule(current.excludedModels) }, enabled);
      return;
    }
    if (provider === 'gemini' || provider === 'interactions') {
      const source = provider === 'gemini' ? geminiKeys : interactionsKeys;
      const current = source[index];
      if (!current) return;

      const switchingKey = `${provider}:${current.apiKey}`;
      setConfigSwitchingKey(switchingKey);

      const previousList = source;
      const nextExcluded = enabled
        ? withoutDisableAllModelsRule(current.excludedModels)
        : withDisableAllModelsRule(current.excludedModels);
      const nextItem: GeminiKeyConfig = { ...current, excludedModels: nextExcluded };
      const nextList = previousList.map((item, idx) => (idx === index ? nextItem : item));

      if (provider === 'gemini') {
        setGeminiKeys(nextList);
        updateConfigValue('gemini-api-key', nextList);
        clearCache('gemini-api-key');
      } else {
        setInteractionsKeys(nextList);
        updateConfigValue('interactions-api-key', nextList);
        clearCache('interactions-api-key');
      }

      try {
        if (provider === 'gemini') {
          await providersApi.updateGeminiKey(current, nextItem, index);
        } else {
          await providersApi.updateInteractionsKey(current, nextItem, index);
        }
        if (enabled) await reenableProviderCredentials(current);
        await loadConfigs();
        showNotification(
          enabled ? t('notification.config_enabled') : t('notification.config_disabled'),
          'success'
        );
      } catch (err: unknown) {
        const message = getErrorMessage(err);
        if (provider === 'gemini') {
          setGeminiKeys(previousList);
          updateConfigValue('gemini-api-key', previousList);
          clearCache('gemini-api-key');
        } else {
          setInteractionsKeys(previousList);
          updateConfigValue('interactions-api-key', previousList);
          clearCache('interactions-api-key');
        }
        showNotification(`${t('notification.update_failed')}: ${message}`, 'error');
      } finally {
        setConfigSwitchingKey(null);
      }
      return;
    }

    const source =
      provider === 'codex' ? codexConfigs : provider === 'claude' ? claudeConfigs : vertexConfigs;
    const current = source[index];
    if (!current) return;

    const switchingKey = `${provider}:${current.apiKey}`;
    setConfigSwitchingKey(switchingKey);

    const previousList = source;
    const nextExcluded = enabled
      ? withoutDisableAllModelsRule(current.excludedModels)
      : withDisableAllModelsRule(current.excludedModels);
    const nextItem: ProviderKeyConfig = { ...current, excludedModels: nextExcluded };
    const nextList = previousList.map((item, idx) => (idx === index ? nextItem : item));

    if (provider === 'codex') {
      setCodexConfigs(nextList);
      updateConfigValue('codex-api-key', nextList);
      clearCache('codex-api-key');
    } else if (provider === 'claude') {
      setClaudeConfigs(nextList);
      updateConfigValue('claude-api-key', nextList);
      clearCache('claude-api-key');
    } else {
      setVertexConfigs(nextList);
      updateConfigValue('vertex-api-key', nextList);
      clearCache('vertex-api-key');
    }

    try {
      if (provider === 'codex') {
        await providersApi.updateCodexConfig(current, nextItem, index);
      } else if (provider === 'claude') {
        await providersApi.updateClaudeConfig(current, nextItem, index);
      } else {
        await providersApi.updateVertexConfig(current, nextItem, index);
      }
      if (enabled) await reenableProviderCredentials(current);
      await loadConfigs();
      showNotification(
        enabled ? t('notification.config_enabled') : t('notification.config_disabled'),
        'success'
      );
    } catch (err: unknown) {
      const message = getErrorMessage(err);
      if (provider === 'codex') {
        setCodexConfigs(previousList);
        updateConfigValue('codex-api-key', previousList);
        clearCache('codex-api-key');
      } else if (provider === 'claude') {
        setClaudeConfigs(previousList);
        updateConfigValue('claude-api-key', previousList);
        clearCache('claude-api-key');
      } else {
        setVertexConfigs(previousList);
        updateConfigValue('vertex-api-key', previousList);
        clearCache('vertex-api-key');
      }
      showNotification(`${t('notification.update_failed')}: ${message}`, 'error');
    } finally {
      setConfigSwitchingKey(null);
    }
  };

  const setOpenAIProviderEnabled = async (index: number, enabled: boolean) => {
    const current = openaiProviders[index];
    if (!current) return;

    const switchingKey = `openai:${current.name}:${index}`;
    setConfigSwitchingKey(switchingKey);

    const previousList = openaiProviders;
    const nextItem: OpenAIProviderConfig = { ...current, disabled: !enabled };
    const nextList = previousList.map((item, idx) => (idx === index ? nextItem : item));

    setOpenaiProviders(nextList);
    updateConfigValue('openai-compatibility', nextList);
    clearCache('openai-compatibility');

    try {
      await providersApi.updateOpenAIProvider(current.name, index, nextItem);
      if (enabled) await reenableProviderCredentials(current);
      await loadConfigs();
      showNotification(
        enabled ? t('notification.config_enabled') : t('notification.config_disabled'),
        'success'
      );
    } catch (err: unknown) {
      const message = getErrorMessage(err);
      setOpenaiProviders(previousList);
      updateConfigValue('openai-compatibility', previousList);
      clearCache('openai-compatibility');
      showNotification(`${t('notification.update_failed')}: ${message}`, 'error');
    } finally {
      setConfigSwitchingKey(null);
    }
  };

  const setProviderWebsocketsEnabled = async (
    provider: 'codex' | 'claude',
    index: number,
    enabled: boolean
  ) => {
    const source = provider === 'codex' ? codexConfigs : claudeConfigs;
    const current = source[index];
    if (!current) return;

    const switchingKey = `${provider}:${current.apiKey}:websockets`;
    setConfigSwitchingKey(switchingKey);

    const previousList = source;
    const nextItem: ProviderKeyConfig = { ...current, websockets: enabled };
    const nextList = previousList.map((item, idx) => (idx === index ? nextItem : item));

    if (provider === 'codex') {
      setCodexConfigs(nextList);
      updateConfigValue('codex-api-key', nextList);
      clearCache('codex-api-key');
    } else {
      setClaudeConfigs(nextList);
      updateConfigValue('claude-api-key', nextList);
      clearCache('claude-api-key');
    }

    try {
      if (provider === 'codex') {
        await providersApi.updateCodexConfig(current, nextItem, index);
        await loadConfigs();
        showNotification(t('notification.codex_config_updated'), 'success');
      } else {
        await providersApi.updateClaudeConfig(current, nextItem, index);
        await loadConfigs();
        showNotification(t('notification.claude_config_updated'), 'success');
      }
    } catch (err: unknown) {
      const message = getErrorMessage(err);
      if (provider === 'codex') {
        setCodexConfigs(previousList);
        updateConfigValue('codex-api-key', previousList);
        clearCache('codex-api-key');
      } else {
        setClaudeConfigs(previousList);
        updateConfigValue('claude-api-key', previousList);
        clearCache('claude-api-key');
      }
      showNotification(`${t('notification.update_failed')}: ${message}`, 'error');
    } finally {
      setConfigSwitchingKey(null);
    }
  };

  const setProviderCloakEnabled = async (
    provider: 'codex' | 'claude',
    index: number,
    enabled: boolean
  ) => {
    const source = provider === 'codex' ? codexConfigs : claudeConfigs;
    const current = source[index];
    if (!current) return;

    const switchingKey = `${provider}:${current.apiKey}:cloak`;
    setConfigSwitchingKey(switchingKey);

    const previousList = source;
    const nextItem: ProviderKeyConfig = enabled
      ? { ...current, cloak: current.cloak ?? { ...DEFAULT_CLOAK_CONFIG, sensitiveWords: [] } }
      : { ...current };
    if (!enabled) {
      delete nextItem.cloak;
    }
    const nextList = previousList.map((item, idx) => (idx === index ? nextItem : item));

    if (provider === 'codex') {
      setCodexConfigs(nextList);
      updateConfigValue('codex-api-key', nextList);
      clearCache('codex-api-key');
    } else {
      setClaudeConfigs(nextList);
      updateConfigValue('claude-api-key', nextList);
      clearCache('claude-api-key');
    }

    try {
      if (provider === 'codex') {
        await providersApi.updateCodexConfig(current, nextItem, index);
        await loadConfigs();
        showNotification(t('notification.codex_config_updated'), 'success');
      } else {
        await providersApi.updateClaudeConfig(current, nextItem, index);
        await loadConfigs();
        showNotification(t('notification.claude_config_updated'), 'success');
      }
    } catch (err: unknown) {
      const message = getErrorMessage(err);
      if (provider === 'codex') {
        setCodexConfigs(previousList);
        updateConfigValue('codex-api-key', previousList);
        clearCache('codex-api-key');
      } else {
        setClaudeConfigs(previousList);
        updateConfigValue('claude-api-key', previousList);
        clearCache('claude-api-key');
      }
      showNotification(`${t('notification.update_failed')}: ${message}`, 'error');
    } finally {
      setConfigSwitchingKey(null);
    }
  };

  const setProviderDisableCoolingEnabled = async (
    provider: 'gemini' | 'interactions' | 'decisions' | 'codex' | 'claude' | 'openai',
    index: number,
    enabled: boolean
  ) => {
    if (provider === 'decisions') {
      const current = decisionsKeys[index];
      if (current) await updateDecisions(current, { disableCooling: enabled });
      return;
    }
    if (provider === 'gemini' || provider === 'interactions') {
      const source = provider === 'gemini' ? geminiKeys : interactionsKeys;
      const current = source[index];
      if (!current) return;

      const switchingKey = `${provider}:${current.apiKey}:disable-cooling`;
      setConfigSwitchingKey(switchingKey);

      const previousList = source;
      const nextItem: GeminiKeyConfig = { ...current, disableCooling: enabled };
      const nextList = previousList.map((item, idx) => (idx === index ? nextItem : item));

      if (provider === 'gemini') {
        setGeminiKeys(nextList);
        updateConfigValue('gemini-api-key', nextList);
        clearCache('gemini-api-key');
      } else {
        setInteractionsKeys(nextList);
        updateConfigValue('interactions-api-key', nextList);
        clearCache('interactions-api-key');
      }

      try {
        if (provider === 'gemini') {
          await providersApi.updateGeminiKey(current, nextItem, index);
        } else {
          await providersApi.updateInteractionsKey(current, nextItem, index);
        }
        await loadConfigs();
        showNotification(
          t(
            provider === 'gemini'
              ? 'notification.gemini_key_updated'
              : 'notification.interactions_key_updated'
          ),
          'success'
        );
      } catch (err: unknown) {
        const message = getErrorMessage(err);
        if (provider === 'gemini') {
          setGeminiKeys(previousList);
          updateConfigValue('gemini-api-key', previousList);
          clearCache('gemini-api-key');
        } else {
          setInteractionsKeys(previousList);
          updateConfigValue('interactions-api-key', previousList);
          clearCache('interactions-api-key');
        }
        showNotification(`${t('notification.update_failed')}: ${message}`, 'error');
      } finally {
        setConfigSwitchingKey(null);
      }
      return;
    }

    if (provider === 'openai') {
      const current = openaiProviders[index];
      if (!current) return;

      const switchingKey = `${provider}:${current.name}:${index}:disable-cooling`;
      setConfigSwitchingKey(switchingKey);

      const previousList = openaiProviders;
      const nextItem: OpenAIProviderConfig = { ...current, disableCooling: enabled };
      const nextList = previousList.map((item, idx) => (idx === index ? nextItem : item));

      setOpenaiProviders(nextList);
      updateConfigValue('openai-compatibility', nextList);
      clearCache('openai-compatibility');

      try {
        await providersApi.updateOpenAIProvider(current.name, index, nextItem);
        await loadConfigs();
        showNotification(t('notification.openai_provider_updated'), 'success');
      } catch (err: unknown) {
        const message = getErrorMessage(err);
        setOpenaiProviders(previousList);
        updateConfigValue('openai-compatibility', previousList);
        clearCache('openai-compatibility');
        showNotification(`${t('notification.update_failed')}: ${message}`, 'error');
      } finally {
        setConfigSwitchingKey(null);
      }
      return;
    }

    const source = provider === 'codex' ? codexConfigs : claudeConfigs;
    const current = source[index];
    if (!current) return;

    const switchingKey = `${provider}:${current.apiKey}:disable-cooling`;
    setConfigSwitchingKey(switchingKey);

    const previousList = source;
    const nextItem: ProviderKeyConfig = { ...current, disableCooling: enabled };
    const nextList = previousList.map((item, idx) => (idx === index ? nextItem : item));

    if (provider === 'codex') {
      setCodexConfigs(nextList);
      updateConfigValue('codex-api-key', nextList);
      clearCache('codex-api-key');
    } else {
      setClaudeConfigs(nextList);
      updateConfigValue('claude-api-key', nextList);
      clearCache('claude-api-key');
    }

    try {
      if (provider === 'codex') {
        await providersApi.updateCodexConfig(current, nextItem, index);
        await loadConfigs();
        showNotification(t('notification.codex_config_updated'), 'success');
      } else {
        await providersApi.updateClaudeConfig(current, nextItem, index);
        await loadConfigs();
        showNotification(t('notification.claude_config_updated'), 'success');
      }
    } catch (err: unknown) {
      const message = getErrorMessage(err);
      if (provider === 'codex') {
        setCodexConfigs(previousList);
        updateConfigValue('codex-api-key', previousList);
        clearCache('codex-api-key');
      } else {
        setClaudeConfigs(previousList);
        updateConfigValue('claude-api-key', previousList);
        clearCache('claude-api-key');
      }
      showNotification(`${t('notification.update_failed')}: ${message}`, 'error');
    } finally {
      setConfigSwitchingKey(null);
    }
  };

  const setProviderNIMCompatEnabled = async (index: number, enabled: boolean) => {
    const current = openaiProviders[index];
    if (!current) return;

    const switchingKey = `openai:${current.name}:${index}:nim-compat`;
    setConfigSwitchingKey(switchingKey);

    const previousList = openaiProviders;
    const nextItem: OpenAIProviderConfig = { ...current, nimCompat: enabled };
    const nextList = previousList.map((item, idx) => (idx === index ? nextItem : item));

    setOpenaiProviders(nextList);
    updateConfigValue('openai-compatibility', nextList);
    clearCache('openai-compatibility');

    try {
      await providersApi.updateOpenAIProvider(current.name, index, nextItem);
      await loadConfigs();
      showNotification(t('notification.openai_provider_updated'), 'success');
    } catch (err: unknown) {
      const message = getErrorMessage(err);
      setOpenaiProviders(previousList);
      updateConfigValue('openai-compatibility', previousList);
      clearCache('openai-compatibility');
      showNotification(`${t('notification.update_failed')}: ${message}`, 'error');
    } finally {
      setConfigSwitchingKey(null);
    }
  };

  const setProviderPriority = async (row: ProviderRow, priority: number) => {
    const nextPriority = Math.trunc(priority);
    if (row.kind === 'decisions') {
      await updateDecisions(row.raw, { priority: nextPriority });
      return;
    }
    const switchingKey = `${row.key}:priority`;

    // Share the page-level write lock between inline priority edits and drawer actions.
    if (row.kind === 'gemini' || row.kind === 'interactions') {
      const source = row.kind === 'gemini' ? geminiKeys : interactionsKeys;
      const current = source[row.originalIndex];
      if (!current || current.priority === nextPriority) return;

      setConfigSwitchingKey(switchingKey);
      const previousList = source;
      const nextList = previousList.map((item, idx) =>
        idx === row.originalIndex ? { ...item, priority: nextPriority } : item
      );

      if (row.kind === 'gemini') {
        setGeminiKeys(nextList);
        updateConfigValue('gemini-api-key', nextList);
        clearCache('gemini-api-key');
      } else {
        setInteractionsKeys(nextList);
        updateConfigValue('interactions-api-key', nextList);
        clearCache('interactions-api-key');
      }

      try {
        if (row.kind === 'gemini') {
          await providersApi.updateGeminiKey(current, { ...current, priority: nextPriority }, row.originalIndex);
        } else {
          await providersApi.updateInteractionsKey(current, { ...current, priority: nextPriority }, row.originalIndex);
        }
        await loadConfigs();
        showNotification(
          t(
            row.kind === 'gemini'
              ? 'notification.gemini_key_updated'
              : 'notification.interactions_key_updated'
          ),
          'success'
        );
      } catch (err: unknown) {
        const message = getErrorMessage(err);
        if (row.kind === 'gemini') {
          setGeminiKeys(previousList);
          updateConfigValue('gemini-api-key', previousList);
          clearCache('gemini-api-key');
        } else {
          setInteractionsKeys(previousList);
          updateConfigValue('interactions-api-key', previousList);
          clearCache('interactions-api-key');
        }
        showNotification(`${t('notification.update_failed')}: ${message}`, 'error');
      } finally {
        setConfigSwitchingKey(null);
      }
      return;
    }

    if (row.kind === 'openai') {
      const current = openaiProviders[row.originalIndex];
      if (!current || current.priority === nextPriority) return;

      setConfigSwitchingKey(switchingKey);
      const previousList = openaiProviders;
      const nextList = previousList.map((item, idx) =>
        idx === row.originalIndex ? { ...item, priority: nextPriority } : item
      );

      setOpenaiProviders(nextList);
      updateConfigValue('openai-compatibility', nextList);
      clearCache('openai-compatibility');

      try {
        await providersApi.updateOpenAIProvider(current.name, row.originalIndex, {
          ...current,
          priority: nextPriority,
        });
        await loadConfigs();
        showNotification(t('notification.openai_provider_updated'), 'success');
      } catch (err: unknown) {
        const message = getErrorMessage(err);
        setOpenaiProviders(previousList);
        updateConfigValue('openai-compatibility', previousList);
        clearCache('openai-compatibility');
        showNotification(`${t('notification.update_failed')}: ${message}`, 'error');
      } finally {
        setConfigSwitchingKey(null);
      }
      return;
    }

    const source =
      row.kind === 'codex' ? codexConfigs : row.kind === 'claude' ? claudeConfigs : vertexConfigs;
    const current = source[row.originalIndex];
    if (!current || current.priority === nextPriority) return;

    setConfigSwitchingKey(switchingKey);
    const previousList = source;
    const nextList = previousList.map((item, idx) =>
      idx === row.originalIndex ? { ...item, priority: nextPriority } : item
    );

    if (row.kind === 'codex') {
      setCodexConfigs(nextList);
      updateConfigValue('codex-api-key', nextList);
      clearCache('codex-api-key');
    } else if (row.kind === 'claude') {
      setClaudeConfigs(nextList);
      updateConfigValue('claude-api-key', nextList);
      clearCache('claude-api-key');
    } else {
      setVertexConfigs(nextList);
      updateConfigValue('vertex-api-key', nextList);
      clearCache('vertex-api-key');
    }

    try {
      if (row.kind === 'codex') {
        await providersApi.updateCodexConfig(current, { ...current, priority: nextPriority }, row.originalIndex);
        await loadConfigs();
        showNotification(t('notification.codex_config_updated'), 'success');
      } else if (row.kind === 'claude') {
        await providersApi.updateClaudeConfig(current, { ...current, priority: nextPriority }, row.originalIndex);
        await loadConfigs();
        showNotification(t('notification.claude_config_updated'), 'success');
      } else {
        await providersApi.updateVertexConfig(current, { ...current, priority: nextPriority }, row.originalIndex);
        await loadConfigs();
        showNotification(t('notification.vertex_config_updated'), 'success');
      }
    } catch (err: unknown) {
      const message = getErrorMessage(err);
      if (row.kind === 'codex') {
        setCodexConfigs(previousList);
        updateConfigValue('codex-api-key', previousList);
        clearCache('codex-api-key');
      } else if (row.kind === 'claude') {
        setClaudeConfigs(previousList);
        updateConfigValue('claude-api-key', previousList);
        clearCache('claude-api-key');
      } else {
        setVertexConfigs(previousList);
        updateConfigValue('vertex-api-key', previousList);
        clearCache('vertex-api-key');
      }
      showNotification(`${t('notification.update_failed')}: ${message}`, 'error');
    } finally {
      setConfigSwitchingKey(null);
    }
  };

  // Dispatch deletions by provider using the existing API contract.
  const deleteGemini = (index: number) => {
    const entry = geminiKeys[index];
    if (!entry) return;
    showConfirmation({
      title: t('ai_providers.gemini_delete_title', { defaultValue: 'Delete Gemini Key' }),
      message: t('ai_providers.gemini_delete_confirm'),
      variant: 'danger',
      confirmText: t('common.confirm'),
      onConfirm: async () => {
        try {
          await providersApi.deleteGeminiKey(entry.apiKey, entry.baseUrl);
          const next = geminiKeys.filter((_, idx) => idx !== index);
          setGeminiKeys(next);
          updateConfigValue('gemini-api-key', next);
          clearCache('gemini-api-key');
          showNotification(t('notification.gemini_key_deleted'), 'success');
        } catch (err: unknown) {
          const message = getErrorMessage(err);
          showNotification(`${t('notification.delete_failed')}: ${message}`, 'error');
        }
      },
    });
  };

  const deleteInteractions = (index: number) => {
    const entry = interactionsKeys[index];
    if (!entry) return;
    showConfirmation({
      title: t('ai_providers.interactions_delete_title'),
      message: t('ai_providers.interactions_delete_confirm'),
      variant: 'danger',
      confirmText: t('common.confirm'),
      onConfirm: async () => {
        try {
          await providersApi.deleteInteractionsKey(entry.apiKey, entry.baseUrl);
          const next = interactionsKeys.filter((_, idx) => idx !== index);
          setInteractionsKeys(next);
          updateConfigValue('interactions-api-key', next);
          clearCache('interactions-api-key');
          showNotification(t('notification.interactions_key_deleted'), 'success');
        } catch (err: unknown) {
          const message = getErrorMessage(err);
          showNotification(`${t('notification.delete_failed')}: ${message}`, 'error');
        }
      },
    });
  };

  const deleteProviderEntry = (type: 'codex' | 'claude', index: number) => {
    const source = type === 'codex' ? codexConfigs : claudeConfigs;
    const entry = source[index];
    if (!entry) return;
    showConfirmation({
      title: t(`ai_providers.${type}_delete_title`, {
        defaultValue: `Delete ${type === 'codex' ? 'Codex' : 'Claude'} Config`,
      }),
      message: t(`ai_providers.${type}_delete_confirm`),
      variant: 'danger',
      confirmText: t('common.confirm'),
      onConfirm: async () => {
        try {
          if (type === 'codex') {
            await providersApi.deleteCodexConfig(entry.apiKey, entry.baseUrl);
            const next = codexConfigs.filter((_, idx) => idx !== index);
            setCodexConfigs(next);
            updateConfigValue('codex-api-key', next);
            clearCache('codex-api-key');
            showNotification(t('notification.codex_config_deleted'), 'success');
          } else {
            await providersApi.deleteClaudeConfig(entry.apiKey, entry.baseUrl);
            const next = claudeConfigs.filter((_, idx) => idx !== index);
            setClaudeConfigs(next);
            updateConfigValue('claude-api-key', next);
            clearCache('claude-api-key');
            showNotification(t('notification.claude_config_deleted'), 'success');
          }
        } catch (err: unknown) {
          const message = getErrorMessage(err);
          showNotification(`${t('notification.delete_failed')}: ${message}`, 'error');
        }
      },
    });
  };

  const deleteVertex = (index: number) => {
    const entry = vertexConfigs[index];
    if (!entry) return;
    showConfirmation({
      title: t('ai_providers.vertex_delete_title', { defaultValue: 'Delete Vertex Config' }),
      message: t('ai_providers.vertex_delete_confirm'),
      variant: 'danger',
      confirmText: t('common.confirm'),
      onConfirm: async () => {
        try {
          await providersApi.deleteVertexConfig(entry.apiKey, entry.baseUrl);
          const next = vertexConfigs.filter((_, idx) => idx !== index);
          setVertexConfigs(next);
          updateConfigValue('vertex-api-key', next);
          clearCache('vertex-api-key');
          showNotification(t('notification.vertex_config_deleted'), 'success');
        } catch (err: unknown) {
          const message = getErrorMessage(err);
          showNotification(`${t('notification.delete_failed')}: ${message}`, 'error');
        }
      },
    });
  };

  const deleteOpenai = (index: number) => {
    const entry = openaiProviders[index];
    if (!entry) return;
    showConfirmation({
      title: t('ai_providers.openai_delete_title', { defaultValue: 'Delete OpenAI Provider' }),
      message: t('ai_providers.openai_delete_confirm'),
      variant: 'danger',
      confirmText: t('common.confirm'),
      onConfirm: async () => {
        try {
          await providersApi.deleteOpenAIProvider(entry.name);
          const next = openaiProviders.filter((_, idx) => idx !== index);
          setOpenaiProviders(next);
          updateConfigValue('openai-compatibility', next);
          clearCache('openai-compatibility');
          showNotification(t('notification.openai_provider_deleted'), 'success');
        } catch (err: unknown) {
          const message = getErrorMessage(err);
          showNotification(`${t('notification.delete_failed')}: ${message}`, 'error');
        }
      },
    });
  };

  // Dispatch row callbacks.
  const setCredentialEnabled = async (
    id: string,
    authIndex: string | undefined,
    enabled: boolean
  ) => {
    setConfigSwitchingKey(`credential:${id}`);
    try {
      if (enabled) await authFilesApi.reenableProvider(id, authIndex);
      else await authFilesApi.setStatus(id, true, authIndex);
      await loadConfigs();
      showNotification(
        enabled ? t('notification.config_enabled') : t('notification.config_disabled'),
        'success'
      );
    } catch (err: unknown) {
      showNotification(`${t('notification.update_failed')}: ${getErrorMessage(err)}`, 'error');
    } finally {
      setConfigSwitchingKey(null);
    }
  };

  const handleRowToggle = (row: ProviderRow, enabled: boolean) => {
    if (
      enabled &&
      row.kind !== 'openai' &&
      row.raw.credentialStatus?.disabled &&
      !hasDisableAllModelsRule(row.raw.excludedModels)
    ) {
      void setCredentialEnabled(row.raw.credentialStatus.id, row.raw.authIndex, true);
    } else if (row.kind === 'openai') {
      void setOpenAIProviderEnabled(row.originalIndex, enabled);
    } else {
      void setConfigEnabled(row.kind, row.originalIndex, enabled);
    }
  };

  const handleRowWebsocketsToggle = (row: ProviderRow, enabled: boolean) => {
    if (row.kind !== 'codex' && row.kind !== 'claude') return;
    void setProviderWebsocketsEnabled(row.kind, row.originalIndex, enabled);
  };

  const handleRowCloakToggle = (row: ProviderRow, enabled: boolean) => {
    if (row.kind !== 'codex' && row.kind !== 'claude') return;
    void setProviderCloakEnabled(row.kind, row.originalIndex, enabled);
  };

  const handleRowDisableCoolingToggle = (row: ProviderRow, enabled: boolean) => {
    if (
      row.kind !== 'gemini' &&
      row.kind !== 'interactions' &&
      row.kind !== 'decisions' &&
      row.kind !== 'codex' &&
      row.kind !== 'claude' &&
      row.kind !== 'openai'
    ) {
      return;
    }
    void setProviderDisableCoolingEnabled(row.kind, row.originalIndex, enabled);
  };

  const handleRowNIMCompatToggle = (row: ProviderRow, enabled: boolean) => {
    if (row.kind !== 'openai') return;
    void setProviderNIMCompatEnabled(row.originalIndex, enabled);
  };

  const handleRowPriorityChange = (row: ProviderRow, priority: number) => {
    void setProviderPriority(row, priority);
  };

  const handleRowEdit = (row: ProviderRow) => {
    setDetailRowKey(null);
    setEditor({ kind: row.kind, index: row.originalIndex });
  };

  const handleRowDuplicate = (row: ProviderRow) => {
    setDetailRowKey(null);
    setEditor({ kind: row.kind, index: null, template: createProviderTemplate(row) });
  };

  const handleRowDelete = (row: ProviderRow) => {
    setDetailRowKey(null);
    if (row.kind === 'gemini') {
      deleteGemini(row.originalIndex);
    } else if (row.kind === 'interactions') {
      deleteInteractions(row.originalIndex);
    } else if (row.kind === 'decisions') {
      showConfirmation({
        title: t('ai_providers.decisions_delete_title', { defaultValue: 'Delete Decisions provider' }),
        message: t('ai_providers.decisions_delete_confirm', { defaultValue: 'Delete this Decisions provider?' }),
        onConfirm: async () => {
          try {
            await providersApi.deleteDecisionsKey(row.raw);
            clearCache('decisions-api-key');
            await loadConfigs();
          } catch (err: unknown) {
            showNotification(`${t('notification.delete_failed')}: ${getErrorMessage(err)}`, 'error');
          }
        },
      });
    } else if (row.kind === 'codex' || row.kind === 'claude') {
      deleteProviderEntry(row.kind, row.originalIndex);
    } else if (row.kind === 'vertex') {
      deleteVertex(row.originalIndex);
    } else {
      deleteOpenai(row.originalIndex);
    }
  };

  const handleAdd = (kind: ProviderKind) => {
    setDetailRowKey(null);
    setEditor({ kind, index: null });
  };

  const handlePageSizeChange = (value: string) => {
    const nextSize = Number.parseInt(value, 10);
    if (!Number.isFinite(nextSize) || nextSize <= 0) return;
    setPageSize(nextSize);
    setPage(1);
  };

  const emptyState =
    rows.length > 0 && kindFilter !== 'all' && kindCounts[kindFilter] === 0 ? (
      // Offer creation when the selected provider type has no entries.
      <EmptyState
        title={t('ai_providers.kind_empty_title', { name: PROVIDER_KIND_LABELS[kindFilter] })}
        action={
          <Button size="sm" onClick={() => handleAdd(kindFilter)} disabled={actionsDisabled}>
            {t('ai_providers.add_kind_button', { name: PROVIDER_KIND_LABELS[kindFilter] })}
          </Button>
        }
      />
    ) : rows.length > 0 && filtersActive ? (
      <EmptyState
        title={t('ai_providers.table_filtered_empty_title')}
        description={t('ai_providers.table_filtered_empty_desc')}
        action={
          <Button variant="secondary" size="sm" onClick={clearFilters} disabled={actionsDisabled}>
            {t('ai_providers.clear_filters')}
          </Button>
        }
      />
    ) : (
      <EmptyState
        title={t('ai_providers.table_empty_title')}
        description={t('ai_providers.table_empty_desc')}
      />
    );

  return (
    <div className={styles.container}>
      <div className={styles.content}>
        {error && <div className="error-box">{error}</div>}
        {cooling.error && <div role="alert" className="error-box">{cooling.error}</div>}

        <div>
          <ProviderToolbar
            kind={kindFilter}
            kindCounts={kindCounts}
            onKindChange={setKindFilter}
            searchText={searchText}
            onSearchTextChange={setSearchText}
            allModelNames={allModelNames}
            selectedModels={selectedModels}
            onSelectedModelsChange={setSelectedModels}
            sortOption={sortOption}
            onSortOptionChange={setSortOption}
            sortDirection={sortDirection}
            onSortDirectionChange={setSortDirection}
            groupByEndpoint={groupByEndpoint}
            onGroupByEndpointChange={setGroupByEndpoint}
            disabled={actionsDisabled}
            resolvedTheme={resolvedTheme}
            onAdd={handleAdd}
            onHealthCheck={() => setHealthCheckOpen(true)}
            onPelicanTest={() => setPelicanTargets([
              ...buildPelicanTestTargets(visibleRows),
              ...(kindFilter === 'all' ? nativePelicanTargets ?? [] : []),
            ])}
            pelicanDisabled={kindFilter === 'all' ? nativePelicanTargets === null || (!visibleRows.length && !nativePelicanTargets.length) : !visibleRows.length}
            healthCheckDisabled={visibleRows.length === 0}
          />

          <Card>
            <ProviderTable
              rows={pagedRows}
              cooling={cooling}
              loading={loading}
              actionsDisabled={actionsDisabled}
              toggleDisabled={actionsDisabled}
              resolvedTheme={resolvedTheme}
              emptyState={emptyState}
              onShowDetail={(row) => setDetailRowKey(row.key)}
              onEdit={handleRowEdit}
              onDuplicate={handleRowDuplicate}
              onDelete={handleRowDelete}
              onToggle={handleRowToggle}
              onPriorityChange={handleRowPriorityChange}
              onPelicanTest={(row) => setPelicanTargets(buildPelicanTestTargets([row]))}
            />
            {tableItems.length > 0 &&
              (tableItems.length > PROVIDER_TABLE_DEFAULT_PAGE_SIZE ||
                pageSize !== PROVIDER_TABLE_DEFAULT_PAGE_SIZE) && (
                <div className={styles.paginationBar}>
                  <div className={styles.paginationInfo}>
                    {t('monitoring.pagination_info', {
                      current: currentPage,
                      total: totalPages,
                      start: pageStartItem,
                      end: pageEndItem,
                      count: tableItems.length,
                    })}
                  </div>
                  <div className={styles.paginationControls}>
                    <div className={styles.pageSizeField}>
                      <span>{t('monitoring.page_size_label')}</span>
                      <Select
                        value={String(pageSize)}
                        options={PROVIDER_TABLE_PAGE_SIZE_OPTIONS.map((size) => ({
                          value: String(size),
                          label: t('monitoring.page_size_option', { count: size }),
                        }))}
                        onChange={handlePageSizeChange}
                        disabled={loading}
                        fullWidth={false}
                        ariaLabel={t('monitoring.page_size_label')}
                        className={styles.pageSizeSelect}
                        triggerClassName={styles.pageSizeSelectTrigger}
                      />
                    </div>
                    <Button
                      variant="secondary"
                      size="xs"
                      onClick={() => setPage(Math.max(1, currentPage - 1))}
                      disabled={loading || currentPage <= 1}
                    >
                      {t('monitoring.pagination_prev')}
                    </Button>
                    <Button
                      variant="secondary"
                      size="xs"
                      onClick={() => setPage(Math.min(totalPages, currentPage + 1))}
                      disabled={loading || currentPage >= totalPages}
                    >
                      {t('monitoring.pagination_next')}
                    </Button>
                  </div>
                </div>
              )}
          </Card>
        </div>
      </div>

      <NativeProviderLimits
        cooling={cooling}
        disabled={actionsDisabled}
        refreshVersion={credentialPolicyRefresh}
        onPelicanTest={setPelicanTargets}
        onPelicanTargetsChange={setNativePelicanTargets}
      />
      <ProviderDetailDrawer
        row={detailRow}
        open={detailRowKey !== null}
        usageByProvider={usageByProvider}
        resolvedTheme={resolvedTheme}
        actionsDisabled={actionsDisabled}
        toggleDisabled={actionsDisabled}
        onClose={() => setDetailRowKey(null)}
        onEdit={handleRowEdit}
        onDelete={handleRowDelete}
        onToggle={handleRowToggle}
        onToggleCredential={(id, authIndex, enabled) => void setCredentialEnabled(id, authIndex, enabled)}
        onToggleWebsockets={handleRowWebsocketsToggle}
        onToggleCloak={handleRowCloakToggle}
        onToggleDisableCooling={handleRowDisableCoolingToggle}
        onToggleNIMCompat={handleRowNIMCompatToggle}
      />
      <ProviderHealthCheckDrawer
        open={healthCheckOpen}
        rows={visibleRows}
        actionsDisabled={actionsDisabled}
        onClose={() => setHealthCheckOpen(false)}
        onApplyResultActions={applyProviderEnabledActions}
        onSetProviderEnabled={setHealthCheckProviderEnabled}
      />
      <PelicanTestDrawer
        open={pelicanTargets !== null}
        targets={pelicanTargets ?? []}
        actionsDisabled={actionsDisabled}
        onClose={closePelican}
      />
      <GeminiEditDrawer
        open={editDrawerKind === 'gemini'}
        template={template?.kind === 'gemini' ? template.config : undefined}
        editIndex={editDrawerIndex}
        disabled={actionsDisabled}
        onClose={closeEditorDrawer}
        onSaved={handleDrawerSaved}
      />
      <GeminiEditDrawer
        open={editDrawerKind === 'interactions'}
        template={template?.kind === 'interactions' ? template.config : undefined}
        editIndex={editDrawerIndex}
        disabled={actionsDisabled}
        onClose={closeEditorDrawer}
        onSaved={handleDrawerSaved}
        providerKind="interactions"
      />
      <DecisionsEditDrawer
        open={editDrawerKind === 'decisions'}
        template={template?.kind === 'decisions' ? template.config : undefined}
        editIndex={editDrawerIndex}
        disabled={actionsDisabled}
        onClose={closeEditorDrawer}
        onSaved={handleDrawerSaved}
      />
      <CodexEditDrawer
        open={editDrawerKind === 'codex'}
        template={template?.kind === 'codex' ? template.config : undefined}
        editIndex={editDrawerIndex}
        disabled={actionsDisabled}
        onClose={closeEditorDrawer}
        onSaved={handleDrawerSaved}
      />
      <VertexEditDrawer
        open={editDrawerKind === 'vertex'}
        template={template?.kind === 'vertex' ? template.config : undefined}
        editIndex={editDrawerIndex}
        disabled={actionsDisabled}
        onClose={closeEditorDrawer}
        onSaved={handleDrawerSaved}
      />
      <ClaudeEditDrawer
        open={editDrawerKind === 'claude'}
        template={template?.kind === 'claude' ? template.config : undefined}
        editIndex={editDrawerIndex}
        disabled={actionsDisabled}
        onClose={closeEditorDrawer}
        onSaved={handleDrawerSaved}
      />
      <OpenAIEditDrawer
        open={editDrawerKind === 'openai'}
        template={template?.kind === 'openai' ? template.config : undefined}
        editIndex={editDrawerIndex}
        disabled={actionsDisabled}
        onClose={closeEditorDrawer}
        onSaved={handleDrawerSaved}
      />
    </div>
  );
}

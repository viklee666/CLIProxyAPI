import { useCallback, useEffect, useState, type KeyboardEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/Button';
import { Input } from '@/components/ui/Input';
import { ToggleSwitch } from '@/components/ui/ToggleSwitch';
import { useHeaderRefresh } from '@/hooks/useHeaderRefresh';
import {
  adaptiveRoutingApi,
  configApi,
  type AdaptiveRoutingConfig,
  type AdaptiveRoutingScore,
} from '@/services/api';
import { useNotificationStore } from '@/stores';
import styles from './AdaptiveRoutingPage.module.scss';

const SCORE_PAGE_SIZE = 100;

const defaultConfig: AdaptiveRoutingConfig = {
  'top-k': 3,
  'ewma-alpha': 0.2,
  'ttft-target-ms': 30000,
  weights: { priority: 4, load: 2, 'success-rate': 2, ttft: 1 },
  'sticky-escape': {
    enabled: true,
    'min-samples': 3,
    'error-rate-threshold': 0.5,
    'ttft-threshold-ms': 30000,
    'active-request-threshold': 0,
  },
};

type PresetKey = 'balanced' | 'speed' | 'stability';

const PRESETS: Record<PresetKey, Partial<AdaptiveRoutingConfig>> = {
  balanced: {
    'top-k': 3,
    'ewma-alpha': 0.2,
    'ttft-target-ms': 15000,
    weights: { priority: 4, load: 2, 'success-rate': 2, ttft: 1.5 },
  },
  speed: {
    'top-k': 2,
    'ewma-alpha': 0.35,
    'ttft-target-ms': 6000,
    weights: { priority: 2, load: 2.5, 'success-rate': 2, ttft: 4 },
  },
  stability: {
    'top-k': 4,
    'ewma-alpha': 0.15,
    'ttft-target-ms': 25000,
    weights: { priority: 3, load: 2, 'success-rate': 4.5, ttft: 1 },
  },
};

const finiteNumber = (value: string, fallback = 0) => {
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : fallback;
};

export function AdaptiveRoutingPage() {
  const { t } = useTranslation();
  const showNotification = useNotificationStore((state) => state.showNotification);
  const [config, setConfig] = useState<AdaptiveRoutingConfig>(defaultConfig);
  const [enabled, setEnabled] = useState(false);
  const [scores, setScores] = useState<AdaptiveRoutingScore[]>([]);
  const [provider, setProvider] = useState('');
  const [model, setModel] = useState('');
  const [appliedProvider, setAppliedProvider] = useState('');
  const [appliedModel, setAppliedModel] = useState('');
  const [scorePage, setScorePage] = useState(1);
  const [scoreTotal, setScoreTotal] = useState(0);
  const [scoreTotalPages, setScoreTotalPages] = useState(0);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [loadedConfig, strategy, snapshot] = await Promise.all([
        adaptiveRoutingApi.getConfig(),
        configApi.getRoutingStrategy(),
        adaptiveRoutingApi.getScores({
          provider: appliedProvider,
          model: appliedModel,
          page: scorePage,
          pageSize: SCORE_PAGE_SIZE,
        }),
      ]);
      setConfig({
        ...defaultConfig,
        ...loadedConfig,
        weights: { ...defaultConfig.weights, ...(loadedConfig.weights ?? {}) },
        'sticky-escape': {
          ...defaultConfig['sticky-escape'],
          ...(loadedConfig['sticky-escape'] ?? {}),
        },
      });
      setEnabled(strategy === 'adaptive' && snapshot.enabled);
      setScores(snapshot.items ?? []);
      setScorePage(snapshot.page);
      setScoreTotal(snapshot.total);
      setScoreTotalPages(snapshot.total_pages);
    } catch (loadError) {
      setError(loadError instanceof Error ? loadError.message : String(loadError));
    } finally {
      setLoading(false);
    }
  }, [appliedModel, appliedProvider, scorePage]);

  useEffect(() => void load(), [load]);
  useHeaderRefresh(load);

  const save = async () => {
    setSaving(true);
    try {
      await adaptiveRoutingApi.updateConfig(config);
      showNotification(t('adaptive_routing.saved'), 'success');
      await load();
    } catch (saveError) {
      showNotification(saveError instanceof Error ? saveError.message : String(saveError), 'error');
    } finally {
      setSaving(false);
    }
  };

  const toggleEnabled = async () => {
    setSaving(true);
    try {
      await configApi.updateRoutingStrategy(enabled ? 'round-robin' : 'adaptive');
      showNotification(t(enabled ? 'adaptive_routing.disabled' : 'adaptive_routing.enabled'), 'success');
      await load();
    } catch (toggleError) {
      showNotification(toggleError instanceof Error ? toggleError.message : String(toggleError), 'error');
    } finally {
      setSaving(false);
    }
  };

  const applyPreset = (key: PresetKey) => {
    const preset = PRESETS[key];
    setConfig((current) => ({
      ...current,
      ...preset,
      weights: { ...current.weights, ...(preset.weights ?? {}) },
    }));
  };

  const setRootNumber = (key: 'top-k' | 'ewma-alpha' | 'ttft-target-ms', value: string) =>
    setConfig((current) => ({ ...current, [key]: finiteNumber(value) }));
  const setWeight = (key: keyof AdaptiveRoutingConfig['weights'], value: string) =>
    setConfig((current) => ({
      ...current,
      weights: { ...current.weights, [key]: finiteNumber(value) },
    }));
  const setStickyNumber = (
    key: Exclude<keyof AdaptiveRoutingConfig['sticky-escape'], 'enabled'>,
    value: string
  ) =>
    setConfig((current) => ({
      ...current,
      'sticky-escape': {
        ...current['sticky-escape'],
        [key]: finiteNumber(value),
      },
    }));

  const applyScoreFilters = () => {
    const nextProvider = provider.trim();
    const nextModel = model.trim();
    const filtersUnchanged = nextProvider === appliedProvider && nextModel === appliedModel;
    setScorePage(1);
    setAppliedProvider(nextProvider);
    setAppliedModel(nextModel);
    if (filtersUnchanged && scorePage === 1) {
      void load();
    }
  };

  const handleFilterKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Enter') {
      event.preventDefault();
      applyScoreFilters();
    }
  };

  const scorePageStart = scoreTotal === 0 ? 0 : (scorePage - 1) * SCORE_PAGE_SIZE + 1;
  const scorePageEnd = Math.min(scoreTotal, scorePage * SCORE_PAGE_SIZE);

  return (
    <div className={styles.page}>
      <header className={styles.header}>
        <div>
          <h1>{t('adaptive_routing.title')}</h1>
          <p>{t('adaptive_routing.enable_desc')}</p>
        </div>
        <div className={styles.actions}>
          <span className={`${styles.badge} ${enabled ? '' : styles.badgeOff}`}>
            {enabled ? t('common.enabled') : t('common.disabled')}
          </span>
          <Button variant={enabled ? 'secondary' : 'primary'} loading={saving} onClick={toggleEnabled}>
            {t(enabled ? 'adaptive_routing.switch_off' : 'adaptive_routing.switch_on')}
          </Button>
        </div>
      </header>

      <section className={styles.panel}>
        <div className={styles.panelTitle}>
          <div>
            <h2>{t('adaptive_routing.configuration')}</h2>
            <div className={styles.presetRow}>
              <span className={styles.presetLabel}>{t('adaptive_routing.preset_label')}</span>
              <Button variant="secondary" size="xs" onClick={() => applyPreset('balanced')}>
                {t('adaptive_routing.preset_balanced')}
              </Button>
              <Button variant="secondary" size="xs" onClick={() => applyPreset('speed')}>
                {t('adaptive_routing.preset_speed')}
              </Button>
              <Button variant="secondary" size="xs" onClick={() => applyPreset('stability')}>
                {t('adaptive_routing.preset_stability')}
              </Button>
            </div>
          </div>
          <Button loading={saving} onClick={save}>
            {t('common.save')}
          </Button>
        </div>

        <div className={styles.sectionGroup}>
          <div className={styles.subSection}>
            <div className={styles.subSectionHeader}>
              <div>
                <h3>{t('adaptive_routing.section_smoothing')}</h3>
                <p>{t('adaptive_routing.section_smoothing_desc')}</p>
              </div>
            </div>
            <div className={styles.gridThree}>
              <Input
                label={t('adaptive_routing.top_k')}
                hint={t('adaptive_routing.hint_top_k')}
                type="number"
                min={1}
                max={64}
                value={config['top-k']}
                onChange={(event) => setRootNumber('top-k', event.target.value)}
              />
              <Input
                label={t('adaptive_routing.ewma_alpha')}
                hint={t('adaptive_routing.hint_ewma')}
                type="number"
                min={0.01}
                max={1}
                step={0.05}
                value={config['ewma-alpha']}
                onChange={(event) => setRootNumber('ewma-alpha', event.target.value)}
              />
              <Input
                label={t('adaptive_routing.ttft_target')}
                hint={t('adaptive_routing.hint_ttft')}
                type="number"
                min={1}
                value={config['ttft-target-ms']}
                onChange={(event) => setRootNumber('ttft-target-ms', event.target.value)}
              />
            </div>
          </div>

          <div className={styles.subSection}>
            <div className={styles.subSectionHeader}>
              <div>
                <h3>{t('adaptive_routing.section_weights')}</h3>
                <p>{t('adaptive_routing.section_weights_desc')}</p>
              </div>
            </div>
            <div className={styles.grid}>
              <Input
                label={t('adaptive_routing.weight_priority')}
                hint={t('adaptive_routing.hint_weight_quota')}
                type="number"
                min={0}
                step={0.1}
                value={config.weights.priority}
                onChange={(event) => setWeight('priority', event.target.value)}
              />
              <Input
                label={t('adaptive_routing.weight_load')}
                hint={t('adaptive_routing.hint_weight_health')}
                type="number"
                min={0}
                step={0.1}
                value={config.weights.load}
                onChange={(event) => setWeight('load', event.target.value)}
              />
              <Input
                label={t('adaptive_routing.weight_success')}
                hint={t('adaptive_routing.hint_weight_success')}
                type="number"
                min={0}
                step={0.1}
                value={config.weights['success-rate']}
                onChange={(event) => setWeight('success-rate', event.target.value)}
              />
              <Input
                label={t('adaptive_routing.weight_ttft')}
                hint={t('adaptive_routing.hint_weight_latency')}
                type="number"
                min={0}
                step={0.1}
                value={config.weights.ttft}
                onChange={(event) => setWeight('ttft', event.target.value)}
              />
            </div>
          </div>

          <div className={styles.subSection}>
            <div className={styles.subSectionHeader}>
              <div>
                <h3>{t('adaptive_routing.section_escape')}</h3>
                <p>{t('adaptive_routing.section_escape_desc')}</p>
              </div>
              <ToggleSwitch
                checked={config['sticky-escape'].enabled}
                onChange={(checked) =>
                  setConfig((current) => ({
                    ...current,
                    'sticky-escape': { ...current['sticky-escape'], enabled: checked },
                  }))
                }
                label={t('adaptive_routing.sticky_escape')}
              />
            </div>
            {config['sticky-escape'].enabled ? (
              <div className={styles.grid}>
                <Input
                  label={t('adaptive_routing.min_samples')}
                  hint={t('adaptive_routing.hint_escape_consecutive')}
                  type="number"
                  min={1}
                  value={config['sticky-escape']['min-samples']}
                  onChange={(event) => setStickyNumber('min-samples', event.target.value)}
                />
                <Input
                  label={t('adaptive_routing.error_threshold')}
                  hint={t('adaptive_routing.hint_escape_delta')}
                  type="number"
                  min={0}
                  max={1}
                  step={0.05}
                  value={config['sticky-escape']['error-rate-threshold']}
                  onChange={(event) => setStickyNumber('error-rate-threshold', event.target.value)}
                />
                <Input
                  label={t('adaptive_routing.ttft_threshold')}
                  hint={t('adaptive_routing.hint_escape_ttft')}
                  type="number"
                  min={0}
                  value={config['sticky-escape']['ttft-threshold-ms']}
                  onChange={(event) => setStickyNumber('ttft-threshold-ms', event.target.value)}
                />
                <Input
                  label={t('adaptive_routing.active_threshold')}
                  hint={t('adaptive_routing.hint_escape_cooldown')}
                  type="number"
                  min={0}
                  value={config['sticky-escape']['active-request-threshold']}
                  onChange={(event) =>
                    setStickyNumber('active-request-threshold', event.target.value)
                  }
                />
              </div>
            ) : null}
          </div>
        </div>
      </section>

      <section className={styles.panel}>
        <div className={styles.panelTitle}>
          <h2>{t('adaptive_routing.live_scores')}</h2>
        </div>
        <div className={styles.toolbar}>
          <Input
            placeholder={t('adaptive_routing.provider_filter')}
            value={provider}
            onChange={(event) => setProvider(event.target.value)}
            onKeyDown={handleFilterKeyDown}
          />
          <Input
            placeholder={t('adaptive_routing.model_filter')}
            value={model}
            onChange={(event) => setModel(event.target.value)}
            onKeyDown={handleFilterKeyDown}
          />
          <Button variant="secondary" onClick={applyScoreFilters}>
            {t('adaptive_routing.filter_button')}
          </Button>
        </div>
        {loading ? <div className={styles.loading}>{t('common.loading')}</div> : null}
        {!loading && error ? <div className={styles.error}>{error}</div> : null}
        {!loading && !error && scores.length === 0 ? (
          <div className={styles.empty}>{t('adaptive_routing.no_scores')}</div>
        ) : null}
        {!loading && !error && scores.length > 0 ? (
          <>
            <div className={styles.tableWrap}>
              <table className={styles.table}>
                <thead>
                  <tr>
                    <th>{t('adaptive_routing.rank')}</th>
                    <th>{t('common.account', { defaultValue: 'Account' })}</th>
                    <th>{t('common.provider')}</th>
                    <th>{t('common.priority')}</th>
                    <th>{t('adaptive_routing.score')}</th>
                    <th>{t('adaptive_routing.active')}</th>
                    <th>{t('adaptive_routing.success_rate')}</th>
                    <th>TTFT</th>
                    <th>{t('adaptive_routing.samples')}</th>
                    <th>{t('common.status')}</th>
                  </tr>
                </thead>
                <tbody>
                  {scores.map((item) => (
                    <tr key={item.auth_id}>
                      <td>{item.rank || '-'}</td>
                      <td title={item.auth_id}>
                        <b>{item.auth_index || item.auth_id}</b>
                      </td>
                      <td>{item.provider}</td>
                      <td>{item.priority}</td>
                      <td>{item.score.toFixed(3)}</td>
                      <td>{item.active_requests}</td>
                      <td>{(item.success_rate * 100).toFixed(1)}%</td>
                      <td>{item.ttft_ms > 0 ? `${Math.round(item.ttft_ms)} ms` : '-'}</td>
                      <td>
                        {item.outcome_samples} / {item.ttft_samples}
                      </td>
                      <td className={item.escape_sticky ? styles.warning : ''}>
                        {item.escape_sticky
                          ? t('adaptive_routing.escape')
                          : item.eligible
                            ? t('adaptive_routing.eligible')
                            : t('adaptive_routing.ineligible')}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {scoreTotalPages > 1 ? (
              <div className={styles.pagination}>
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => setScorePage((current) => Math.max(1, current - 1))}
                  disabled={loading || scorePage <= 1}
                >
                  {t('common.page_prev')}
                </Button>
                <span>
                  {scorePageStart}-{scorePageEnd} / {scoreTotal} · {scorePage} / {scoreTotalPages}
                </span>
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => setScorePage((current) => Math.min(scoreTotalPages, current + 1))}
                  disabled={loading || scorePage >= scoreTotalPages}
                >
                  {t('common.page_next')}
                </Button>
              </div>
            ) : null}
          </>
        ) : null}
      </section>
    </div>
  );
}

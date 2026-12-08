import { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/Button';
import { tenantObservabilityApi } from '@/services/api';
import styles from './TenantPanel.module.scss';

const startOfToday = () => {
  const now = new Date();
  now.setHours(0, 0, 0, 0);
  return now.getTime();
};

const asRecord = (value: unknown): Record<string, unknown> =>
  value && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};

const asArray = (value: unknown): Array<Record<string, unknown>> =>
  Array.isArray(value) ? value.map((item) => asRecord(item)) : [];

const numericValue = (record: Record<string, unknown>, ...keys: string[]): number | null => {
  for (const key of keys) {
    const raw = record[key];
    if (typeof raw === 'number' && Number.isFinite(raw)) return raw;
  }
  return null;
};

const formatCount = (value: number) => new Intl.NumberFormat().format(Math.round(value));

const formatMetricLabel = (key: string, t: (k: string, opts?: Record<string, unknown>) => string) => {
  const map: Record<string, string> = {
    total_requests: t('tenant_panel.metric_requests'),
    total_calls: t('tenant_panel.metric_requests'),
    requests: t('tenant_panel.metric_requests'),
    success_rate: t('tenant_panel.metric_success_rate'),
    total_tokens: t('tenant_panel.metric_total_tokens'),
    input_tokens: t('tenant_panel.metric_input_tokens'),
    output_tokens: t('tenant_panel.metric_output_tokens'),
    failed_requests: t('tenant_panel.metric_failed'),
    failure_calls: t('tenant_panel.metric_failed'),
    avg_latency_ms: t('tenant_panel.metric_avg_latency'),
  };
  return map[key] ?? key.replace(/_/g, ' ');
};

const formatMetricValue = (key: string, value: unknown): string => {
  if (value === null || value === undefined) return '-';
  if (typeof value === 'number') {
    if (key.includes('rate')) {
      const pct = value <= 1 ? value * 100 : value;
      return `${pct.toFixed(1)}%`;
    }
    if (key.includes('latency') || key.endsWith('_ms')) {
      return `${Math.round(value)} ms`;
    }
    return formatCount(value);
  }
  if (typeof value === 'boolean') return value ? '✓' : '—';
  return String(value);
};

export function TenantDashboardPage() {
  const { t, i18n } = useTranslation();
  const [data, setData] = useState<Record<string, unknown>>({});
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      setData(await tenantObservabilityApi.dashboard(startOfToday()));
    } catch (loadError) {
      setError(loadError instanceof Error ? loadError.message : String(loadError));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const summary = useMemo(() => {
    const candidate = asRecord(data.summary);
    const today = asRecord(data.today);
    if (Object.keys(candidate).length > 0) return candidate;
    if (Object.keys(today).length > 0) return today;
    return data;
  }, [data]);

  const metrics = Object.entries(summary).filter(([, value]) =>
    ['string', 'number', 'boolean'].includes(typeof value)
  );

  const timelinePoints = useMemo(() => {
    const raw = asArray(data.timeline ?? data.traffic_timeline);
    return raw.map((point, index) => {
      const requests = numericValue(point, 'requests', 'calls', 'total_calls', 'count') ?? 0;
      const tokens = numericValue(point, 'tokens', 'total_tokens') ?? 0;
      const ts = numericValue(point, 'bucket_ms', 'timestamp_ms', 'ts');
      const label = ts
        ? new Date(ts).toLocaleTimeString(i18n.language, { hour: '2-digit', minute: '2-digit' })
        : String(point.label ?? point.bucket ?? `#${index + 1}`);
      return { label, requests, tokens };
    });
  }, [data, i18n.language]);

  const maxTimelineRequests = Math.max(1, ...timelinePoints.map((p) => p.requests));

  const modelShares = useMemo(() => {
    const raw = asArray(data.model_share ?? data.top_models_today ?? data.models);
    const items = raw.map((entry) => ({
      model: String(entry.model ?? entry.name ?? '-'),
      requests: numericValue(entry, 'requests', 'calls', 'count') ?? 0,
      tokens: numericValue(entry, 'tokens', 'total_tokens') ?? 0,
    }));
    const total = items.reduce((acc, item) => acc + (item.tokens || item.requests), 0);
    return items
      .sort((a, b) => (b.tokens || b.requests) - (a.tokens || a.requests))
      .slice(0, 8)
      .map((item) => ({
        ...item,
        share: total > 0 ? ((item.tokens || item.requests) / total) * 100 : 0,
      }));
  }, [data]);

  return (
    <div className={styles.page}>
      <header className={styles.header}>
        <div>
          <h1>{t('tenant_panel.dashboard_title')}</h1>
          <p>{t('tenant_panel.dashboard_subtitle')}</p>
        </div>
        <Button variant="secondary" onClick={() => void load()} loading={loading}>
          {t('common.refresh')}
        </Button>
      </header>
      {error ? <div className={styles.error}>{error}</div> : null}
      {!error && loading ? <div className={styles.loading}>{t('common.loading')}</div> : null}
      {!error && !loading ? (
        <>
          <section className={styles.metrics}>
            {metrics.length > 0 ? (
              metrics.map(([key, value]) => (
                <div className={styles.metric} key={key}>
                  <span>{formatMetricLabel(key, t)}</span>
                  <b title={formatMetricValue(key, value)}>{formatMetricValue(key, value)}</b>
                </div>
              ))
            ) : (
              <div className={styles.empty}>{t('tenant_panel.no_data')}</div>
            )}
          </section>

          {(timelinePoints.length > 0 || modelShares.length > 0) && (
            <div className={styles.visualGrid}>
              <section className={styles.summaryBlock}>
                <h2>{t('tenant_panel.timeline_title')}</h2>
                {timelinePoints.length > 0 ? (
                  <div className={styles.miniChart}>
                    {timelinePoints.slice(-24).map((point, index) => (
                      <div
                        className={styles.miniChartCol}
                        key={`${point.label}-${index}`}
                        title={`${point.label}: ${formatCount(point.requests)} req / ${formatCount(point.tokens)} tok`}
                      >
                        <div
                          className={styles.miniChartBar}
                          style={{
                            height: `${Math.max(4, Math.round((point.requests / maxTimelineRequests) * 100))}%`,
                          }}
                        />
                        {index % Math.max(1, Math.ceil(timelinePoints.length / 6)) === 0 ? (
                          <span className={styles.miniChartLabel}>{point.label}</span>
                        ) : null}
                      </div>
                    ))}
                  </div>
                ) : (
                  <div className={styles.empty}>{t('tenant_panel.no_data')}</div>
                )}
              </section>

              <section className={styles.summaryBlock}>
                <h2>{t('tenant_panel.model_share_title')}</h2>
                {modelShares.length > 0 ? (
                  <div className={styles.barList}>
                    {modelShares.map((item) => (
                      <div className={styles.barRow} key={item.model}>
                        <div className={styles.barRowMeta}>
                          <span title={item.model}>{item.model}</span>
                          <strong>
                            {formatCount(item.requests)} · {item.share.toFixed(1)}%
                          </strong>
                        </div>
                        <div className={styles.barTrack}>
                          <div
                            className={styles.barFill}
                            style={{ width: `${Math.max(2, item.share)}%` }}
                          />
                        </div>
                      </div>
                    ))}
                  </div>
                ) : (
                  <div className={styles.empty}>{t('tenant_panel.no_data')}</div>
                )}
              </section>
            </div>
          )}
        </>
      ) : null}
    </div>
  );
}

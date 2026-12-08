import { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/Button';
import { tenantObservabilityApi } from '@/services/api';
import styles from './TenantPanel.module.scss';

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
  return String(value);
};

export function TenantMonitoringPage() {
  const { t, i18n } = useTranslation();
  const [hours, setHours] = useState(24);
  const [data, setData] = useState<Record<string, unknown>>({});
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    const toMS = Date.now();
    try {
      setData(await tenantObservabilityApi.analytics(toMS - hours * 60 * 60 * 1000, toMS));
    } catch (loadError) {
      setError(loadError instanceof Error ? loadError.message : String(loadError));
    } finally {
      setLoading(false);
    }
  }, [hours]);

  useEffect(() => {
    void load();
  }, [load]);

  const summary = useMemo(() => asRecord(data.summary), [data]);
  const summaryEntries = Object.entries(summary).filter(([, value]) =>
    ['string', 'number', 'boolean'].includes(typeof value)
  );

  const timelinePoints = useMemo(() => {
    const raw = asArray(data.timeline ?? data.series ?? data.buckets);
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

  const modelBreakdown = useMemo(() => {
    const raw = asArray(data.models ?? data.model_share ?? data.by_model);
    const items = raw.map((entry) => ({
      model: String(entry.model ?? entry.name ?? '-'),
      requests: numericValue(entry, 'requests', 'calls', 'count') ?? 0,
      tokens: numericValue(entry, 'tokens', 'total_tokens') ?? 0,
    }));
    const total = items.reduce((acc, item) => acc + (item.requests || item.tokens), 0);
    return items
      .sort((a, b) => (b.requests || b.tokens) - (a.requests || a.tokens))
      .slice(0, 10)
      .map((item) => ({
        ...item,
        share: total > 0 ? ((item.requests || item.tokens) / total) * 100 : 0,
      }));
  }, [data]);

  return (
    <div className={styles.page}>
      <header className={styles.header}>
        <div>
          <h1>{t('tenant_panel.monitoring_title')}</h1>
          <p>{t('tenant_panel.monitoring_subtitle')}</p>
        </div>
        <div className={styles.actions}>
          {[24, 168, 720].map((value) => (
            <Button
              key={value}
              size="sm"
              variant={hours === value ? 'primary' : 'secondary'}
              onClick={() => setHours(value)}
            >
              {value === 24 ? '24h' : value === 168 ? '7d' : '30d'}
            </Button>
          ))}
          <Button variant="secondary" onClick={() => void load()} loading={loading}>
            {t('common.refresh')}
          </Button>
        </div>
      </header>
      {error ? <div className={styles.error}>{error}</div> : null}
      {loading && !error ? <div className={styles.loading}>{t('common.loading')}</div> : null}
      {!loading && !error ? (
        <>
          <section className={styles.metrics}>
            {summaryEntries.map(([key, value]) => (
              <div className={styles.metric} key={key}>
                <span>{formatMetricLabel(key, t)}</span>
                <b>{formatMetricValue(key, value)}</b>
              </div>
            ))}
            {summaryEntries.length === 0 ? (
              <div className={styles.empty}>{t('tenant_panel.no_data')}</div>
            ) : null}
          </section>

          {(timelinePoints.length > 0 || modelBreakdown.length > 0) && (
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
                {modelBreakdown.length > 0 ? (
                  <div className={styles.barList}>
                    {modelBreakdown.map((item) => (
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

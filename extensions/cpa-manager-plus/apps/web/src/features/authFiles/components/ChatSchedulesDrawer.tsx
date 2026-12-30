import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/Button';
import { Drawer } from '@/components/ui/Drawer';
import { IconTimer } from '@/components/ui/icons';
import {
  buildCredentialPelicanTestTargets,
  resolvePelicanTestTarget,
} from '@/components/providers/PelicanTestDrawer/pelicanTest';
import { apiClient } from '@/services/api/client';
import type { AuthFileItem } from '@/types';
import styles from './ChatSchedulesDrawer.module.scss';

const endpoint = '/v8/management/requests/chat-schedules';
const repeats = ['once', 'daily', 'weekly', 'monthly', 'yearly', 'dates'] as const;
type Plan = {
  auth_ids: string[];
  model: string;
  prompt: string;
  zone: string;
  start: string;
  end?: string;
  times: string[];
  repeat: (typeof repeats)[number];
  weekdays?: number[];
  dates?: string[];
};
type Task = Plan & {
  id: string;
  next?: string;
  last?: string;
  paused: boolean;
  status?: string;
  failed?: string[];
};
type State = { default_prompt: string; tasks: Task[] };
const pad = (n: number) => String(n).padStart(2, '0');
function initialPlan(): Plan {
  const d = new Date(Date.now() + 3600000);
  return {
    auth_ids: [],
    model: '',
    prompt: '',
    zone: Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC',
    start: `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`,
    times: [`${pad(d.getHours())}:${pad(d.getMinutes())}`],
    repeat: 'once',
    weekdays: [d.getDay()],
  };
}

export function ChatSchedulesDrawer({
  files,
  onClose,
  disabled,
}: {
  files: AuthFileItem[];
  onClose: () => void;
  disabled: boolean;
}) {
  const { t, i18n } = useTranslation();
  const [state, setState] = useState<State>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [plan, setPlan] = useState<Plan>(initialPlan);
  const [editing, setEditing] = useState<string | null>(null);
  const [models, setModels] = useState<string[]>([]);
  const [resolving, setResolving] = useState(false);
  const [targetError, setTargetError] = useState('');
  const update = (fields: Partial<Plan>) => {
    setPlan((p) => ({ ...p, ...fields }));
    setNotice('');
  };
  const locked = disabled || busy || !state;

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    void apiClient
      .getV8<State>(endpoint, { signal })
      .then((data) => {
        if (signal.aborted) return;
        setState(data);
        setPlan((p) => ({ ...p, prompt: data.default_prompt }));
        if (files.length) setEditing('');
      })
      .catch((e) => {
        if (!signal.aborted) setError(String(e));
      });
    return () => controller.abort();
  }, [files]);

  useEffect(() => {
    if (editing !== '') return;
    const controller = new AbortController();
    const { signal } = controller;
    setResolving(true);
    setTargetError('');
    void (async () => {
      const ids: string[] = [];
      let shared: string[] | undefined;
      for (const target of buildCredentialPelicanTestTargets(files)) {
        const resolved = await resolvePelicanTestTarget(target, signal);
        if (signal.aborted) return;
        ids.push(resolved.authId);
        const available = new Set(resolved.modelNames);
        shared = shared ? shared.filter((m) => available.has(m)) : resolved.modelNames;
      }
      setModels(shared ?? []);
      setPlan((p) => ({ ...p, auth_ids: ids, model: shared?.[0] ?? '' }));
      if (!shared?.length) setTargetError('no_models');
    })()
      .catch(() => {
        if (!signal.aborted) setTargetError('invalid_targets');
      })
      .finally(() => {
        if (!signal.aborted) setResolving(false);
      });
    return () => controller.abort();
  }, [editing, files]);

  const submit = async (action: string, id?: string) => {
    if (busy) return;
    setBusy(true);
    setError('');
    setNotice('');
    try {
      const data =
        action === 'refresh'
          ? await apiClient.getV8<State>(endpoint)
          : await apiClient.postV8<State>(endpoint, {
              action,
              id,
              plan: action === 'save' ? plan : undefined,
              default_prompt: action === 'default' ? plan.prompt : undefined,
            });
      setState(data);
      if (action === 'save') setEditing(null);
      if (action !== 'refresh') setNotice(action === 'default' ? 'default_saved' : 'saved');
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };
  const list = (key: 'times' | 'dates') => {
    const entries = plan[key] ?? [];
    const label = t(`chat_schedule.${key}`);
    return (
      <div className={styles.stack}>
        <div className={styles.row}>
          <strong>{label}</strong>
          {(key === 'dates' || plan.repeat !== 'once') && (
            <Button
              size="sm"
              variant="secondary"
              disabled={entries.length >= (key === 'dates' ? 366 : 24)}
              onClick={() => update({ [key]: [...entries, ''] })}
            >
              + {t('common.add')}
            </Button>
          )}
        </div>
        <div className={styles.row}>
          {entries.map((value, i) => (
            <span key={i} className={styles.row}>
              <input
                type={key === 'dates' ? 'date' : 'time'}
                aria-label={`${label} ${i + 1}`}
                value={value}
                onChange={(e) =>
                  update({ [key]: entries.map((s, index) => (i === index ? e.target.value : s)) })
                }
              />
              {entries.length > 1 && (
                <Button
                  size="sm"
                  variant="secondary"
                  aria-label={t('common.delete')}
                  onClick={() => update({ [key]: entries.filter((_, index) => index !== i) })}
                >
                  ×
                </Button>
              )}
            </span>
          ))}
        </div>
      </div>
    );
  };
  const weekdays = plan.weekdays ?? [];
  const canSave =
    !locked &&
    !resolving &&
    !!plan.auth_ids.length &&
    !!plan.model.trim() &&
    !!plan.prompt.trim() &&
    plan.times.every(Boolean) &&
    (plan.repeat === 'dates' ? plan.dates?.length && plan.dates.every(Boolean) : plan.start) &&
    (plan.repeat !== 'weekly' || weekdays.length);
  const format = (s: string, zone: string) => new Date(s).toLocaleString(i18n?.language, { timeZone: zone });

  return (
    <Drawer
      open
      onClose={onClose}
      width={740}
      title={
        <>
          <IconTimer size={18} />
          {t('chat_schedule.title')}
        </>
      }
      footer={
        <>
          <Button variant="secondary" size="sm" onClick={onClose}>
            {t('common.close')}
          </Button>
          {editing !== null && (
            <Button size="sm" disabled={!canSave} loading={busy} onClick={() => void submit('save', editing)}>
              {t('common.save')}
            </Button>
          )}
        </>
      }
    >
      <div className={styles.stack}>
        <small>{t('chat_schedule.hint')}</small>
        {error && (
          <div className={styles.error} role="alert">
            {error}
          </div>
        )}
        {notice && <span role="status">{t(`chat_schedule.${notice}`)}</span>}
        {editing !== null ? (
          <fieldset disabled={locked} className={styles.stack}>
            <div className={styles.row}>
              <Button
                size="sm"
                variant="secondary"
                onClick={() => {
                  setEditing(null);
                  setError('');
                }}
              >
                {t('chat_schedule.all')}
              </Button>
              <strong>
                {t('chat_schedule.targets')} ({editing ? plan.auth_ids.length : files.length})
              </strong>
            </div>
            <small>{editing ? plan.auth_ids.join(', ') : files.map((file) => file.name).join(', ')}</small>
            {resolving && !editing && <small>{t('ai_providers.pelican_resolving')}</small>}
            {!editing && targetError && (
              <span className={styles.error}>{t(`chat_schedule.${targetError}`)}</span>
            )}
            <label>
              {t('ai_providers.pelican_model')}
              {editing ? (
                <input value={plan.model} onChange={(e) => update({ model: e.target.value })} />
              ) : (
                <select value={plan.model} onChange={(e) => update({ model: e.target.value })}>
                  {models.map((m) => (
                    <option key={m}>{m}</option>
                  ))}
                </select>
              )}
            </label>
            <label>
              {t('chat_schedule.message')}
              <textarea
                value={plan.prompt}
                rows={4}
                maxLength={100000}
                onChange={(e) => update({ prompt: e.target.value })}
              />
            </label>
            <div className={styles.row}>
              <Button
                size="sm"
                variant="secondary"
                disabled={!plan.prompt.trim() || plan.prompt === state?.default_prompt}
                onClick={() => void submit('default')}
              >
                {t('chat_schedule.default')}
              </Button>
              <Button
                size="sm"
                variant="secondary"
                onClick={() => update({ prompt: state?.default_prompt ?? '' })}
              >
                {t('common.reset')}
              </Button>
            </div>
            <div className={styles.row}>
              <label>
                {t('chat_schedule.repeat')}
                <select
                  value={plan.repeat}
                  onChange={(e) => {
                    const repeat = e.target.value as Plan['repeat'];
                    update({
                      repeat,
                      times: repeat === 'once' ? plan.times.slice(0, 1) : plan.times,
                      end: repeat === 'once' || repeat === 'dates' ? '' : plan.end,
                      dates: plan.dates ?? [plan.start],
                    });
                  }}
                >
                  {repeats.map((r) => (
                    <option key={r} value={r}>
                      {t(`chat_schedule.${r}`)}
                    </option>
                  ))}
                </select>
              </label>
              <label>
                {t('chat_schedule.zone')}
                <input value={plan.zone} onChange={(e) => update({ zone: e.target.value })} />
              </label>
            </div>
            {plan.repeat === 'dates' ? (
              list('dates')
            ) : (
              <div className={styles.row}>
                <label>
                  {t('chat_schedule.start')}
                  <input type="date" value={plan.start} onChange={(e) => update({ start: e.target.value })} />
                </label>
                {plan.repeat !== 'once' && (
                  <label>
                    {t('chat_schedule.end')}
                    <input
                      type="date"
                      value={plan.end ?? ''}
                      min={plan.start}
                      onChange={(e) => update({ end: e.target.value })}
                    />
                  </label>
                )}
              </div>
            )}
            {plan.repeat === 'weekly' && (
              <div className={styles.row}>
                {[1, 2, 3, 4, 5, 6, 0].map((n) => (
                  <label key={n}>
                    <input
                      type="checkbox"
                      checked={weekdays.includes(n)}
                      onChange={(e) =>
                        update({
                          weekdays: e.target.checked ? [...weekdays, n] : weekdays.filter((d) => d !== n),
                        })
                      }
                    />
                    {new Date(2024, 0, 7 + n).toLocaleDateString(i18n?.language, { weekday: 'short' })}
                  </label>
                ))}
              </div>
            )}
            {list('times')}
          </fieldset>
        ) : (
          <>
            <div className={styles.row}>
              <Button size="sm" variant="secondary" disabled={busy} onClick={() => void submit('refresh')}>
                {t('common.refresh')}
              </Button>
              {!!files.length && (
                <Button
                  size="sm"
                  disabled={locked}
                  onClick={() => {
                    setPlan({ ...initialPlan(), prompt: state?.default_prompt ?? '' });
                    setEditing('');
                    setNotice('');
                  }}
                >
                  {t('common.add')}
                </Button>
              )}
            </div>
            {state && !state.tasks.length && <small>{t('chat_schedule.empty')}</small>}
            {state?.tasks.map((task) => {
              const inactive = locked || task.status === 'running';
              const next = task.next && !task.next.startsWith('0001-') ? format(task.next, task.zone) : '';
              return (
                <section key={task.id} className={styles.stack}>
                  <strong>
                    {task.model} · {t(`chat_schedule.${task.repeat}`)} · {task.times.join(', ')} ({task.zone})
                  </strong>
                  <small>{task.auth_ids.join(', ')}</small>
                  <details>
                    <summary>{t('chat_schedule.message')}</summary>
                    <pre>{task.prompt}</pre>
                  </details>
                  <span>
                    {task.paused
                      ? t('chat_schedule.paused')
                      : next
                        ? `${t('chat_schedule.next')}: ${next}`
                        : t('chat_schedule.done')}
                  </span>
                  {task.status && task.last && (
                    <small>
                      {format(task.last, task.zone)} · {t(`chat_schedule.${task.status}`)}{' '}
                      {task.failed?.join(', ')}
                    </small>
                  )}
                  <div className={styles.row}>
                    <Button
                      size="sm"
                      disabled={inactive}
                      onClick={() => {
                        setEditing(task.id);
                        setPlan(task);
                        setResolving(false);
                        setNotice('');
                        setError('');
                      }}
                    >
                      {t('common.edit')}
                    </Button>
                    {next && (
                      <Button
                        size="sm"
                        variant="secondary"
                        disabled={inactive}
                        onClick={() => void submit(task.paused ? 'resume' : 'pause', task.id)}
                      >
                        {t(task.paused ? 'chat_schedule.resume' : 'chat_schedule.pause')}
                      </Button>
                    )}
                    <Button
                      size="sm"
                      variant="danger"
                      disabled={inactive}
                      onClick={() => {
                        if (window.confirm(t('chat_schedule.delete'))) void submit('delete', task.id);
                      }}
                    >
                      {t('common.delete')}
                    </Button>
                  </div>
                </section>
              );
            })}
          </>
        )}
      </div>
    </Drawer>
  );
}

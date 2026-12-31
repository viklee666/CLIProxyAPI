import { useMemo, useState } from 'react';
import { IconChevronDown } from '@/components/ui/icons';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/Button';
import { Input } from '@/components/ui/Input';
import { Select } from '@/components/ui/Select';
import { ToggleSwitch } from '@/components/ui/ToggleSwitch';
import { formatRequestScopedErrors, parseRequestScopedErrors } from './requestScopedErrors';
import type { RequestScopedErrorRule } from './requestScopedErrors';
import styles from './AiProvidersPage.module.scss';

type RequestScopedErrorsEditorProps = {
  value: string;
  onChange: (value: string) => void;
  disabled?: boolean;
  showStreamRetry?: boolean;
};

const actions = ['stop', 'stop-and-cooldown', 'continue', 'continue-and-cooldown'];

export function RequestScopedErrorsEditor({
  value,
  onChange,
  disabled = false,
  showStreamRetry = false,
}: RequestScopedErrorsEditorProps) {
  const { t } = useTranslation();
  const parsed = useMemo(() => parseRequestScopedErrors(value, false), [value]);
  const validationError = parseRequestScopedErrors(value).error;
  const [expanded, setExpanded] = useState<number | null>(null);
  const rules = parsed.rules ?? [];
  const update = (index: number, patch: Partial<RequestScopedErrorRule>) =>
    onChange(
      formatRequestScopedErrors(
        rules.map((rule, i) => (i === index ? { ...rule, ...patch } : rule))
      )
    );

  return (
    <div className="form-group">
      <label>{t('ai_providers.request_scoped_errors_label')}</label>
      <div className={styles.sectionHint}>{t('ai_providers.request_scoped_errors_hint')}</div>
      {rules.map((rule, index) => (
        <div key={index} className={styles.errorRule}>
          <button
            type="button"
            className={styles.ruleSummary}
            aria-expanded={expanded === index}
            aria-invalid={Boolean(
              validationError && parseRequestScopedErrors(formatRequestScopedErrors([rule])).error
            )}
            onClick={() => setExpanded(expanded === index ? null : index)}
          >
            <span>{t('ai_providers.error_rule_number', { number: index + 1 })}</span>
            <strong>{rule.status ?? '—'}</strong>
            <span className={styles.ruleMatch}>
              {rule.match?.join(', ') || rule.matchRegexr?.join(', ')}
            </span>
            <span>{t(`ai_providers.error_rule_action_${rule.action ?? 'stop'}`)}</span>
            <IconChevronDown size={16} aria-hidden />
          </button>
          {expanded === index && (
            <fieldset
              disabled={disabled}
              className={styles.ruleFields}
              aria-label={t('ai_providers.error_rule_number', { number: index + 1 })}
            >
              <Input
                label={t('ai_providers.error_rule_status')}
                hint={t('ai_providers.error_rule_status_hint')}
                type="number"
                min={100}
                max={599}
                step={1}
                value={rule.status ?? 429}
                onChange={(event) =>
                  update(index, {
                    status: event.target.value === '' ? 0 : Number(event.target.value),
                  })
                }
              />
              <div className="form-group">
                <label>{t('ai_providers.error_rule_action')}</label>
                <Select
                  value={rule.action ?? 'stop'}
                  options={actions.map((action) => ({
                    value: action,
                    label: t(`ai_providers.error_rule_action_${action}`),
                  }))}
                  onChange={(action) => update(index, { action })}
                  disabled={disabled}
                  ariaLabel={t('ai_providers.error_rule_action')}
                />
              </div>
              <div className="form-group">
                <label>
                  {t('ai_providers.error_rule_match')}
                  <textarea
                    className="input"
                    rows={3}
                    value={(rule.match ?? []).join('\n')}
                    onChange={(event) => update(index, { match: event.target.value.split('\n') })}
                  />
                </label>
                <div className={styles.sectionHint}>{t('ai_providers.error_rule_match_hint')}</div>
              </div>
              <div className="form-group">
                <label>
                  {t('ai_providers.error_rule_regex')}
                  <textarea
                    className="input"
                    rows={2}
                    value={(rule.matchRegexr ?? []).join('\n')}
                    onChange={(event) =>
                      update(index, { matchRegexr: event.target.value.split('\n') })
                    }
                    spellCheck={false}
                  />
                </label>
              </div>
              <Input
                label={t('ai_providers.error_rule_retry_count')}
                hint={t('ai_providers.error_rule_retry_hint')}
                type="number"
                min={0}
                step={1}
                value={rule.retryCount ?? 0}
                onChange={(event) => update(index, { retryCount: Number(event.target.value) })}
              />
              <Input
                label={t('ai_providers.error_rule_retry_interval')}
                type="number"
                min={0}
                step={1}
                value={rule.retryIntervalSeconds ?? 0}
                onChange={(event) =>
                  update(index, { retryIntervalSeconds: Number(event.target.value) })
                }
              />
              {showStreamRetry && rule.status === 502 && (
                <>
                  <div className="form-group">
                    <ToggleSwitch
                      label={t('ai_providers.error_rule_stream_retry')}
                      checked={rule.streamRetryCount !== undefined}
                      disabled={disabled}
                      onChange={(enabled) => update(index, { streamRetryCount: enabled ? 2 : undefined })}
                    />
                    <div className={styles.sectionHint}>{t('ai_providers.error_rule_stream_retry_hint')}</div>
                  </div>
                  {rule.streamRetryCount !== undefined && (
                    <Input
                      label={t('ai_providers.error_rule_stream_retry_count')}
                      type="number"
                      min={1}
                      step={1}
                      value={rule.streamRetryCount || ''}
                      onChange={(event) => update(index, { streamRetryCount: Number(event.target.value) })}
                      onBlur={() => {
                        if (rule.streamRetryCount === 0) update(index, { streamRetryCount: undefined });
                      }}
                    />
                  )}
                </>
              )}
              <Button
                variant="danger"
                size="sm"
                onClick={() => {
                  setExpanded(null);
                  onChange(formatRequestScopedErrors(rules.filter((_, i) => i !== index)));
                }}
                disabled={disabled}
              >
                {t('ai_providers.error_rule_remove')}
              </Button>
            </fieldset>
          )}
        </div>
      ))}
      {validationError ? (
        <div className="error-box" role="alert">
          {t(`ai_providers.request_scoped_errors_${validationError}`)}
        </div>
      ) : null}
      <Button
        variant="secondary"
        size="sm"
        disabled={disabled || Boolean(parsed.error)}
        onClick={() => {
          setExpanded(rules.length);
          onChange(
            formatRequestScopedErrors([...rules, { status: 429, action: 'continue-and-cooldown' }])
          );
        }}
      >
        {t('ai_providers.error_rule_add')}
      </Button>
    </div>
  );
}

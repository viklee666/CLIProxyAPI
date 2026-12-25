import { useTranslation } from 'react-i18next';
import { Input } from '@/components/ui/Input';
import { ToggleSwitch } from '@/components/ui/ToggleSwitch';
import type { TurnGuard } from '@/types/provider';
import styles from './ProviderEditor.module.scss';
import { numericFields, validTurnGuard } from './turnGuard';

export function TurnGuardInput({
  value,
  onChange,
  disabled = false,
}: {
  value?: TurnGuard | null;
  onChange: (next: TurnGuard) => void;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  const guard: TurnGuard = value ?? { enabled: false, 'max-turns': 85, 'keep-recent-turns': 30 };
  return (
    <fieldset disabled={disabled}>
      <legend>{t('turn_guard.title')}</legend>
      <div className="form-group">
        <ToggleSwitch
          label={t('turn_guard.enabled')}
          checked={guard.enabled === true}
          onChange={(enabled) => onChange({ ...guard, enabled })}
          disabled={disabled}
        />
        {guard.enabled && (
          <>
            <p className="hint">{t('turn_guard.hint')}</p>
            <div className={styles.limitsFields}>
              {numericFields.map((key) => (
                <Input
                  key={key}
                  type="number"
                  label={t('turn_guard.' + key)}
                  min={key === 'keep-recent-turns' ? 1 : key === 'max-digest-chars' ? 128 : 0}
                  step={1}
                  value={
                    guard[key] ??
                    (key === 'keep-recent-turns' ? 1 : key === 'max-digest-chars' ? 18000 : 0)
                  }
                  onChange={(event) => onChange({ ...guard, [key]: Number(event.target.value) })}
                  disabled={disabled}
                />
              ))}
            </div>
            {!validTurnGuard(guard) && <div role="alert">{t('turn_guard.invalid')}</div>}
            <ToggleSwitch
              label={t('turn_guard.handoff')}
              checked={guard.mode === 'handoff'}
              onChange={(handoff) =>
                onChange({ ...guard, mode: handoff ? 'handoff' : 'checkpoint' })
              }
              disabled={disabled}
            />
            {(['rotate-cache-key', 'log-compactions'] as const).map((key) => (
              <ToggleSwitch
                key={key}
                label={t('turn_guard.' + key)}
                checked={guard[key] ?? false}
                onChange={(checked) => onChange({ ...guard, [key]: checked })}
                disabled={disabled}
              />
            ))}
          </>
        )}
      </div>
    </fieldset>
  );
}

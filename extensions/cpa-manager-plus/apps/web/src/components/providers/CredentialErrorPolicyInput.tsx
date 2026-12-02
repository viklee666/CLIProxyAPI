import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/Button';
import { ToggleSwitch } from '@/components/ui/ToggleSwitch';
import { Input } from '@/components/ui/Input';
import type { CredentialErrorPolicy } from '@/types/provider';
import {
  defaultCooldownCodes,
  defaultDisableCodes,
  validErrorPolicy,
} from './credentialErrorPolicy';

function StatusCodesInput({
  label,
  codes,
  onChange,
  disabled,
}: {
  label: string;
  codes: number[];
  onChange: (codes: number[]) => void;
  disabled: boolean;
}) {
  const normalized = codes.join(', ');
  const [draft, setDraft] = useState({ normalized, text: normalized });
  if (draft.normalized !== normalized) setDraft({ normalized, text: normalized });
  return (
    <Input
      label={label}
      value={draft.text}
      disabled={disabled}
      onChange={(event) => {
        const text = event.target.value;
        const nextCodes = text.trim()
          ? text
              .trim()
              .split(/[,，\s]+/)
              .filter(Boolean)
              .map(Number)
          : [];
        setDraft({ normalized: nextCodes.join(', '), text });
        onChange(nextCodes);
      }}
    />
  );
}

export function CredentialErrorPolicyInput({
  value,
  onChange,
  disabled = false,
}: {
  value?: CredentialErrorPolicy | null;
  onChange: (value: CredentialErrorPolicy | null) => void;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  const cooldownCodes = value?.['cooldown-status-codes'] ?? defaultCooldownCodes;
  const disableCodes = value?.['disable-status-codes'] ?? defaultDisableCodes;
  const cooldownEnabled =
    value?.['cooldown-enabled'] ?? (value != null && cooldownCodes.length > 0);
  const disableEnabled = value?.['disable-enabled'] ?? (value != null && disableCodes.length > 0);
  const setEnabled = (key: 'cooldown-enabled' | 'disable-enabled', enabled: boolean) =>
    onChange({
      ...value,
      'cooldown-enabled': cooldownEnabled,
      'disable-enabled': disableEnabled,
      [key]: enabled,
    });

  return (
    <fieldset disabled={disabled}>
      <legend>{t('credential_policy.title')}</legend>
      <div className="form-group">
        <ToggleSwitch
          checked={cooldownEnabled}
          onChange={(enabled) => setEnabled('cooldown-enabled', enabled)}
          label={t('credential_policy.cooldown_enabled')}
          disabled={disabled}
        />
        {cooldownEnabled && (
          <>
            <StatusCodesInput
              label={t('credential_policy.cooldown_codes')}
              codes={cooldownCodes}
              onChange={(codes) =>
                onChange({ ...value, 'cooldown-enabled': true, 'cooldown-status-codes': codes })
              }
              disabled={disabled}
            />
            <Input
              label={t('credential_policy.cooldown_seconds')}
              type="number"
              min={1}
              max={31536000}
              step={1}
              value={value?.['cooldown-seconds'] ?? 600}
              disabled={disabled}
              onChange={(event) =>
                onChange({ ...value, 'cooldown-seconds': Number(event.target.value) })
              }
            />
          </>
        )}
      </div>
      <div className="form-group">
        <ToggleSwitch
          checked={disableEnabled}
          onChange={(enabled) => setEnabled('disable-enabled', enabled)}
          label={t('credential_policy.disable_enabled')}
          disabled={disabled}
        />
        {disableEnabled && (
          <StatusCodesInput
            label={t('credential_policy.disable_codes')}
            codes={disableCodes}
            onChange={(codes) =>
              onChange({ ...value, 'disable-enabled': true, 'disable-status-codes': codes })
            }
            disabled={disabled}
          />
        )}
      </div>
      <div className="hint">
        {t(value == null ? 'credential_policy.legacy_hint' : 'credential_policy.hint')}
      </div>
      {!validErrorPolicy(value) && (
        <div className="error-box">{t('credential_policy.invalid')}</div>
      )}
      {value != null && (
        <Button
          type="button"
          size="sm"
          variant="ghost"
          disabled={disabled}
          onClick={() => onChange(null)}
        >
          {t('credential_policy.reset')}
        </Button>
      )}
    </fieldset>
  );
}

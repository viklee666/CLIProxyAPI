import { useState } from 'react';
import { useTranslation } from 'react-i18next';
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
  return (
    <fieldset disabled={disabled}>
      <legend>{t('credential_policy.title')}</legend>
      <ToggleSwitch
        checked={value != null}
        onChange={(enabled) => onChange(enabled ? {} : null)}
        label={t('credential_policy.enabled')}
        disabled={disabled}
      />
      <div className="hint">{t('credential_policy.legacy_hint')}</div>
      {value != null && (
        <>
          <StatusCodesInput
            label={t('credential_policy.cooldown_codes')}
            codes={value?.['cooldown-status-codes'] ?? defaultCooldownCodes}
            onChange={(codes) => onChange({ ...value, 'cooldown-status-codes': codes })}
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
          <StatusCodesInput
            label={t('credential_policy.disable_codes')}
            codes={value?.['disable-status-codes'] ?? defaultDisableCodes}
            onChange={(codes) => onChange({ ...value, 'disable-status-codes': codes })}
            disabled={disabled}
          />
          <div className="hint">{t('credential_policy.hint')}</div>
          {!validErrorPolicy(value) && (
            <div className="error-box">{t('credential_policy.invalid')}</div>
          )}
        </>
      )}
    </fieldset>
  );
}

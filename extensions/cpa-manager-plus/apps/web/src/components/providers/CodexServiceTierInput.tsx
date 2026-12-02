import { useTranslation } from 'react-i18next';
import { ToggleSwitch } from '@/components/ui/ToggleSwitch';

export function CodexServiceTierInput({
  fast,
  ultrafast,
  onFastChange,
  onUltrafastChange,
  disabled = false,
}: {
  fast?: boolean;
  ultrafast?: boolean;
  onFastChange: (value: boolean) => void;
  onUltrafastChange: (value: boolean) => void;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <fieldset disabled={disabled}>
      <legend>{t('credential_policy.codex_tier')}</legend>
      <ToggleSwitch
        checked={Boolean(fast)}
        onChange={onFastChange}
        disabled={disabled}
        label={t('credential_policy.force_fast')}
      />
      <ToggleSwitch
        checked={Boolean(ultrafast)}
        onChange={onUltrafastChange}
        disabled={disabled}
        label={t('credential_policy.force_ultrafast')}
      />
      <div className="hint">{t('credential_policy.tier_hint')}</div>
    </fieldset>
  );
}

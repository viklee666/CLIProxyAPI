import { useTranslation } from 'react-i18next';
import { ToggleSwitch } from '@/components/ui/ToggleSwitch';

interface Props {
  checked?: boolean;
  onChange: (enabled: boolean) => void;
  disabled: boolean;
}

export function CodexHistoryRecoveryToggle({ checked, onChange, disabled }: Props) {
  const { t } = useTranslation();
  return (
    <div className="form-group">
      <ToggleSwitch
        label={t('ai_providers.codex_history_recovery_label')}
        checked={Boolean(checked)}
        onChange={onChange}
        disabled={disabled}
      />
      <div className="hint">{t('ai_providers.codex_history_recovery_hint')}</div>
    </div>
  );
}

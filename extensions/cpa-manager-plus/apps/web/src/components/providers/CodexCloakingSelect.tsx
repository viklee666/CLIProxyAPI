import { useTranslation } from 'react-i18next';
import { Select } from '@/components/ui/Select';

export function CodexCloakingSelect({
  value,
  onChange,
  disabled,
}: {
  value?: boolean;
  onChange: (value: boolean | undefined) => void;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <div className="form-group">
      <label>{t('codex_cloaking.label')}</label>
      <Select
        value={value === undefined ? 'inherit' : String(value)}
        options={[
          { value: 'inherit', label: t('codex_cloaking.inherit') },
          { value: 'true', label: t('codex_cloaking.enabled') },
          { value: 'false', label: t('codex_cloaking.disabled') },
        ]}
        onChange={(next) => onChange(next === 'inherit' ? undefined : next === 'true')}
        disabled={disabled}
        ariaLabel={t('codex_cloaking.label')}
      />
      <div className="hint">{t('codex_cloaking.hint')}</div>
    </div>
  );
}

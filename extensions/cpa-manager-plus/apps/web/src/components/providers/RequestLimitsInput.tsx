import { useTranslation } from 'react-i18next';
import { Input } from '@/components/ui/Input';
import { RequestScopedErrorsEditor } from '@/features/aiProviders/RequestScopedErrorsEditor';
import {
  formatRequestScopedErrors,
  parseRequestScopedErrors,
} from '@/features/aiProviders/requestScopedErrors';

import type { RequestLimits } from '@/types';
import styles from './ProviderEditor.module.scss';
import { TurnGuardInput } from './TurnGuardInput';
import { CredentialErrorPolicyInput } from './CredentialErrorPolicyInput';

export function RequestLimitsInput({
  value,
  onChange,
  disabled = false,
  showErrorRules = true,
  showStreamRetry = false,
  showTurnGuard = true,
}: {
  value: RequestLimits;
  onChange: (limits: RequestLimits) => void;
  disabled?: boolean;
  showErrorRules?: boolean;
  showStreamRetry?: boolean;
  showTurnGuard?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <div className={styles.limits}>
      <div className={styles.limitsFields}>
        {(['concurrencyLimit', 'rpmLimit'] as const).map((key) => (
          <Input
            key={key}
            label={t(`request_limits.${key}`)}
            hint={t('request_limits.hint')}
            type="number"
            min={0}
            step={1}
            value={Number.isNaN(value[key]) ? '' : (value[key] ?? 0)}
            onChange={(event) =>
              onChange({
                [key]: event.target.value === '' ? 0 : Number(event.target.value),
              })
            }
            disabled={disabled}
            error={
              Number.isSafeInteger(value[key] ?? 0) && (value[key] ?? 0) >= 0
                ? undefined
                : t('request_limits.invalid')
            }
          />
        ))}
      </div>
      {showTurnGuard && (
        <TurnGuardInput
          value={value.turnGuard}
          onChange={(turnGuard) => onChange({ turnGuard })}
          disabled={disabled}
        />
      )}
      {showErrorRules && (
        <RequestScopedErrorsEditor
          showStreamRetry={showStreamRetry}
          value={formatRequestScopedErrors(value.requestScopedErrors)}
          onChange={(text) => {
            const parsed = parseRequestScopedErrors(text, false);
            if (parsed.rules) onChange({ requestScopedErrors: parsed.rules });
          }}
          disabled={disabled}
        />
      )}
      <CredentialErrorPolicyInput
        value={value.errorPolicy}
        onChange={(errorPolicy) => onChange({ errorPolicy })}
        disabled={disabled}
      />
    </div>
  );
}

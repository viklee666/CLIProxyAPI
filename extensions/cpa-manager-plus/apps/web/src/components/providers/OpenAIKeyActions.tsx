import { useId, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { IconChevronDown } from '@/components/ui/icons';
import type { CredentialErrorPolicy } from '@/types/provider';
import { CredentialErrorPolicyInput } from './CredentialErrorPolicyInput';
import { validErrorPolicy } from './credentialErrorPolicy';
import styles from '@/features/aiProviders/AiProvidersPage.module.scss';

type Props = {
  value?: CredentialErrorPolicy | null;
  onChange: (policy: CredentialErrorPolicy | null) => void;
  disabled: boolean;
  children: ReactNode;
};

export function OpenAIKeyActions({ value, onChange, disabled, children }: Props) {
  const { t } = useTranslation();
  const id = useId();
  const invalid = !validErrorPolicy(value);
  const [expanded, setExpanded] = useState(invalid);
  return (
    <>
      <div className={styles.keyTableColAction}>
        <button
          type="button"
          className={styles.keyPolicyButton}
          data-configured={value != null}
          aria-invalid={invalid}
          aria-expanded={expanded}
          aria-controls={id}
          onClick={() => setExpanded(!expanded)}
        >
          {t('ai_providers.editor.key_policy')}
          <IconChevronDown size={14} aria-hidden />
        </button>
        {children}
      </div>
      <div id={id} hidden={!expanded} className={styles.keyPolicy}>
        {expanded && (
          <>
            <div className="hint">{t('credential_policy.key_hint')}</div>
            <CredentialErrorPolicyInput value={value} onChange={onChange} disabled={disabled} />
          </>
        )}
      </div>
    </>
  );
}

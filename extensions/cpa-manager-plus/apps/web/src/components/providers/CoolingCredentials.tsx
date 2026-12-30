import { useTranslation } from 'react-i18next';
import { credentialCooldownApi } from '@/services/api/credentialCooldown';
import { CredentialUnfreezeButton } from './CredentialUnfreezeButton';
import type { useCoolingCredentials } from './useCoolingCredentials';
import styles from './CoolingCredentials.module.scss';

export type ProviderCooling = ReturnType<typeof useCoolingCredentials>;

type Credential = { authIndex?: string };

export function CoolingCredentials({
  provider,
  cooling,
  disabled,
}: {
  provider: Credential & { apiKeyEntries?: Credential[] };
  cooling?: ProviderCooling;
  disabled: boolean;
}) {
  const { t } = useTranslation();
  if (!cooling?.untilByIndex.size) return null;
  const credentials = provider.apiKeyEntries?.length ? provider.apiKeyEntries : [provider];
  return credentials.map(({ authIndex }, index) => {
    if (!authIndex) return null;
    const until = cooling.untilByIndex.get(authIndex);
    if (!until) return null;
    return (
      <div
        key={authIndex}
        className={styles.cooling}
        title={t('credential_policy.unfreeze_hint')}
        onClick={(event) => event.stopPropagation()}
      >
        <span>
          {credentials.length > 1 && `#${index + 1} · `}
          {t('credential_policy.cooling_until', { time: new Date(until).toLocaleString() })}
        </span>
        <CredentialUnfreezeButton
          disabled={disabled}
          onUnfreeze={() => credentialCooldownApi.unfreeze(authIndex)}
          onComplete={cooling.refresh}
        />
      </div>
    );
  });
}

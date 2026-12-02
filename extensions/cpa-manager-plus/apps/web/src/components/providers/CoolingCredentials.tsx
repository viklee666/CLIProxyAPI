import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Card } from '@/components/ui/Card';
import { CredentialUnfreezeButton } from './CredentialUnfreezeButton';
import {
  activeCooldownUntil,
  credentialCooldownApi,
  type CoolingCredential,
} from '@/services/api/credentialCooldown';

export function CoolingCredentials({
  disabled,
  refreshVersion,
}: {
  disabled: boolean;
  refreshVersion: number;
}) {
  const { t } = useTranslation();
  const [items, setItems] = useState<CoolingCredential[]>([]);
  const [error, setError] = useState('');
  const [reloadVersion, setReloadVersion] = useState(0);
  useEffect(() => {
    if (disabled) return;
    let active = true;
    void credentialCooldownApi
      .list()
      .then((response) => {
        if (!active) return;
        setItems(response.items);
        setError('');
      })
      .catch((err: unknown) => {
        if (active) setError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      active = false;
    };
  }, [disabled, refreshVersion, reloadVersion]);
  if (!items.length && !error) return null;
  return (
    <Card title={t('credential_policy.cooling_title')}>
      <div className="hint">{t('credential_policy.unfreeze_hint')}</div>
      {error && <div role="alert">{error}</div>}
      {items.map((item) => {
        const until = activeCooldownUntil(item.cooldowns);
        if (!until) return null;
        return (
          <div key={item.auth_index}>
            <span>
              {item.name || item.auth_index} · {item.provider} ·{' '}
              {t('credential_policy.cooling_until', { time: new Date(until).toLocaleString() })}
            </span>{' '}
            <CredentialUnfreezeButton
              disabled={disabled}
              onUnfreeze={() => credentialCooldownApi.unfreeze(item.auth_index)}
              onComplete={() => setReloadVersion((value) => value + 1)}
            />
          </div>
        );
      })}
    </Card>
  );
}

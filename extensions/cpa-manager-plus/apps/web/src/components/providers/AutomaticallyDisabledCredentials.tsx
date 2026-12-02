import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Card } from '@/components/ui/Card';
import { Button } from '@/components/ui/Button';
import { apiClient } from '@/services/api/client';

type DisabledCredential = {
  id: string;
  auth_index: string;
  name: string;
  provider: string;
  reason: string;
};

export function AutomaticallyDisabledCredentials({
  disabled,
  refreshVersion,
}: {
  disabled: boolean;
  refreshVersion: number;
}) {
  const { t } = useTranslation();
  const [items, setItems] = useState<DisabledCredential[]>([]);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const load = useCallback(async () => {
    if (disabled) return;
    try {
      const response = await apiClient.get<{ items: DisabledCredential[] }>(
        '/credential-error-policy/disabled'
      );
      setItems(response.items);
      setError('');
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }, [disabled]);
  useEffect(() => {
    void load();
  }, [load, refreshVersion]);
  if (!items.length && !error) return null;
  return (
    <Card title={t('credential_policy.disabled_title')}>
      {error && <div className="error-box">{error}</div>}
      {items.map((item) => (
        <div key={item.id}>
          <span>
            {item.name || item.auth_index} · {item.provider} · {item.reason}
          </span>{' '}
          <Button
            disabled={disabled || busy}
            onClick={async () => {
              setBusy(true);
              try {
                await apiClient.patch('/credential-error-policy/reenable', { id: item.id });
                await load();
              } catch (err) {
                setError(err instanceof Error ? err.message : String(err));
              } finally {
                setBusy(false);
              }
            }}
          >
            {t('credential_policy.reenable')}
          </Button>
        </div>
      ))}
    </Card>
  );
}

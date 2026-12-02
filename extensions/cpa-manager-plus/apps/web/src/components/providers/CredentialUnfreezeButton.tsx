import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/Button';

export function CredentialUnfreezeButton({
  onUnfreeze,
  onComplete,
  disabled = false,
}: {
  onUnfreeze: () => Promise<unknown>;
  onComplete?: () => void | Promise<void>;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  return (
    <span>
      <Button
        size="xs"
        variant="secondary"
        disabled={disabled || busy}
        loading={busy}
        onClick={async () => {
          setBusy(true);
          setError('');
          try {
            await onUnfreeze();
            await onComplete?.();
          } catch (err) {
            setError(err instanceof Error ? err.message : String(err));
          } finally {
            setBusy(false);
          }
        }}
      >
        {t('credential_policy.unfreeze')}
      </Button>
      {error && <span role="alert"> {error}</span>}
    </span>
  );
}

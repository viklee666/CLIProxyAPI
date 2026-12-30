import { useEffect, useState } from 'react';
import { activeCooldownUntil, credentialCooldownApi } from '@/services/api/credentialCooldown';

export function useCoolingCredentials(disabled: boolean, refreshVersion: number) {
  const [untilByIndex, setUntilByIndex] = useState(new Map<string, string>());
  const [error, setError] = useState('');
  const [reloadVersion, setReloadVersion] = useState(0);
  useEffect(() => {
    if (disabled) return;
    let active = true;
    void credentialCooldownApi
      .list()
      .then(({ items }) => {
        if (!active) return;
        const next = new Map<string, string>();
        for (const item of items) {
          const until = activeCooldownUntil(item.cooldowns);
          if (item.auth_index && until) next.set(item.auth_index, until);
        }
        setUntilByIndex(next);
        setError('');
      })
      .catch((err: unknown) => {
        if (active) setError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      active = false;
    };
  }, [disabled, refreshVersion, reloadVersion]);

  // Expire badges between page refreshes without creating a timer for each row.
  useEffect(() => {
    if (!untilByIndex.size) return;
    let earliest = Infinity;
    for (const until of untilByIndex.values()) earliest = Math.min(earliest, Date.parse(until));
    const timer = setTimeout(
      () => {
        const now = Date.now();
        setUntilByIndex(
          (current) => new Map([...current].filter(([, until]) => Date.parse(until) > now))
        );
      },
      Math.min(earliest - Date.now(), 2147483647)
    );
    return () => clearTimeout(timer);
  }, [untilByIndex]);

  return { untilByIndex, error, refresh: () => setReloadVersion((value) => value + 1) };
}

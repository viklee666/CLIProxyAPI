import type { CredentialErrorPolicy } from '@/types/provider';

export const defaultCooldownCodes = [
  401, 404, 408, 429, 500, 502, 504, 520, 521, 522, 523, 524, 525, 526,
];
export const defaultDisableCodes = [503, 403, 402];
export const validErrorPolicy = (policy?: CredentialErrorPolicy | null) => {
  const seconds = policy?.['cooldown-seconds'] ?? 600;
  return (
    Number.isSafeInteger(seconds) &&
    seconds >= 0 &&
    seconds <= 31536000 &&
    [policy?.['cooldown-enabled'], policy?.['disable-enabled']].every(
      (enabled) => enabled == null || typeof enabled === 'boolean'
    ) &&
    [policy?.['cooldown-status-codes'], policy?.['disable-status-codes']].every(
      (codes) =>
        codes == null ||
        codes.every((code) => Number.isSafeInteger(code) && code >= 400 && code <= 599)
    )
  );
};

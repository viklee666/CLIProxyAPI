import type { TurnGuard } from '@/types/provider';

export const numericFields = [
  'max-turns',
  'keep-recent-turns',
  'token-budget',
  'fold-step',
  'max-digest-chars',
] as const;

export const validTurnGuard = (value?: TurnGuard | null) => {
  if (!value) return true;
  if (
    !numericFields.every((key) => Number.isSafeInteger(value[key] ?? 0) && (value[key] ?? 0) >= 0)
  )
    return false;
  if (!value.enabled) return true;
  const turns = value['max-turns'] ?? 0;
  const keep = value['keep-recent-turns'] ?? 1;
  const chars = value['max-digest-chars'] ?? 18000;
  return (
    (turns > 0 || (value['token-budget'] ?? 0) > 0) &&
    keep >= 1 &&
    (turns === 0 || turns > keep) &&
    chars >= 128
  );
};

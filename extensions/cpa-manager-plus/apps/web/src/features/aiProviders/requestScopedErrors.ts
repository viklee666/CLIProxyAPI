import type { RequestScopedErrorRule } from '@/types';
export type { RequestScopedErrorRule } from '@/types';

export type ParsedRequestScopedErrors =
  | { rules: RequestScopedErrorRule[]; error: '' }
  | { rules: null; error: string };

export const formatRequestScopedErrors = (rules?: RequestScopedErrorRule[]) =>
  JSON.stringify(rules ?? [], null, 2);

export const parseRequestScopedErrors = (
  text: string,
  validateValues = true
): ParsedRequestScopedErrors => {
  let value: unknown;
  try {
    value = JSON.parse(text || '[]');
  } catch {
    return { rules: null, error: 'invalid_json' };
  }
  if (!Array.isArray(value)) return { rules: null, error: 'expected_array' };

  const rules: RequestScopedErrorRule[] = [];
  for (const item of value) {
    if (item === null || typeof item !== 'object' || Array.isArray(item)) {
      return { rules: null, error: 'expected_rule' };
    }
    const record = item as Record<string, unknown>;
    const status = record.status;
    if (
      (validateValues && status === undefined) ||
      (status !== undefined &&
        (typeof status !== 'number' ||
          !Number.isInteger(status) ||
          (validateValues && (status < 100 || status > 599))))
    ) {
      return { rules: null, error: 'invalid_status' };
    }
    const match = record.match;
    const matchRegexr = record['match-regexr'] ?? record.matchRegexr ?? record.match_regexr;
    if (
      (match !== undefined &&
        (!Array.isArray(match) || match.some((entry) => typeof entry !== 'string'))) ||
      (matchRegexr !== undefined &&
        (!Array.isArray(matchRegexr) || matchRegexr.some((entry) => typeof entry !== 'string')))
    ) {
      return { rules: null, error: 'invalid_match' };
    }
    if (
      validateValues &&
      ![
        ...((match as string[] | undefined) ?? []),
        ...((matchRegexr as string[] | undefined) ?? []),
      ].some((entry) => entry.trim())
    ) {
      return { rules: null, error: 'empty_match' };
    }
    const action = record.action;
    if (
      (validateValues && action === undefined) ||
      (action !== undefined &&
        (typeof action !== 'string' ||
          !['stop', 'stop-and-cooldown', 'continue', 'continue-and-cooldown'].includes(action)))
    ) {
      return { rules: null, error: 'invalid_action' };
    }
    const retryCount = record['retry-count'] ?? record.retryCount;
    const retryIntervalSeconds = record['retry-interval-seconds'] ?? record.retryIntervalSeconds;
    if (validateValues && [retryCount, retryIntervalSeconds].some((value) =>
      value !== undefined && (typeof value !== 'number' || !Number.isSafeInteger(value) || value < 0)
    )) {
      return { rules: null, error: 'invalid_retry' };
    }
    rules.push({
      ...(retryCount === undefined ? {} : { retryCount: retryCount as number }),
      ...(retryIntervalSeconds === undefined ? {} : { retryIntervalSeconds: retryIntervalSeconds as number }),
      ...(status === undefined ? {} : { status: status as number }),
      ...(match === undefined ? {} : { match: match as string[] }),
      ...(matchRegexr === undefined ? {} : { matchRegexr: matchRegexr as string[] }),
      ...(action === undefined ? {} : { action }),
    });
  }
  return { rules, error: '' };
};

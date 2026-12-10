import { describe, expect, it } from 'vitest';
import { validRequestLimits } from '@/components/providers/requestLimits';
import { formatRequestScopedErrors, parseRequestScopedErrors } from './requestScopedErrors';

describe('request-scoped error rule validation', () => {
  it.each([
    {},
    { match: [], matchRegexr: [] },
    { match: ['', '  '], matchRegexr: [''] },
  ])('accepts a status-only retry rule with body filters %j', (filters) => {
    const rule = { status: 401, action: 'stop', retryCount: 5, retryIntervalSeconds: 1, ...filters };
    expect(parseRequestScopedErrors(formatRequestScopedErrors([rule]))).toEqual({ rules: [rule], error: '' });
    expect(validRequestLimits({ requestScopedErrors: [rule] })).toBe(true);
  });

  it('accepts status-only rules using API field names', () => {
    expect(parseRequestScopedErrors(JSON.stringify([
      { status: 401, action: 'stop', 'retry-count': 5, 'retry-interval-seconds': 1 },
    ]))).toEqual({
      rules: [{ status: 401, action: 'stop', retryCount: 5, retryIntervalSeconds: 1 }],
      error: '',
    });
  });

  it.each([
    [{ status: 99, action: 'stop' }, 'invalid_status'],
    [{ status: 401, action: 'unknown' }, 'invalid_action'],
    [{ status: 401, action: 'stop', match: 'expired' }, 'invalid_match'],
    [{ status: 401, action: 'stop', 'match-regexr': [123] }, 'invalid_match'],
    [{ status: 401, action: 'stop', retryCount: -1 }, 'invalid_retry'],
  ])('rejects invalid rules %j', (rule, error) => {
    expect(parseRequestScopedErrors(JSON.stringify([rule]))).toEqual({ rules: null, error });
  });
});

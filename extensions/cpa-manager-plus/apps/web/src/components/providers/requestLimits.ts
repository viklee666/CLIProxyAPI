import type { RequestLimits } from '@/types';
import { validTurnGuard } from './turnGuard';
import { validErrorPolicy } from './credentialErrorPolicy';
import { formatRequestScopedErrors, parseRequestScopedErrors } from '@/features/aiProviders/requestScopedErrors';

export const requestLimits = (value: RequestLimits) => ({
  ...(value.requestScopedErrors === undefined ? {} : { requestScopedErrors: value.requestScopedErrors }),
  ...(value.turnGuard === undefined ? {} : { turnGuard: value.turnGuard }),
  ...(value.errorPolicy === undefined ? {} : { errorPolicy: value.errorPolicy }),
  ...(value.forceFast === undefined ? {} : { forceFast: value.forceFast }),
  ...(value.forceUltrafast === undefined ? {} : { forceUltrafast: value.forceUltrafast }),
  concurrencyLimit: value.concurrencyLimit ?? 0,
  rpmLimit: value.rpmLimit ?? 0,
});

export const validRequestLimits = (value: RequestLimits) =>
  !parseRequestScopedErrors(formatRequestScopedErrors(value.requestScopedErrors)).error &&
  validTurnGuard(value.turnGuard) &&
  validErrorPolicy(value.errorPolicy) &&
  [value.concurrencyLimit ?? 0, value.rpmLimit ?? 0].every((limit) => Number.isSafeInteger(limit) && limit >= 0);

export const requestLimitsChanged = (left: RequestLimits, right: RequestLimits) =>
  formatRequestScopedErrors(left.requestScopedErrors) !== formatRequestScopedErrors(right.requestScopedErrors) ||
  JSON.stringify(left.turnGuard) !== JSON.stringify(right.turnGuard) ||
  JSON.stringify(left.errorPolicy) !== JSON.stringify(right.errorPolicy) ||
  Boolean(left.forceFast) !== Boolean(right.forceFast) ||
  Boolean(left.forceUltrafast) !== Boolean(right.forceUltrafast) ||
  (left.concurrencyLimit ?? 0) !== (right.concurrencyLimit ?? 0) ||
  (left.rpmLimit ?? 0) !== (right.rpmLimit ?? 0);

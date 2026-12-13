import type { CredentialErrorPolicy } from '@/types/provider';
import { useState } from 'react';
import { validRequestLimits } from '@/components/providers/requestLimits';
import { useTranslation } from 'react-i18next';
import { authFilesApi, type AuthFileFieldsPatch } from '@/services/api';
import type { AuthFileItem } from '@/types';
import { useNotificationStore } from '@/stores';
import {
  applyAuthFileWebsockets,
  normalizeProviderKey,
  parsePriorityValue,
  readAuthFileWebsockets,
  supportsAuthFileWebsockets,
  supportsAuthFileUsingApi,
} from '@/features/authFiles/constants';

type AuthFileHeaders = Record<string, string>;
type AuthFileHeadersErrorKey =
  | 'auth_files.headers_invalid_json'
  | 'auth_files.headers_invalid_object'
  | 'auth_files.headers_invalid_value';
type AuthFileContentErrorKey =
  | 'auth_files.prefix_proxy_invalid_json'
  | 'auth_files.prefix_proxy_html_challenge';

export type PrefixProxyEditorField =
  | 'prefix'
  | 'proxyUrl'
  | 'priority'
  | 'concurrencyLimit'
  | 'rpmLimit'
  | 'errorPolicy'
  | 'forceFast'
  | 'forceUltrafast'
  | 'codexCloaking'
  | 'websockets'
  | 'usingApi'
  | 'note'
  | 'headersText'
  | 'modelAliases'
  | 'excludedModels';

export type PrefixProxyEditorFieldValue = string | boolean | CredentialErrorPolicy | null;

export type PrefixProxyEditorState = {
  fileName: string;
  fileInfoText: string;
  loading: boolean;
  saving: boolean;
  error: string | null;
  originalText: string;
  rawText: string;
  invalidContentPreview: string;
  json: Record<string, unknown> | null;
  providerKey: string;
  prefix: string;
  proxyUrl: string;
  priority: string;
  concurrencyLimit?: string;
  rpmLimit?: string;
  errorPolicy?: CredentialErrorPolicy | null;
  errorPolicyTouched?: boolean;
  forceFast?: boolean;
  forceUltrafast?: boolean;
  codexCloaking?: boolean;
  codexCloakingTouched?: boolean;
  websockets: boolean;
  websocketsTouched: boolean;
  usingApi: boolean;
  usingApiTouched: boolean;
  note: string;
  noteTouched: boolean;
  headersText: string;
  headersTouched: boolean;
  headersError: string | null;
  modelAliasesText: string;
  excludedModelsText: string;
};

export type UseAuthFilesPrefixProxyEditorOptions = {
  disableControls: boolean;
  loadFiles: () => Promise<void>;
};

export type UseAuthFilesPrefixProxyEditorResult = {
  prefixProxyEditor: PrefixProxyEditorState | null;
  prefixProxyUpdatedText: string;
  prefixProxyDirty: boolean;
  openPrefixProxyEditor: (file: AuthFileItem) => Promise<void>;
  closePrefixProxyEditor: () => void;
  handlePrefixProxyChange: (
    field: PrefixProxyEditorField,
    value: PrefixProxyEditorFieldValue
  ) => void;
  handlePrefixProxySave: () => Promise<void>;
};

const isRecordObject = (value: unknown): value is Record<string, unknown> =>
  Boolean(value) && typeof value === 'object' && !Array.isArray(value);

const validateHeadersValue = (value: unknown): AuthFileHeadersErrorKey | null => {
  if (!isRecordObject(value)) {
    return 'auth_files.headers_invalid_object';
  }
  return Object.values(value).every((item) => typeof item === 'string')
    ? null
    : 'auth_files.headers_invalid_value';
};

const parseHeadersText = (
  text: string
): { value: AuthFileHeaders | null; errorKey: AuthFileHeadersErrorKey | null } => {
  const trimmed = text.trim();
  if (!trimmed) {
    return { value: null, errorKey: null };
  }

  let parsed: unknown;
  try {
    parsed = JSON.parse(text) as unknown;
  } catch {
    return { value: null, errorKey: 'auth_files.headers_invalid_json' };
  }

  const errorKey = validateHeadersValue(parsed);
  if (errorKey) {
    return { value: null, errorKey };
  }

  return { value: parsed as AuthFileHeaders, errorKey: null };
};

const normalizeTextField = (value: unknown): string =>
  typeof value === 'string' ? value.trim() : '';

const INVALID_CONTENT_PREVIEW_LIMIT = 1000;

const buildInvalidContentPreview = (text: string): string => {
  const trimmed = text.trim();
  if (!trimmed) return '';
  if (trimmed.length <= INVALID_CONTENT_PREVIEW_LIMIT) return trimmed;
  return `${trimmed.slice(0, INVALID_CONTENT_PREVIEW_LIMIT)}\n...`;
};

const getAuthFileContentErrorKey = (text: string): AuthFileContentErrorKey => {
  const head = text.trimStart().slice(0, 4096).toLowerCase();
  const looksLikeHtml =
    head.startsWith('<!doctype html') ||
    head.startsWith('<html') ||
    head.includes('<head') ||
    head.includes('<body');
  const looksLikeChallenge =
    head.includes('cf_chl') ||
    head.includes('__cf_chl_tk') ||
    head.includes('challenge-platform') ||
    head.includes('cloudflare');

  return looksLikeHtml || looksLikeChallenge
    ? 'auth_files.prefix_proxy_html_challenge'
    : 'auth_files.prefix_proxy_invalid_json';
};

const buildInvalidAuthFileContentState = (
  text: string,
  resolveError: (key: AuthFileContentErrorKey) => string
): Pick<
  PrefixProxyEditorState,
  'loading' | 'error' | 'rawText' | 'originalText' | 'invalidContentPreview'
> => ({
  loading: false,
  error: resolveError(getAuthFileContentErrorKey(text)),
  rawText: text,
  originalText: text,
  invalidContentPreview: buildInvalidContentPreview(text),
});

const hasKeys = (value: Record<string, unknown> | AuthFileFieldsPatch | null): boolean =>
  Boolean(value && Object.keys(value).length > 0);

const normalizeHeaders = (value: unknown): AuthFileHeaders => {
  if (!isRecordObject(value)) return {};

  return Object.entries(value).reduce<AuthFileHeaders>((result, [key, rawValue]) => {
    if (typeof rawValue !== 'string') return result;
    const name = key.trim();
    const headerValue = rawValue.trim();
    if (!name || !headerValue) return result;
    result[name] = headerValue;
    return result;
  }, {});
};

const buildHeadersPatch = (
  originalHeaders: AuthFileHeaders,
  nextHeaders: AuthFileHeaders
): AuthFileHeaders | undefined => {
  const patch: AuthFileHeaders = {};
  const nextNames = new Set(Object.keys(nextHeaders));

  Object.entries(nextHeaders).forEach(([name, value]) => {
    if (originalHeaders[name] !== value) {
      patch[name] = value;
    }
  });

  Object.keys(originalHeaders).forEach((name) => {
    if (!nextNames.has(name)) {
      patch[name] = '';
    }
  });

  return Object.keys(patch).length > 0 ? patch : undefined;
};

const applyHeadersPatch = (
  value: Record<string, unknown>,
  headersPatch: AuthFileHeaders | undefined
) => {
  if (!headersPatch) return;

  const nextHeaders = normalizeHeaders(value.headers);
  Object.entries(headersPatch).forEach(([name, rawValue]) => {
    const headerName = name.trim();
    if (!headerName) return;
    const headerValue = rawValue.trim();
    if (!headerValue) {
      delete nextHeaders[headerName];
      return;
    }
    nextHeaders[headerName] = headerValue;
  });

  if (Object.keys(nextHeaders).length > 0) {
    value.headers = nextHeaders;
  } else {
    delete value.headers;
  }
};

const buildAuthFileFieldsPatch = (
  editor: PrefixProxyEditorState,
  resolveHeadersError: (key: AuthFileHeadersErrorKey) => string
): AuthFileFieldsPatch => {
  const original = editor.json ?? {};
  const patch: AuthFileFieldsPatch = {};
  if (editor.modelAliasesText !== JSON.stringify(original.model_aliases ?? [], null, 2)) {
    const aliases = JSON.parse(editor.modelAliasesText);
    if (!Array.isArray(aliases)) throw new Error('Model aliases must be a JSON array');
    patch.model_aliases = aliases;
  }
  const originalExcluded = Array.isArray(original.excluded_models) ? original.excluded_models.join('\n') : '';
  if (editor.excludedModelsText !== originalExcluded) {
    patch.excluded_models = editor.excludedModelsText.split(/[\n,]+/).map((value) => value.trim()).filter(Boolean);
  }

  const originalPrefix = normalizeTextField(original.prefix);
  const nextPrefix = editor.prefix.trim();
  if (nextPrefix !== originalPrefix) {
    patch.prefix = nextPrefix;
  }

  const originalProxyURL = normalizeTextField(original.proxy_url);
  const nextProxyURL = editor.proxyUrl.trim();
  if (nextProxyURL !== originalProxyURL) {
    patch.proxy_url = nextProxyURL;
  }

  const originalPriority = parsePriorityValue(original.priority);
  const priorityText = editor.priority.trim();
  const nextPriority = parsePriorityValue(priorityText);
  if (!priorityText) {
    if (originalPriority !== undefined && originalPriority !== 0) {
      patch.priority = 0;
    }
  } else if (nextPriority !== undefined) {
    if (nextPriority === 0) {
      if (originalPriority !== undefined && originalPriority !== 0) {
        patch.priority = 0;
      }
    } else if (nextPriority !== originalPriority) {
      patch.priority = nextPriority;
    }
  }

  for (const [field, key] of [['concurrencyLimit', 'concurrency_limit'], ['rpmLimit', 'rpm_limit']] as const) {
    const nextLimit = Number(editor[field] || 0);
    const originalLimit = Number(original[key] ?? original[key.replace('_', '-')] ?? 0);
    if (nextLimit !== originalLimit) patch[key] = nextLimit;
  }

  if (editor.noteTouched) {
    const originalNote = normalizeTextField(original.note);
    const nextNote = editor.note.trim();
    if (nextNote !== originalNote) {
      patch.note = nextNote;
    }
  }

  if (editor.headersTouched) {
    const { value: parsedHeaders, errorKey } = parseHeadersText(editor.headersText);
    if (errorKey) {
      throw new Error(resolveHeadersError(errorKey));
    }
    const headersPatch = buildHeadersPatch(
      normalizeHeaders(original.headers),
      normalizeHeaders(parsedHeaders ?? {})
    );
    if (headersPatch) {
      patch.headers = headersPatch;
    }
  }

  if (editor.errorPolicyTouched) patch.error_policy = editor.errorPolicy ?? null;
  if (editor.providerKey === 'codex') {
    if (Boolean(editor.forceFast) !== Boolean(original.force_fast ?? original['force-fast'])) patch.force_fast = Boolean(editor.forceFast);
    if (Boolean(editor.forceUltrafast) !== Boolean(original.force_ultrafast ?? original['force-ultrafast'])) patch.force_ultrafast = Boolean(editor.forceUltrafast);
  }

  if (editor.providerKey === 'codex' && editor.codexCloakingTouched) {
    const originalCloaking = original.codex_cloaking ?? original['codex-cloaking'];
    if (editor.codexCloaking !== originalCloaking) {
      patch.codex_cloaking = editor.codexCloaking ?? null;
    }
  }

  if (supportsAuthFileWebsockets(editor.providerKey) && editor.websocketsTouched) {
    const originalWebsockets = readAuthFileWebsockets(original);
    const nextWebsockets = Boolean(editor.websockets);
    if (nextWebsockets !== originalWebsockets) {
      patch.websockets = nextWebsockets;
    }
  }
  if (supportsAuthFileUsingApi(editor.providerKey) && editor.usingApiTouched) {
    const originalUsingApi = original.using_api === true;
    if (editor.usingApi !== originalUsingApi) patch.using_api = editor.usingApi;
  }

  return patch;
};

const validModelAliases = (value: string): boolean => {
  try { return Array.isArray(JSON.parse(value)); } catch { return false; }
};

const buildPrefixProxyUpdatedText = (
  editor: PrefixProxyEditorState | null,
  resolveHeadersError: (key: AuthFileHeadersErrorKey) => string
): string => {
  if (!editor?.json) return editor?.rawText ?? '';
  const patch = buildAuthFileFieldsPatch(editor, resolveHeadersError);
  let next: Record<string, unknown> = { ...editor.json };
  if (patch.prefix !== undefined) {
    if (patch.prefix) {
      next.prefix = patch.prefix;
    } else {
      delete next.prefix;
    }
  }
  if (patch.proxy_url !== undefined) {
    if (patch.proxy_url) {
      next.proxy_url = patch.proxy_url;
    } else {
      delete next.proxy_url;
    }
  }

  if (patch.priority !== undefined) {
    if (patch.priority === 0) {
      delete next.priority;
    } else {
      next.priority = patch.priority;
    }
  }

  if (patch.note !== undefined) {
    if (patch.note) {
      next.note = patch.note;
    } else if ('note' in next) {
      delete next.note;
    }
  }

  for (const key of ['concurrency_limit', 'rpm_limit'] as const) {
    if (patch[key] !== undefined) {
      next[key] = patch[key];
      delete next[key.replace('_', '-')];
    }
  }

  applyHeadersPatch(next, patch.headers);

  if (patch.websockets !== undefined) {
    next = applyAuthFileWebsockets(next, patch.websockets);
  }
  for (const key of ['error_policy', 'force_fast', 'force_ultrafast'] as const) {
    if (patch[key] !== undefined) {
      delete next[key.replace(/_/g, '-')];
      if (patch[key] === null) delete next[key];
      else next[key] = patch[key];
    }
  }
  if (patch.codex_cloaking !== undefined) {
    delete next['codex-cloaking'];
    if (patch.codex_cloaking === null) delete next.codex_cloaking;
    else next.codex_cloaking = patch.codex_cloaking;
  }
  if (patch.using_api !== undefined) next.using_api = patch.using_api;
  if (patch.model_aliases !== undefined) next.model_aliases = patch.model_aliases;
  if (patch.excluded_models !== undefined) next.excluded_models = patch.excluded_models;

  return JSON.stringify(next);
};

export function useAuthFilesPrefixProxyEditor(
  options: UseAuthFilesPrefixProxyEditorOptions
): UseAuthFilesPrefixProxyEditorResult {
  const { disableControls, loadFiles } = options;
  const { t } = useTranslation();
  const showNotification = useNotificationStore((state) => state.showNotification);

  const [prefixProxyEditor, setPrefixProxyEditor] = useState<PrefixProxyEditorState | null>(null);

  const hasBlockingValidationError = Boolean(
    (prefixProxyEditor?.headersTouched && prefixProxyEditor.headersError) ||
    (prefixProxyEditor && !validModelAliases(prefixProxyEditor.modelAliasesText)) ||
    (prefixProxyEditor && !validRequestLimits({ errorPolicy: prefixProxyEditor.errorPolicy, concurrencyLimit: Number(prefixProxyEditor.concurrencyLimit || 0), rpmLimit: Number(prefixProxyEditor.rpmLimit || 0) }))
  );
  const prefixProxyUpdatedText =
    prefixProxyEditor && !hasBlockingValidationError
      ? buildPrefixProxyUpdatedText(prefixProxyEditor, (key) => t(key))
      : '';

  const prefixProxyPatch =
    prefixProxyEditor?.json && !hasBlockingValidationError
      ? buildAuthFileFieldsPatch(prefixProxyEditor, (key) => t(key))
      : null;

  const prefixProxyDirty = hasKeys(prefixProxyPatch);

  const closePrefixProxyEditor = () => {
    setPrefixProxyEditor(null);
  };

  const openPrefixProxyEditor = async (file: AuthFileItem) => {
    const name = file.name;
    const fileProviderKey = normalizeProviderKey(String(file.type ?? file.provider ?? ''));

    if (disableControls) return;
    if (prefixProxyEditor?.fileName === name) {
      setPrefixProxyEditor(null);
      return;
    }

    setPrefixProxyEditor({
      fileName: name,
      fileInfoText: JSON.stringify(file, null, 2),
      loading: true,
      saving: false,
      error: null,
      originalText: '',
      rawText: '',
      invalidContentPreview: '',
      json: null,
      providerKey: fileProviderKey,
      prefix: '',
      proxyUrl: '',
      priority: '',
      concurrencyLimit: '0',
      rpmLimit: '0',
      websockets: false,
      websocketsTouched: false,
      usingApi: false,
      usingApiTouched: false,
      note: '',
      noteTouched: false,
      headersText: '',
      headersTouched: false,
      headersError: null,
      modelAliasesText: '[]',
      excludedModelsText: '',
    });

    try {
      const rawText = await authFilesApi.downloadText(name);
      const trimmed = rawText.trim();

      let parsed: unknown;
      try {
        parsed = JSON.parse(trimmed) as unknown;
      } catch {
        setPrefixProxyEditor((prev) => {
          if (!prev || prev.fileName !== name) return prev;
          return {
            ...prev,
            ...buildInvalidAuthFileContentState(rawText, (key) => t(key)),
          };
        });
        return;
      }

      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
        setPrefixProxyEditor((prev) => {
          if (!prev || prev.fileName !== name) return prev;
          return {
            ...prev,
            ...buildInvalidAuthFileContentState(rawText, (key) => t(key)),
          };
        });
        return;
      }

      const json = { ...(parsed as Record<string, unknown>) };
      const originalText = JSON.stringify(json);
      const prefix = typeof json.prefix === 'string' ? json.prefix : '';
      const proxyUrl = typeof json.proxy_url === 'string' ? json.proxy_url : '';
      const priority = parsePriorityValue(json.priority);
      const providerKey = normalizeProviderKey(
        String(json.type ?? json.provider ?? file.type ?? file.provider ?? '')
      );
      const websockets = supportsAuthFileWebsockets(providerKey)
        ? readAuthFileWebsockets(json)
        : false;
      const usingApi = supportsAuthFileUsingApi(providerKey) && json.using_api === true;
      const note = typeof json.note === 'string' ? json.note : '';
      const modelAliasesText = JSON.stringify(json.model_aliases ?? [], null, 2);
      const excludedModelsText = Array.isArray(json.excluded_models) ? json.excluded_models.join('\n') : '';
      const headers = json.headers;
      let headersText = '';
      let headersError: string | null = null;
      if (headers !== undefined) {
        headersText = JSON.stringify(headers, null, 2);
        const { errorKey } = parseHeadersText(headersText);
        headersError = errorKey ? t(errorKey) : null;
      }

      setPrefixProxyEditor((prev) => {
        if (!prev || prev.fileName !== name) return prev;
        return {
          ...prev,
          loading: false,
          originalText,
          rawText: originalText,
          invalidContentPreview: '',
          json,
          providerKey,
          prefix,
          proxyUrl,
          priority: priority !== undefined ? String(priority) : '',
          concurrencyLimit: String(json.concurrency_limit ?? json['concurrency-limit'] ?? 0),
          rpmLimit: String(json.rpm_limit ?? json['rpm-limit'] ?? 0),
          errorPolicy: (json.error_policy ?? json['error-policy'] ?? undefined) as CredentialErrorPolicy | undefined,
          errorPolicyTouched: false,
          forceFast: Boolean(json.force_fast ?? json['force-fast']),
          forceUltrafast: Boolean(json.force_ultrafast ?? json['force-ultrafast']),
          codexCloaking: typeof (json.codex_cloaking ?? json['codex-cloaking']) === 'boolean'
            ? (json.codex_cloaking ?? json['codex-cloaking']) as boolean : undefined,
          codexCloakingTouched: false,
          websockets,
          websocketsTouched: false,
          usingApi,
          usingApiTouched: false,
          note,
          modelAliasesText,
          excludedModelsText,
          noteTouched: false,
          headersText,
          headersTouched: false,
          headersError,
          error: null,
        };
      });
    } catch (err: unknown) {
      const errorMessage = err instanceof Error ? err.message : t('notification.download_failed');
      setPrefixProxyEditor((prev) => {
        if (!prev || prev.fileName !== name) return prev;
        return { ...prev, loading: false, error: errorMessage, rawText: '' };
      });
      showNotification(`${t('notification.download_failed')}: ${errorMessage}`, 'error');
    }
  };

  const handlePrefixProxyChange = (
    field: PrefixProxyEditorField,
    value: PrefixProxyEditorFieldValue
  ) => {
    setPrefixProxyEditor((prev) => {
      if (!prev) return prev;
      if (field === 'prefix') return { ...prev, prefix: String(value) };
      if (field === 'proxyUrl') return { ...prev, proxyUrl: String(value) };
      if (field === 'priority') return { ...prev, priority: String(value) };
      if (field === 'concurrencyLimit' || field === 'rpmLimit') return { ...prev, [field]: String(value) };
      if (field === 'errorPolicy') return { ...prev, errorPolicy: value as CredentialErrorPolicy | null, errorPolicyTouched: true };
      if (field === 'forceFast' || field === 'forceUltrafast') return { ...prev, [field]: Boolean(value) };
      if (field === 'codexCloaking') {
        return { ...prev, codexCloaking: value === 'inherit' ? undefined : value === true, codexCloakingTouched: true };
      }
      if (field === 'websockets') {
        return { ...prev, websockets: Boolean(value), websocketsTouched: true };
      }
      if (field === 'usingApi') {
        return { ...prev, usingApi: Boolean(value), usingApiTouched: true };
      }
      if (field === 'note') return { ...prev, note: String(value), noteTouched: true };
      if (field === 'modelAliases') return { ...prev, modelAliasesText: String(value) };
      if (field === 'excludedModels') return { ...prev, excludedModelsText: String(value) };
      if (field === 'headersText') {
        const headersText = String(value);
        const { errorKey } = parseHeadersText(headersText);
        return {
          ...prev,
          headersText,
          headersTouched: true,
          headersError: errorKey ? t(errorKey) : null,
        };
      }
      return prev;
    });
  };

  const handlePrefixProxySave = async () => {
    if (!prefixProxyEditor?.json) return;
    if (!prefixProxyDirty) return;

    const name = prefixProxyEditor.fileName;
    let payload: AuthFileFieldsPatch;
    try {
      payload = buildAuthFileFieldsPatch(prefixProxyEditor, (key) => t(key));
    } catch (err: unknown) {
      const errorMessage = err instanceof Error ? err.message : 'Invalid format';
      showNotification(errorMessage, 'error');
      return;
    }
    if (!hasKeys(payload)) return;

    setPrefixProxyEditor((prev) => {
      if (!prev || prev.fileName !== name) return prev;
      return { ...prev, saving: true };
    });

    try {
      await authFilesApi.patchFields(name, payload);
      showNotification(t('auth_files.prefix_proxy_saved_success', { name }), 'success');
      await loadFiles();
      setPrefixProxyEditor(null);
    } catch (err: unknown) {
      const errorMessage = err instanceof Error ? err.message : '';
      showNotification(`${t('notification.update_failed')}: ${errorMessage}`, 'error');
      setPrefixProxyEditor((prev) => {
        if (!prev || prev.fileName !== name) return prev;
        return { ...prev, saving: false };
      });
    }
  };

  return {
    prefixProxyEditor,
    prefixProxyUpdatedText,
    prefixProxyDirty,
    openPrefixProxyEditor,
    closePrefixProxyEditor,
    handlePrefixProxyChange,
    handlePrefixProxySave,
  };
}

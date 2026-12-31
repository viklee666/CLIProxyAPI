import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/Button';
import { Drawer } from '@/components/ui/Drawer';
import { Input } from '@/components/ui/Input';
import { Select } from '@/components/ui/Select';
import { HeaderInputList } from '@/components/ui/HeaderInputList';
import { ModelInputList } from '@/components/ui/ModelInputList';
import {
  entriesToModels,
  modelsToEntries,
  type ModelEntry,
} from '@/components/ui/modelInputListUtils';
import { ProviderEditor, ProviderSection } from '../ProviderEditor';
import { RequestLimitsInput } from '@/components/providers/RequestLimitsInput';
import { validRequestLimits } from '@/components/providers/requestLimits';
import { excludedModelsToText, parseExcludedModels } from '@/components/providers/utils';
import { providersApi } from '@/services/api';
import { useConfigStore, useNotificationStore } from '@/stores';
import type { DecisionsKeyConfig, DecisionsProtocol } from '@/types';
import { buildHeaderObject, headersToEntries, type HeaderEntry } from '@/utils/headers';

interface Props {
  open: boolean;
  editIndex: number | null;
  template?: DecisionsKeyConfig;
  disabled: boolean;
  onClose: () => void;
  onSaved: () => void;
}

const emptyConfig = (): DecisionsKeyConfig => ({
  protocol: 'openai',
  apiKey: '',
  authType: 'bearer',
});
const placeholders: Record<DecisionsProtocol, string> = {
  openai: 'https://api.openai.com/v1',
  typesafe: 'https://api.typesafe.ai/v1',
  gemini: 'https://generativelanguage.googleapis.com/v1beta',
};

export function DecisionsEditDrawer({ open, editIndex, template, disabled, onClose, onSaved }: Props) {
  const { t } = useTranslation();
  const { showNotification, showConfirmation } = useNotificationStore();
  const clearCache = useConfigStore((state) => state.clearCache);
  const [original, setOriginal] = useState<DecisionsKeyConfig | null>(null);
  const [form, setForm] = useState<DecisionsKeyConfig>(emptyConfig);
  const [headers, setHeaders] = useState<HeaderEntry[]>([]);
  const [models, setModels] = useState<ModelEntry[]>([]);
  const [excluded, setExcluded] = useState('');
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [baseline, setBaseline] = useState('');
  const snapshot = JSON.stringify({ form, headers, models, excluded });

  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    setLoading(true);
    setBaseline('');
    setError('');
    providersApi
      .getDecisionsKeys()
      .then((configs) => {
        if (cancelled) return;
        const current = editIndex === null ? null : configs[editIndex];
        if (editIndex !== null && !current) throw new Error('Decisions provider no longer exists');
        const next = current ?? template ?? emptyConfig();
        const nextHeaders = headersToEntries(next.headers);
        const nextModels = modelsToEntries(next.models);
        const nextExcluded = excludedModelsToText(next.excludedModels);
        setOriginal(current ?? null);
        setForm(next);
        setHeaders(nextHeaders);
        setModels(nextModels);
        setExcluded(nextExcluded);
        setBaseline(
          JSON.stringify({
            form: next,
            headers: nextHeaders,
            models: nextModels,
            excluded: nextExcluded,
          })
        );
      })
      .catch((err: unknown) => {
        if (!cancelled) setError(err instanceof Error ? err.message : String(err));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [open, editIndex, template]);

  const locked = disabled || loading || saving;
  const canSave =
    !locked &&
    Boolean(baseline) &&
    Boolean(form.apiKey.trim()) &&
    models.some((model) => model.name.trim()) &&
    validRequestLimits(form);
  const patch = (value: Partial<DecisionsKeyConfig>) =>
    setForm((current) => ({ ...current, ...value }));
  const close = () => {
    if (saving) return;
    if (baseline && baseline !== snapshot) {
      showConfirmation({
        title: t('common.unsaved_changes_title', { defaultValue: 'Unsaved changes' }),
        message: t('common.unsaved_changes_message', { defaultValue: 'Discard your changes?' }),
        onConfirm: onClose,
      });
    } else onClose();
  };
  const save = async () => {
    if (!canSave) return;
    setSaving(true);
    setError('');
    try {
      const value: DecisionsKeyConfig = {
        ...form,
        apiKey: form.apiKey.trim(),
        baseUrl: form.baseUrl?.trim(),
        headers: buildHeaderObject(headers),
        models: entriesToModels(models),
        excludedModels: parseExcludedModels(excluded),
      };
      if (original) await providersApi.updateDecisionsKey(original, value);
      else await providersApi.createDecisionsKey(value);
      clearCache('decisions-api-key');
      showNotification(
        t('notification.save_success', { defaultValue: 'Saved successfully' }),
        'success'
      );
      onSaved();
      onClose();
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Drawer
      open={open}
      width={820}
      onClose={close}
      title={t(
        editIndex === null
          ? 'ai_providers.decisions_add_title'
          : 'ai_providers.decisions_edit_title',
        { defaultValue: editIndex === null ? 'Add Decisions provider' : 'Edit Decisions provider' }
      )}
      footer={
        <>
          <Button variant="secondary" onClick={close} disabled={saving}>
            {t('common.cancel')}
          </Button>
          <Button onClick={() => void save()} disabled={!canSave} loading={saving}>
            {t('common.save')}
          </Button>
        </>
      }
    >
      {error && <div className="error-box">{error}</div>}
      <ProviderEditor form={form} models={models} modelsRequired>
        <ProviderSection tab="connection" paired>
          <Input
            label={t('ai_providers.remark_name_label')}
            value={form.name ?? ''}
            onChange={(event) => patch({ name: event.target.value })}
            disabled={locked}
          />
          <div className="form-group">
            <label>{t('ai_providers.decisions_protocol', { defaultValue: 'Protocol' })}</label>
            <Select
              value={form.protocol}
              options={[
                { value: 'openai', label: 'OpenAI Decisions' },
                { value: 'typesafe', label: 'TypeSafe / Jev System One' },
                { value: 'gemini', label: 'Google Gemini Decisions' },
              ]}
              onChange={(value) =>
                patch({
                  protocol: value as DecisionsProtocol,
                  authType: value === 'gemini' ? 'api-key' : 'bearer',
                })
              }
              disabled={locked}
            />
          </div>
        </ProviderSection>
        <ProviderSection tab="connection">
          <Input
            label="Base URL"
            placeholder={placeholders[form.protocol]}
            value={form.baseUrl ?? ''}
            onChange={(event) => patch({ baseUrl: event.target.value })}
            disabled={locked}
          />
          <Input
            label={
              form.protocol === 'gemini' && form.authType === 'bearer'
                ? t('ai_providers.decisions_access_token', {
                    defaultValue: 'Google Cloud access token',
                  })
                : 'API Key'
            }
            type="password"
            value={form.apiKey}
            onChange={(event) => patch({ apiKey: event.target.value })}
            disabled={locked}
          />
          {form.protocol === 'gemini' && (
            <div className="form-group">
              <label>
                {t('ai_providers.decisions_auth_type', { defaultValue: 'Authentication' })}
              </label>
              <Select
                value={form.authType ?? 'api-key'}
                options={[
                  { value: 'bearer', label: t('ai_providers.decisions_auth_bearer') },
                  { value: 'api-key', label: t('ai_providers.decisions_auth_api_key') },
                ]}
                onChange={(value) => patch({ authType: value as 'bearer' | 'api-key' })}
                disabled={locked}
              />
            </div>
          )}
        </ProviderSection>
        <ProviderSection tab="connection" paired>
          <Input
            label={t('ai_providers.priority_label', { defaultValue: 'Priority' })}
            type="number"
            value={form.priority ?? 0}
            onChange={(event) => patch({ priority: Number(event.target.value) })}
            disabled={locked}
          />
          <Input
            label={t('ai_providers.prefix_label', { defaultValue: 'Model prefix' })}
            value={form.prefix ?? ''}
            onChange={(event) => patch({ prefix: event.target.value })}
            disabled={locked}
          />
        </ProviderSection>
        <ProviderSection tab="advanced">
          <Input
            label={t('ai_providers.gemini_add_modal_proxy_label')}
            value={form.proxyUrl ?? ''}
            onChange={(event) => patch({ proxyUrl: event.target.value })}
            disabled={locked}
          />
        </ProviderSection>
        <ProviderSection tab="policies">
          <RequestLimitsInput value={form} onChange={patch} disabled={locked} />
        </ProviderSection>
        <ProviderSection tab="models">
          <div className="form-group">
            <label>{t('ai_providers.decisions_models_label')}</label>
            <ModelInputList
              compact
              entries={models}
              onChange={setModels}
              addLabel={t('common.add')}
              disabled={locked}
            />
          </div>
        </ProviderSection>
        <ProviderSection tab="advanced" title={t('common.custom_headers_label')}>
          <HeaderInputList
            entries={headers}
            onChange={setHeaders}
            addLabel={t('common.add')}
            disabled={locked}
          />
        </ProviderSection>
        <ProviderSection tab="models">
          <Input
            label={t('ai_providers.excluded_models_label', { defaultValue: 'Excluded models' })}
            value={excluded}
            onChange={(event) => setExcluded(event.target.value)}
            disabled={locked}
          />
        </ProviderSection>
      </ProviderEditor>
    </Drawer>
  );
}

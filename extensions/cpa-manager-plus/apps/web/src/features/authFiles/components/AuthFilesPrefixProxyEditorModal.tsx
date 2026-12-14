import { useTranslation } from 'react-i18next';
import { Modal } from '@/components/ui/Modal';
import { Button } from '@/components/ui/Button';
import { LoadingSpinner } from '@/components/ui/LoadingSpinner';
import { Input } from '@/components/ui/Input';
import { CodexServiceTierInput } from '@/components/providers/CodexServiceTierInput';
import { CodexCloakingSelect } from '@/components/providers/CodexCloakingSelect';
import { RequestLimitsInput } from '@/components/providers/RequestLimitsInput';
import { validRequestLimits } from '@/components/providers/requestLimits';
import { ToggleSwitch } from '@/components/ui/ToggleSwitch';
import { ModelInputList } from '@/components/ui/ModelInputList';
import { entriesToModels, modelsToEntries } from '@/components/ui/modelInputListUtils';
import type {
  PrefixProxyEditorField,
  PrefixProxyEditorFieldValue,
  PrefixProxyEditorState,
} from '@/features/authFiles/hooks/useAuthFilesPrefixProxyEditor';
import {
  supportsAuthFileUsingApi,
  supportsAuthFileWebsockets,
} from '@/features/authFiles/constants';
import styles from '@/features/authFiles/AuthFilesPage.module.scss';

export type AuthFilesPrefixProxyEditorModalProps = {
  disableControls: boolean;
  editor: PrefixProxyEditorState | null;
  updatedText: string;
  dirty: boolean;
  onClose: () => void;
  onCopyText: (text: string) => void | Promise<void>;
  onSave: () => void;
  onChange: (field: PrefixProxyEditorField, value: PrefixProxyEditorFieldValue) => void;
};

export function AuthFilesPrefixProxyEditorModal(props: AuthFilesPrefixProxyEditorModalProps) {
  const { t } = useTranslation();
  const { disableControls, editor, updatedText, dirty, onClose, onCopyText, onSave, onChange } =
    props;
  const formatJsonText = (text: string) => {
    if (!text) return '';
    try {
      return JSON.stringify(JSON.parse(text), null, 2);
    } catch {
      return text;
    }
  };
  const previewText = formatJsonText(updatedText);
  const invalidContentPreview = editor?.invalidContentPreview ?? '';
  let modelAliasEntries = [{ name: '', alias: '' }];
  if (editor) {
    try { modelAliasEntries = modelsToEntries(JSON.parse(editor.modelAliasesText)); } catch { /* Keep an empty editable row while invalid JSON is corrected. */ }
  }

  return (
    <Modal
      open={Boolean(editor)}
      onClose={onClose}
      closeDisabled={editor?.saving === true}
      width={720}
      title={
        editor?.fileName
          ? t('auth_files.auth_field_editor_title', { name: editor.fileName })
          : t('auth_files.prefix_proxy_button')
      }
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={editor?.saving === true}>
            {dirty ? t('common.cancel') : t('common.close')}
          </Button>
          <Button
            variant="secondary"
            onClick={() => {
              if (!updatedText) return;
              void onCopyText(updatedText);
            }}
            disabled={editor?.saving === true || !updatedText}
          >
            {t('common.copy')}
          </Button>
          <Button
            onClick={onSave}
            loading={editor?.saving === true}
            disabled={
              disableControls ||
              editor?.saving === true ||
              !dirty ||
              !editor?.json ||
              !validRequestLimits({ concurrencyLimit: Number(editor?.concurrencyLimit || 0), rpmLimit: Number(editor?.rpmLimit || 0) }) ||
              Boolean(editor?.headersTouched && editor.headersError)
            }
          >
            {t('common.save')}
          </Button>
        </>
      }
    >
      {editor && (
        <div className={styles.prefixProxyEditor}>
          {editor.loading ? (
            <div className={styles.prefixProxyLoading}>
              <LoadingSpinner size={14} />
              <span>{t('auth_files.prefix_proxy_loading')}</span>
            </div>
          ) : (
            <>
              {editor.error && <div className={styles.prefixProxyError}>{editor.error}</div>}
              <div className={styles.prefixProxyJsonWrapper}>
                <label className={styles.prefixProxyLabel}>
                  {t('auth_files.prefix_proxy_info_label')}
                </label>
                <textarea
                  className={styles.prefixProxyTextarea}
                  rows={8}
                  readOnly
                  value={editor.fileInfoText}
                />
              </div>
              <div className={styles.prefixProxyJsonWrapper}>
                <label className={styles.prefixProxyLabel}>
                  {editor.json
                    ? t('auth_files.prefix_proxy_source_label')
                    : t('auth_files.prefix_proxy_invalid_content_label')}
                </label>
                {editor.json ? (
                  <textarea
                    className={styles.prefixProxyTextarea}
                    rows={10}
                    readOnly
                    value={previewText}
                  />
                ) : (
                  <pre className={styles.prefixProxyInvalidContentPreview}>
                    {invalidContentPreview}
                  </pre>
                )}
              </div>
              {editor.json && (
                <div className={styles.prefixProxyFields}>
                  <div className={styles.prefixProxyJsonWrapper}>
                    <label className={styles.prefixProxyLabel}>{t('auth_files.model_aliases_label')}</label>
                    <ModelInputList
                      entries={modelAliasEntries}
                      onChange={(entries) => onChange('modelAliases', JSON.stringify(entriesToModels(entries), null, 2))}
                      disabled={disableControls || editor.saving}
                      namePlaceholder={t('common.model_name_placeholder')}
                      aliasPlaceholder={t('common.model_alias_placeholder')}
                      removeButtonTitle={t('common.delete')}
                      removeButtonAriaLabel={t('common.delete')}
                    />
                    <span className={styles.prefixProxyLabel}>{t('auth_files.model_aliases_hint')}</span>
                  </div>
                  <div className={styles.prefixProxyJsonWrapper}>
                    <label className={styles.prefixProxyLabel}>{t('auth_files.excluded_models_label')}</label>
                    <textarea className={styles.prefixProxyTextarea} rows={3} value={editor.excludedModelsText} disabled={disableControls || editor.saving} onChange={(event) => onChange('excludedModels', event.target.value)} />
                  </div>
                  <Input
                    label={t('auth_files.prefix_label')}
                    value={editor.prefix}
                    disabled={disableControls || editor.saving || !editor.json}
                    onChange={(e) => onChange('prefix', e.target.value)}
                  />
                  <Input
                    label={t('auth_files.proxy_url_label')}
                    value={editor.proxyUrl}
                    placeholder={t('auth_files.proxy_url_placeholder')}
                    disabled={disableControls || editor.saving || !editor.json}
                    onChange={(e) => onChange('proxyUrl', e.target.value)}
                  />
                  <RequestLimitsInput
                    showTurnGuard={false}
                    showErrorRules={false}
                    value={{ errorPolicy: editor.errorPolicy, concurrencyLimit: Number(editor.concurrencyLimit || 0), rpmLimit: Number(editor.rpmLimit || 0) }}
                    onChange={(limits) => { if (limits.concurrencyLimit !== undefined) onChange('concurrencyLimit', String(limits.concurrencyLimit)); if (limits.rpmLimit !== undefined) onChange('rpmLimit', String(limits.rpmLimit)); if ('errorPolicy' in limits) onChange('errorPolicy', limits.errorPolicy ?? null); }}
                    disabled={disableControls || editor.saving}
                  />
                  <Input
                    label={t('auth_files.priority_label')}
                    value={editor.priority}
                    placeholder={t('auth_files.priority_placeholder')}
                    hint={t('auth_files.priority_hint')}
                    disabled={disableControls || editor.saving || !editor.json}
                    onChange={(e) => onChange('priority', e.target.value)}
                  />
                  {editor.providerKey === 'codex' && <CodexServiceTierInput fast={editor.forceFast} ultrafast={editor.forceUltrafast} onFastChange={(value) => onChange('forceFast', value)} onUltrafastChange={(value) => onChange('forceUltrafast', value)} disabled={disableControls || editor.saving} />}
                  {editor.providerKey === 'codex' && (
                    <CodexCloakingSelect
                      value={editor.codexCloaking}
                      onChange={(value) => onChange('codexCloaking', value ?? 'inherit')}
                      disabled={disableControls || editor.saving}
                    />
                  )}
                  {supportsAuthFileWebsockets(editor.providerKey) && (
                    <div className="form-group">
                      <label>{t('auth_files.websockets_label')}</label>
                      <ToggleSwitch
                        checked={Boolean(editor.websockets)}
                        onChange={(value) => onChange('websockets', value)}
                        disabled={disableControls || editor.saving || !editor.json}
                        ariaLabel={t('auth_files.websockets_label')}
                      />
                      <div className="hint">{t('auth_files.websockets_hint')}</div>
                    </div>
                  )}
                  {supportsAuthFileUsingApi(editor.providerKey) && (
                    <div className="form-group">
                      <label>{t('auth_files.using_api_label')}</label>
                      <ToggleSwitch
                        checked={editor.usingApi}
                        onChange={(value) => onChange('usingApi', value)}
                        disabled={disableControls || editor.saving || !editor.json}
                        ariaLabel={t('auth_files.using_api_label')}
                      />
                      <div className="hint">{t('auth_files.using_api_hint')}</div>
                    </div>
                  )}
                  <div className="form-group">
                    <label>{t('auth_files.headers_label')}</label>
                    <textarea
                      className={`input ${editor.headersError ? styles.prefixProxyTextareaInvalid : ''}`}
                      value={editor.headersText}
                      placeholder={t('auth_files.headers_placeholder')}
                      rows={4}
                      aria-invalid={Boolean(editor.headersError)}
                      disabled={disableControls || editor.saving || !editor.json}
                      onChange={(e) => onChange('headersText', e.target.value)}
                    />
                    {editor.headersError && <div className="error-box">{editor.headersError}</div>}
                    <div className="hint">{t('auth_files.headers_hint')}</div>
                  </div>
                  <Input
                    label={t('auth_files.note_label')}
                    value={editor.note}
                    placeholder={t('auth_files.note_placeholder')}
                    hint={t('auth_files.note_hint')}
                    disabled={disableControls || editor.saving || !editor.json}
                    onChange={(e) => onChange('note', e.target.value)}
                  />
                </div>
              )}
            </>
          )}
        </div>
      )}
    </Modal>
  );
}

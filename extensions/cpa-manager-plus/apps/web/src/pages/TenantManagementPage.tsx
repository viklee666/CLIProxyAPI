import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/Button';
import { Input } from '@/components/ui/Input';
import { Modal } from '@/components/ui/Modal';
import { ToggleSwitch } from '@/components/ui/ToggleSwitch';
import { useHeaderRefresh } from '@/hooks/useHeaderRefresh';
import {
  tenantsApi,
  type TenantProfile,
  type TenantProviderAdminView,
} from '@/services/api';
import { useNotificationStore } from '@/stores';
import { copyToClipboard } from '@/utils/clipboard';
import styles from '@/features/clientAccess/ClientAccessPage.module.scss';

type TenantForm = {
  displayName: string;
  enabled: boolean;
};

type PasswordDisclosure = {
  title: string;
  tenantName: string;
  password: string;
};

const emptyForm = (): TenantForm => ({ displayName: '', enabled: true });

const formatDate = (value: string) => {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? '-' : date.toLocaleString();
};

const resolveTenantLoginUrl = () => {
  if (typeof window === 'undefined') return '/user/login';
  return `${window.location.origin}/user/login`;
};

export function TenantManagementPage() {
  const { t } = useTranslation();
  const showNotification = useNotificationStore((state) => state.showNotification);
  const showConfirmation = useNotificationStore((state) => state.showConfirmation);
  const [tenants, setTenants] = useState<TenantProfile[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [editing, setEditing] = useState<TenantProfile | null>(null);
  const [form, setForm] = useState<TenantForm>(emptyForm);
  const [formOpen, setFormOpen] = useState(false);
  const [saving, setSaving] = useState(false);
  const [passwordDisclosure, setPasswordDisclosure] = useState<PasswordDisclosure | null>(null);
  const [providerTenant, setProviderTenant] = useState<TenantProfile | null>(null);
  const [providers, setProviders] = useState<TenantProviderAdminView[]>([]);
  const [providerLoading, setProviderLoading] = useState(false);
  const [providerError, setProviderError] = useState('');

  const tenantLoginUrl = resolveTenantLoginUrl();

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      setTenants(await tenantsApi.list());
    } catch (loadError) {
      setError(loadError instanceof Error ? loadError.message : String(loadError));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);
  useHeaderRefresh(load);

  const openCreate = () => {
    setEditing(null);
    setForm(emptyForm());
    setFormOpen(true);
  };

  const openEdit = (tenant: TenantProfile) => {
    setEditing(tenant);
    setForm({ displayName: tenant.display_name, enabled: tenant.enabled });
    setFormOpen(true);
  };

  const save = async () => {
    const displayName = form.displayName.trim();
    if (!displayName) {
      showNotification(t('tenant_admin.field_name'), 'error');
      return;
    }

    setSaving(true);
    try {
      if (editing) {
        await tenantsApi.update(editing.id, {
          display_name: displayName,
          enabled: form.enabled,
        });
        showNotification(t('notification.saved', { defaultValue: 'Saved' }), 'success');
      } else {
        const result = await tenantsApi.create({ display_name: displayName });
        setPasswordDisclosure({
          title: t('tenant_admin.password_modal_title'),
          tenantName: result.tenant.display_name,
          password: result.password,
        });
        showNotification(t('notification.saved', { defaultValue: 'Created' }), 'success');
      }
      setFormOpen(false);
      await load();
    } catch (saveError) {
      showNotification(saveError instanceof Error ? saveError.message : String(saveError), 'error');
    } finally {
      setSaving(false);
    }
  };

  const resetPassword = (tenant: TenantProfile) => {
    showConfirmation({
      title: t('tenant_admin.action_reset_password'),
      message: `${t('tenant_admin.action_reset_password')}: ${tenant.display_name}`,
      variant: 'danger',
      onConfirm: async () => {
        try {
          const result = await tenantsApi.resetPassword(tenant.id);
          setPasswordDisclosure({
            title: t('tenant_admin.password_modal_title'),
            tenantName: tenant.display_name,
            password: result.password,
          });
          showNotification(t('notification.saved', { defaultValue: 'Updated' }), 'success');
        } catch (resetError) {
          showNotification(
            resetError instanceof Error ? resetError.message : String(resetError),
            'error'
          );
        }
      },
    });
  };

  const remove = (tenant: TenantProfile) => {
    showConfirmation({
      title: t('tenant_admin.delete_confirm_title'),
      message: t('tenant_admin.delete_confirm_message', { name: tenant.display_name }),
      variant: 'danger',
      onConfirm: async () => {
        try {
          await tenantsApi.delete(tenant.id);
          showNotification(t('common.deleted', { defaultValue: 'Deleted' }), 'success');
          await load();
        } catch (removeError) {
          showNotification(
            removeError instanceof Error ? removeError.message : String(removeError),
            'error'
          );
        }
      },
    });
  };

  const openProviders = async (tenant: TenantProfile) => {
    setProviderTenant(tenant);
    setProviders([]);
    setProviderError('');
    setProviderLoading(true);
    try {
      setProviders(await tenantsApi.listProviders(tenant.id));
    } catch (loadError) {
      setProviderError(loadError instanceof Error ? loadError.message : String(loadError));
    } finally {
      setProviderLoading(false);
    }
  };

  const copyAllLoginInfo = async () => {
    if (!passwordDisclosure) return;
    const text = [
      `${t('tenant_admin.field_name')}: ${passwordDisclosure.tenantName}`,
      `${t('tenant_admin.login_url_label')}: ${tenantLoginUrl}`,
      `${t('tenant_admin.password_label')}: ${passwordDisclosure.password}`,
    ].join('\n');
    const copied = await copyToClipboard(text);
    showNotification(
      copied ? t('tenant_admin.copied_login_info') : t('notification.copy_failed'),
      copied ? 'success' : 'error'
    );
  };

  return (
    <div className={styles.page}>
      <header className={styles.header}>
        <div>
          <h1>{t('tenant_admin.title')}</h1>
          <p>{t('tenant_admin.subtitle')}</p>
        </div>
        <Button onClick={openCreate}>{t('tenant_admin.create_button')}</Button>
      </header>

      <div className={styles.tableWrap}>
        {loading ? <div className={styles.loading}>{t('common.loading')}</div> : null}
        {!loading && error ? <div className={styles.error}>{error}</div> : null}
        {!loading && !error && tenants.length === 0 ? (
          <div className={styles.empty}>{t('tenant_admin.empty')}</div>
        ) : null}
        {!loading && !error && tenants.length > 0 ? (
          <table className={`${styles.table} ${styles.compactTable}`}>
            <thead>
              <tr>
                <th>{t('tenant_admin.col_name')}</th>
                <th>{t('tenant_admin.col_status')}</th>
                <th>{t('common.created_at', { defaultValue: 'Created' })}</th>
                <th style={{ textAlign: 'right' }}>{t('tenant_admin.col_actions')}</th>
              </tr>
            </thead>
            <tbody>
              {tenants.map((tenant) => (
                <tr key={tenant.id}>
                  <td>
                    <div className={styles.name}>{tenant.display_name}</div>
                    <div className={styles.muted}>ID: {tenant.id}</div>
                  </td>
                  <td>
                    <span
                      className={`${styles.badge} ${
                        tenant.enabled ? styles.badgeActive : styles.badgeDisabled
                      }`}
                    >
                      {tenant.enabled
                        ? t('tenant_admin.status_enabled')
                        : t('tenant_admin.status_disabled')}
                    </span>
                  </td>
                  <td className={styles.muted}>{formatDate(tenant.created_at)}</td>
                  <td>
                    <div className={styles.actions}>
                      <Button
                        size="xs"
                        variant="secondary"
                        onClick={() => void openProviders(tenant)}
                      >
                        {t('tenant_admin.action_view_providers')}
                      </Button>
                      <Button size="xs" variant="secondary" onClick={() => resetPassword(tenant)}>
                        {t('tenant_admin.action_reset_password')}
                      </Button>
                      <Button size="xs" variant="secondary" onClick={() => openEdit(tenant)}>
                        {t('tenant_admin.action_edit')}
                      </Button>
                      <Button size="xs" variant="danger" onClick={() => remove(tenant)}>
                        {t('tenant_admin.action_delete')}
                      </Button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : null}
      </div>

      <Modal
        open={formOpen}
        onClose={() => setFormOpen(false)}
        title={editing ? t('tenant_admin.modal_edit_title') : t('tenant_admin.modal_create_title')}
        footer={
          <>
            <Button variant="secondary" onClick={() => setFormOpen(false)}>
              {t('common.cancel')}
            </Button>
            <Button loading={saving} onClick={() => void save()}>
              {t('common.save')}
            </Button>
          </>
        }
      >
        <div className={styles.modalGrid}>
          <div className={styles.fullWidth}>
            <Input
              label={t('tenant_admin.field_name')}
              value={form.displayName}
              autoFocus
              onChange={(event) =>
                setForm((current) => ({ ...current, displayName: event.target.value }))
              }
            />
          </div>
          {editing ? (
            <div className={styles.fullWidth}>
              <ToggleSwitch
                checked={form.enabled}
                onChange={(enabled) => setForm((current) => ({ ...current, enabled }))}
                label={t('tenant_admin.field_enabled')}
              />
            </div>
          ) : null}
        </div>
      </Modal>

      <Modal
        open={passwordDisclosure !== null}
        onClose={() => setPasswordDisclosure(null)}
        title={passwordDisclosure?.title}
        footer={
          <>
            <Button variant="secondary" onClick={() => void copyAllLoginInfo()}>
              {t('tenant_admin.copy_login_info')}
            </Button>
            <Button onClick={() => setPasswordDisclosure(null)}>{t('common.close')}</Button>
          </>
        }
      >
        <p className={styles.scopeHint} style={{ marginBottom: 12 }}>
          {t('tenant_admin.password_once_hint')}
        </p>
        <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
          <div>
            <div className={styles.muted} style={{ fontSize: 12, marginBottom: 4 }}>
              {t('tenant_admin.login_url_label')}
            </div>
            <div className={styles.secretBox}>{tenantLoginUrl}</div>
          </div>
          <div>
            <div className={styles.muted} style={{ fontSize: 12, marginBottom: 4 }}>
              {t('tenant_admin.password_label')}
            </div>
            <div className={styles.secretBox}>{passwordDisclosure?.password}</div>
          </div>
        </div>
      </Modal>

      <Modal
        open={providerTenant !== null}
        onClose={() => setProviderTenant(null)}
        title={
          providerTenant
            ? t('tenant_admin.providers_modal_title', { name: providerTenant.display_name })
            : t('tenant_admin.action_view_providers')
        }
        width={960}
        footer={<Button onClick={() => setProviderTenant(null)}>{t('common.close')}</Button>}
      >
        {providerLoading ? <div className={styles.loading}>{t('common.loading')}</div> : null}
        {!providerLoading && providerError ? (
          <div className={styles.error}>{providerError}</div>
        ) : null}
        {!providerLoading && !providerError && providers.length === 0 ? (
          <div className={styles.empty}>{t('tenant_admin.providers_empty')}</div>
        ) : null}
        {!providerLoading && !providerError && providers.length > 0 ? (
          <div className={styles.tableWrap}>
            <table className={`${styles.table} ${styles.compactTable}`}>
              <thead>
                <tr>
                  <th>{t('common.name')}</th>
                  <th>{t('common.provider')}</th>
                  <th>Base URL</th>
                  <th>API Key</th>
                  <th>{t('common.priority')}</th>
                  <th>{t('common.status')}</th>
                </tr>
              </thead>
              <tbody>
                {providers.map((provider) => (
                  <tr key={provider.id}>
                    <td className={styles.name}>{provider.name}</td>
                    <td>{provider.channel}</td>
                    <td>{provider.base_url || '-'}</td>
                    <td>
                      <code>{provider.api_key || '-'}</code>
                    </td>
                    <td>{provider.priority}</td>
                    <td>
                      <span
                        className={`${styles.badge} ${
                          !provider.disabled ? styles.badgeActive : styles.badgeDisabled
                        }`}
                      >
                        {!provider.disabled ? t('common.enabled') : t('common.disabled')}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : null}
      </Modal>
    </div>
  );
}

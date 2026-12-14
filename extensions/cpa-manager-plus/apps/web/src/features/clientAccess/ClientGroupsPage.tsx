import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { CodexServiceTierInput } from '@/components/providers/CodexServiceTierInput';
import { Button } from '@/components/ui/Button';
import { Input } from '@/components/ui/Input';
import { Modal } from '@/components/ui/Modal';
import { ToggleSwitch } from '@/components/ui/ToggleSwitch';
import { ModelInputList } from '@/components/ui/ModelInputList';
import { modelsToEntries, entriesToModels, type ModelEntry } from '@/components/ui/modelInputListUtils';
import { useHeaderRefresh } from '@/hooks/useHeaderRefresh';
import { authFilesApi, clientAccessApi, providersApi, type ClientGroup } from '@/services/api';
import { useNotificationStore } from '@/stores';
import type { AuthFileItem } from '@/types';
import { GroupResourceAssignmentsModal } from './GroupResourceAssignmentsModal';
import { buildProviderResources } from './providerResources';
import styles from './ClientAccessPage.module.scss';

type GroupForm = { name: string; description: string; enabled: boolean; force_fast: boolean; force_ultrafast: boolean; modelAliases: ModelEntry[] };
type GroupResourceSummary = {
  resourceCount: number;
  credentials: string[];
  providers: Array<{ name: string; count: number }>;
  priorities: number[];
};

const emptyForm: GroupForm = { name: '', description: '', enabled: true, force_fast: false, force_ultrafast: false, modelAliases: [{ name: '', alias: '' }] };
const authIndexOf = (file: AuthFileItem) => String(file.authIndex ?? file.auth_index ?? '').trim();

export function ClientGroupsPage() {
  const { t } = useTranslation();
  const showNotification = useNotificationStore((state) => state.showNotification);
  const showConfirmation = useNotificationStore((state) => state.showConfirmation);
  const [items, setItems] = useState<ClientGroup[]>([]);
  const [resourceSummaries, setResourceSummaries] = useState<Record<number, GroupResourceSummary>>(
    {}
  );
  const [search, setSearch] = useState('');
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [summaryLoading, setSummaryLoading] = useState(false);
  const [error, setError] = useState('');
  const [editing, setEditing] = useState<ClientGroup | null>(null);
  const [modalOpen, setModalOpen] = useState(false);
  const [form, setForm] = useState<GroupForm>(emptyForm);
  const [saving, setSaving] = useState(false);
  const [resourceGroup, setResourceGroup] = useState<ClientGroup | null>(null);
  const [bindingModalOpen, setBindingModalOpen] = useState(false);
  const pageSize = 20;

  const loadResourceSummaries = useCallback(
    async (groups: ClientGroup[]) => {
      const groupIDs = groups.map((group) => group.id);
      if (groupIDs.length === 0) {
        setResourceSummaries({});
        return;
      }
      setSummaryLoading(true);
      try {
        const [filesResponse, bindings] = await Promise.all([
          authFilesApi.listSummary(),
          clientAccessApi.listAllCredentialBindings([], groupIDs),
        ]);
        const providerByAuthIndex = new Map<string, string>();
        try {
          const [gemini, interactions, codex, claude, vertex, openAI] = await Promise.all([
            providersApi.getGeminiKeys(),
            providersApi.getInteractionsKeys(),
            providersApi.getCodexConfigs(),
            providersApi.getClaudeConfigs(),
            providersApi.getVertexConfigs(),
            providersApi.getOpenAIProviders(),
          ]);
          const providerResources = buildProviderResources(
            [
              { type: 'gemini', configs: gemini },
              { type: 'interactions', configs: interactions },
              { type: 'codex', configs: codex },
              { type: 'claude', configs: claude },
              { type: 'vertex', configs: vertex },
            ],
            openAI,
            {
              defaultEndpoint: t('client_access.default_endpoint'),
              gemini: 'Gemini',
              interactions: 'Interactions',
              codex: 'Codex',
              claude: 'Claude',
              vertex: 'Vertex',
              openAICompatible: 'OpenAI Compatible',
            }
          );
          for (const resource of providerResources) {
            for (const authIndex of resource.authIndices) {
              providerByAuthIndex.set(authIndex, resource.label);
            }
          }
        } catch {
          // Keep credential assignments visible if an upstream configuration cannot be read.
        }
        const fileByAuthIndex = new Map<string, AuthFileItem>();
        for (const file of filesResponse.files ?? []) {
          const authIndex = authIndexOf(file);
          if (authIndex) fileByAuthIndex.set(authIndex, file);
        }
        const credentialsByGroup = new Map<number, string[]>();
        const resourceCountByGroup = new Map<number, number>();
        const providersByGroup = new Map<number, Map<string, number>>();
        const prioritiesByGroup = new Map<number, Set<number>>();
        for (const binding of bindings) {
          const file = fileByAuthIndex.get(binding.auth_index);
          const providerName = file
            ? String(file.provider ?? file.type ?? 'Unknown').trim() || 'Unknown'
            : providerByAuthIndex.get(binding.auth_index);
          if (!providerName) continue;
          resourceCountByGroup.set(
            binding.group_id,
            (resourceCountByGroup.get(binding.group_id) ?? 0) + 1
          );
          credentialsByGroup.set(binding.group_id, [
            ...(credentialsByGroup.get(binding.group_id) ?? []),
            file?.name || providerName,
          ]);
          const providerCounts =
            providersByGroup.get(binding.group_id) ?? new Map<string, number>();
          providerCounts.set(providerName, (providerCounts.get(providerName) ?? 0) + 1);
          providersByGroup.set(binding.group_id, providerCounts);
          const priorities = prioritiesByGroup.get(binding.group_id) ?? new Set<number>();
          priorities.add(binding.priority);
          prioritiesByGroup.set(binding.group_id, priorities);
        }
        const next: Record<number, GroupResourceSummary> = {};
        for (const group of groups) {
          next[group.id] = {
            resourceCount: resourceCountByGroup.get(group.id) ?? 0,
            credentials: Array.from(new Set(credentialsByGroup.get(group.id) ?? [])).sort(),
            providers: Array.from(providersByGroup.get(group.id)?.entries() ?? [])
              .map(([name, count]) => ({ name, count }))
              .sort(
                (left, right) => right.count - left.count || left.name.localeCompare(right.name)
              ),
            priorities: Array.from(prioritiesByGroup.get(group.id) ?? []).sort((a, b) => b - a),
          };
        }
        setResourceSummaries(next);
      } catch {
        setResourceSummaries({});
      } finally {
        setSummaryLoading(false);
      }
    },
    [t]
  );

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const response = await clientAccessApi.listGroups(page, pageSize, search);
      const groups = response.items ?? [];
      setItems(groups);
      setTotal(response.total ?? 0);
      await loadResourceSummaries(groups);
    } catch (loadError) {
      setError(loadError instanceof Error ? loadError.message : String(loadError));
    } finally {
      setLoading(false);
    }
  }, [loadResourceSummaries, page, search]);

  useEffect(() => void load(), [load]);
  useHeaderRefresh(load);

  const openCreate = () => {
    setEditing(null);
    setForm(emptyForm);
    setModalOpen(true);
  };

  const openEdit = (group: ClientGroup) => {
    setEditing(group);
    setForm({ name: group.name, description: group.description ?? '', enabled: group.enabled, force_fast: Boolean(group.force_fast), force_ultrafast: Boolean(group.force_ultrafast), modelAliases: modelsToEntries(group.model_aliases) });
    setModalOpen(true);
  };

  const save = async () => {
    if (!form.name.trim()) return;
    setSaving(true);
    try {
      const payload = { ...form, model_aliases: entriesToModels(form.modelAliases) };
      if (editing) await clientAccessApi.updateGroup(editing.id, payload);
      else await clientAccessApi.createGroup(payload);
      setModalOpen(false);
      showNotification(t('client_access.saved'), 'success');
      await load();
    } catch (saveError) {
      showNotification(saveError instanceof Error ? saveError.message : String(saveError), 'error');
    } finally {
      setSaving(false);
    }
  };

  const remove = (group: ClientGroup) => {
    showConfirmation({
      title: t('client_access.delete_group'),
      message: t('client_access.delete_group_confirm', { name: group.name }),
      variant: 'danger',
      onConfirm: async () => {
        await clientAccessApi.deleteGroup(group.id);
        showNotification(t('client_access.deleted'), 'success');
        await load();
      },
    });
  };

  const pages = Math.max(1, Math.ceil(total / pageSize));

  return (
    <div className={styles.page}>
      <header className={styles.header}>
        <div>
          <h1>{t('client_access.groups_title')}</h1>
          <p>{t('client_access.groups_description')}</p>
        </div>
        <div className={styles.actions}>
          <Button
            variant="secondary"
            title={t('client_access.groups_batch_assign_hint')}
            onClick={() => setBindingModalOpen(true)}
          >
            {t('client_access.assign_credentials')}
          </Button>
          <Button onClick={openCreate}>{t('client_access.add_group')}</Button>
        </div>
      </header>
      <div className={styles.toolbar}>
        <Input
          value={search}
          placeholder={t('client_access.search_groups')}
          onChange={(event) => {
            setSearch(event.target.value);
            setPage(1);
          }}
        />
      </div>
      <div className={styles.tableWrap}>
        {loading ? <div className={styles.loading}>{t('common.loading')}</div> : null}
        {!loading && error ? <div className={styles.error}>{error}</div> : null}
        {!loading && !error && items.length === 0 ? (
          <div className={styles.empty}>{t('client_access.no_groups')}</div>
        ) : null}
        {!loading && !error && items.length > 0 ? (
          <table className={`${styles.table} ${styles.groupsTable}`}>
            <thead>
              <tr>
                <th>{t('common.name')}</th>
                <th>{t('common.status')}</th>
                <th>{t('client_access.keys')}</th>
                <th>
                  {t('client_access.assigned_resources', { defaultValue: 'Assigned resources' })}
                </th>
                <th style={{ textAlign: 'right' }}>{t('client_access.actions_column')}</th>
              </tr>
            </thead>
            <tbody>
              {items.map((group) => {
                const summary = resourceSummaries[group.id];
                const resourceCount = summary?.resourceCount ?? group.credential_count;
                const visibleCredentials = summary?.credentials.slice(0, 3) ?? [];
                const remainingCredentials = Math.max(0, resourceCount - visibleCredentials.length);
                return (
                  <tr key={group.id}>
                    <td>
                      <div className={styles.name}>{group.name}</div>
                      {group.description ? (
                        <div className={styles.muted}>{group.description}</div>
                      ) : null}
                    </td>
                    <td>
                      <span
                        className={`${styles.badge} ${group.enabled ? styles.badgeActive : styles.badgeDisabled}`}
                      >
                        {group.enabled ? t('common.enabled') : t('common.disabled')}
                      </span>
                    </td>
                    <td>
                      <span className={styles.metricValue}>{group.key_count}</span>
                    </td>
                    <td>
                      {summaryLoading && !summary ? (
                        <span className={styles.muted}>{t('common.loading')}</span>
                      ) : resourceCount === 0 ? (
                        <span className={styles.resourceEmpty}>
                          {t('client_access.no_assigned_resources', {
                            defaultValue: 'No resources assigned',
                          })}
                        </span>
                      ) : (
                        <div className={styles.resourceSummary}>
                          <div className={styles.resourceSummaryTop}>
                            <b>
                              {t('client_access.resource_count', {
                                count: resourceCount,
                                defaultValue: `${resourceCount} resources`,
                              })}
                            </b>
                            {summary?.priorities.length ? (
                              <span>
                                P {summary.priorities.slice(0, 2).join(' / ')}
                                {summary.priorities.length > 2 ? '…' : ''}
                              </span>
                            ) : null}
                          </div>
                          <div className={styles.resourceChips}>
                            {(summary?.providers ?? []).slice(0, 4).map((provider) => (
                              <span key={provider.name}>
                                {provider.name} · {provider.count}
                              </span>
                            ))}
                          </div>
                          <div
                            className={styles.resourceNames}
                            title={summary?.credentials.join(', ') || undefined}
                          >
                            {visibleCredentials.join(' · ')}
                            {remainingCredentials > 0 ? ` · +${remainingCredentials}` : ''}
                          </div>
                        </div>
                      )}
                    </td>
                    <td>
                      <div className={styles.actions}>
                        <Button
                          size="xs"
                          variant="secondary"
                          onClick={() => setResourceGroup(group)}
                        >
                          {t('client_access.groups_manage_resources')}
                        </Button>
                        <Button size="xs" variant="secondary" onClick={() => openEdit(group)}>
                          {t('common.edit')}
                        </Button>
                        <Button size="xs" variant="danger" onClick={() => remove(group)}>
                          {t('common.delete')}
                        </Button>
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        ) : null}
      </div>
      <div className={styles.pagination}>
        <Button
          size="xs"
          variant="secondary"
          disabled={page <= 1}
          onClick={() => setPage((value) => value - 1)}
        >
          {t('common.page_prev')}
        </Button>
        <span>
          {page} / {pages}
        </span>
        <Button
          size="xs"
          variant="secondary"
          disabled={page >= pages}
          onClick={() => setPage((value) => value + 1)}
        >
          {t('common.page_next')}
        </Button>
      </div>
      <Modal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        title={editing ? t('client_access.edit_group') : t('client_access.add_group')}
        footer={
          <>
            <Button variant="secondary" onClick={() => setModalOpen(false)}>
              {t('common.cancel')}
            </Button>
            <Button loading={saving} onClick={save}>
              {t('common.save')}
            </Button>
          </>
        }
      >
        <Input
          label={t('common.name')}
          value={form.name}
          onChange={(event) => setForm((value) => ({ ...value, name: event.target.value }))}
        />
        <Input
          label={t('client_access.description')}
          value={form.description}
          onChange={(event) => setForm((value) => ({ ...value, description: event.target.value }))}
        />
        <CodexServiceTierInput fast={form.force_fast} ultrafast={form.force_ultrafast} onFastChange={(force_fast) => setForm((value) => ({ ...value, force_fast }))} onUltrafastChange={(force_ultrafast) => setForm((value) => ({ ...value, force_ultrafast }))} disabled={saving} />
        <ModelInputList
          entries={form.modelAliases}
          onChange={(modelAliases) => setForm((value) => ({ ...value, modelAliases }))}
          addLabel={t('common.add')}
          namePlaceholder={t('common.model_name_placeholder')}
          aliasPlaceholder={t('common.model_alias_placeholder')}
          removeButtonTitle={t('common.delete')}
          removeButtonAriaLabel={t('common.delete')}
        />
        <div className="hint">{t('credential_policy.group_hint')}</div>
        <ToggleSwitch
          checked={form.enabled}
          onChange={(enabled) => setForm((value) => ({ ...value, enabled }))}
          label={t('common.enabled')}
        />
      </Modal>
      <GroupResourceAssignmentsModal
        group={null}
        batch
        open={bindingModalOpen}
        onClose={() => setBindingModalOpen(false)}
        onSaved={load}
      />
      <GroupResourceAssignmentsModal
        group={resourceGroup}
        open={resourceGroup !== null}
        onClose={() => setResourceGroup(null)}
        onSaved={load}
      />
    </div>
  );
}

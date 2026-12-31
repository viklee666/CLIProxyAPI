import {
  useEffect,
  useRef,
  useState,
  type ChangeEvent,
  type KeyboardEvent,
  type MouseEvent,
  type ReactNode,
} from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/Button';
import { ToggleSwitch } from '@/components/ui/ToggleSwitch';
import {
  IconCheck,
  IconChevronDown,
  IconChevronRight,
  IconCopy,
  IconEye,
  IconFlask,
  IconPencil,
  IconTrash2,
  IconX,
} from '@/components/ui/icons';
import { maskApiKey } from '@/utils/format';
import { CoolingCredentials, type ProviderCooling } from '../CoolingCredentials';
import { ProviderStatusBar } from '../ProviderStatusBar';
import { getProviderKindIcon, PROVIDER_KIND_LABELS } from './kindMeta';
import type { ProviderGroup, ProviderTableItem } from './group';
import type { ProviderKind, ProviderRow } from './rowData';
import styles from './ProviderTable.module.scss';

interface ProviderTableProps {
  rows: ProviderTableItem[];
  cooling?: ProviderCooling;
  loading: boolean;
  actionsDisabled: boolean;
  toggleDisabled: boolean;
  resolvedTheme: string;
  emptyState: ReactNode;
  onShowDetail: (row: ProviderRow) => void;
  onEdit: (row: ProviderRow) => void;
  onDuplicate?: (row: ProviderRow) => void;
  onDelete: (row: ProviderRow) => void;
  onToggle: (row: ProviderRow, enabled: boolean) => void;
  onPriorityChange: (row: ProviderRow, priority: number) => void;
  onPelicanTest?: (row: ProviderRow) => void;
}

const stopPropagation = (event: MouseEvent) => {
  event.stopPropagation();
};

const priorityToDraft = (priority: number | undefined) =>
  Number.isFinite(priority) ? String(Math.trunc(priority ?? 0)) : '';

interface PriorityControlProps {
  row: ProviderRow;
  disabled: boolean;
  editLabel: string;
  hintTitle?: string;
  onPriorityChange: (row: ProviderRow, priority: number) => void;
}

function PriorityControl({
  row,
  disabled,
  editLabel,
  hintTitle,
  onPriorityChange,
}: PriorityControlProps) {
  const [draft, setDraft] = useState(() => priorityToDraft(row.priority));
  const [isEditing, setIsEditing] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);
  const skipNextBlurCommitRef = useRef(false);
  const currentPriority = Number.isFinite(row.priority) ? Math.trunc(row.priority ?? 0) : 0;
  const displayPriority = priorityToDraft(row.priority) || '—';

  useEffect(() => {
    if (!isEditing) return;
    inputRef.current?.focus();
    inputRef.current?.select();
  }, [isEditing]);

  const commitDraft = () => {
    if (skipNextBlurCommitRef.current) {
      skipNextBlurCommitRef.current = false;
      return;
    }

    const trimmed = draft.trim();
    if (!trimmed) {
      setDraft(priorityToDraft(row.priority));
      setIsEditing(false);
      return;
    }

    const parsed = Number(trimmed);
    if (!Number.isFinite(parsed)) {
      setDraft(priorityToDraft(row.priority));
      setIsEditing(false);
      return;
    }

    const nextPriority = Math.trunc(parsed);
    setDraft(String(nextPriority));
    setIsEditing(false);
    if (nextPriority !== currentPriority || row.priority === undefined) {
      onPriorityChange(row, nextPriority);
    }
  };

  const startEditing = () => {
    if (disabled) return;
    skipNextBlurCommitRef.current = false;
    setDraft(priorityToDraft(row.priority));
    setIsEditing(true);
  };

  const handleInputChange = (event: ChangeEvent<HTMLInputElement>) => {
    setDraft(event.target.value);
  };

  const handleInputKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Enter') {
      event.preventDefault();
      commitDraft();
      skipNextBlurCommitRef.current = true;
      event.currentTarget.blur();
    } else if (event.key === 'Escape') {
      event.preventDefault();
      skipNextBlurCommitRef.current = true;
      setDraft(priorityToDraft(row.priority));
      setIsEditing(false);
      event.currentTarget.blur();
    }
  };

  return (
    <div className={styles.priorityControl} onClick={stopPropagation}>
      {isEditing ? (
        <input
          ref={inputRef}
          className={styles.priorityInput}
          type="number"
          step={1}
          inputMode="numeric"
          value={draft}
          placeholder="—"
          disabled={disabled}
          aria-label={editLabel}
          title={editLabel}
          onChange={handleInputChange}
          onBlur={commitDraft}
          onKeyDown={handleInputKeyDown}
        />
      ) : (
        <button
          type="button"
          className={styles.priorityValueButton}
          disabled={disabled}
          aria-label={editLabel}
          title={hintTitle || editLabel}
          onClick={startEditing}
        >
          <span>{displayPriority}</span>
          <IconPencil size={11} className={styles.priorityEditCue} aria-hidden="true" />
        </button>
      )}
    </div>
  );
}

function KindCell({ kind, theme }: { kind: ProviderKind; theme: string }) {
  const iconStyle =
    kind === 'codex' ? styles.kindIconCodex : kind === 'openai' ? styles.kindIconOpenai : '';
  return (
    <div className={styles.cellType} role="cell">
      <span className={styles.kindIconFrame} aria-hidden="true">
        <img
          src={getProviderKindIcon(kind, theme)}
          alt=""
          className={`${styles.kindIcon} ${iconStyle}`}
        />
      </span>
      <span className={styles.kindLabel}>{PROVIDER_KIND_LABELS[kind]}</span>
    </div>
  );
}

function RequestCounts({ success, failure }: ProviderRow['stats']) {
  const { t } = useTranslation();
  return (
    <>
      <span className={styles.statSuccess} title={t('stats.success')}>
        <IconCheck size={12} /> {success}
      </span>
      <span className={styles.statFailure} title={t('stats.failure')}>
        <IconX size={12} /> {failure}
      </span>
    </>
  );
}

function GroupRow({
  members,
  theme,
  expanded,
  onExpand,
}: {
  members: ProviderRow[];
  theme: string;
  expanded: boolean;
  onExpand: () => void;
}) {
  const { t } = useTranslation();
  const first = members[0];
  const endpoint = first.baseUrl || t('client_access.default_endpoint');
  const labels = [...new Set(members.map((row) => row.label).filter(Boolean))].join(' · ');
  const priorities = members.map((row) => row.priority ?? 0);
  const min = Math.min(...priorities);
  const max = Math.max(...priorities);
  const enabled = members.filter((row) => row.enabled).length;
  const success = members.reduce((sum, row) => sum + row.stats.success, 0);
  const failure = members.reduce((sum, row) => sum + row.stats.failure, 0);
  const action = t(expanded ? 'common.collapse' : 'common.expand');
  return (
    <div role="row" className={`${styles.row} ${styles.groupRow}`} onClick={onExpand}>
      <KindCell kind={first.kind} theme={theme} />
      <div role="cell" className={styles.identityMain}>
        <span className={styles.groupCount}>
          {t('ai_providers.group_count', { count: members.length })}
        </span>
        <span className={styles.identityLabel} title={labels}>
          {labels}
        </span>
      </div>
      <div role="cell" className={styles.cellUrl} title={endpoint}>
        {endpoint}
      </div>
      <div role="cell" className={styles.cellModels}>
        <span className={styles.cellCaption}>{t('ai_providers.table_col_models')}</span>
        {new Set(members.flatMap((row) => row.modelNames)).size}
      </div>
      <div role="cell" className={styles.cellPriority}>
        <span className={styles.cellCaption}>{t('common.priority')}</span>
        {min !== max ? `${min}–${max}` : members.some((row) => row.priority != null) ? min : '—'}
      </div>
      <div role="cell" className={styles.cellRecent}>
        {success + failure > 0 ? (
          <RequestCounts success={success} failure={failure} />
        ) : (
          <span className={styles.noRecent}>{t('status_bar.no_requests')}</span>
        )}
      </div>
      <div role="cell" className={styles.cellToggle}>
        <span className={styles.cellCaption}>{t('ai_providers.config_toggle_label')}</span>
        {enabled}/{members.length}
      </div>
      <div role="cell" className={styles.cellActions} onClick={stopPropagation}>
        <button
          type="button"
          onClick={onExpand}
          className={styles.groupAction}
          aria-expanded={expanded}
          aria-label={`${action} ${PROVIDER_KIND_LABELS[first.kind]} ${endpoint}`}
        >
          {action}
          {expanded ? <IconChevronDown size={14} /> : <IconChevronRight size={14} />}
        </button>
      </div>
    </div>
  );
}

export function ProviderTable({
  rows,
  cooling,
  loading,
  actionsDisabled,
  toggleDisabled,
  resolvedTheme,
  emptyState,
  onShowDetail,
  onEdit,
  onDuplicate,
  onDelete,
  onToggle,
  onPriorityChange,
  onPelicanTest,
}: ProviderTableProps) {
  const { t } = useTranslation();

  const [expandedGroups, setExpandedGroups] = useState(() => new Set<string>());
  const toggleGroup = (key: string) => {
    setExpandedGroups((previous) => {
      const next = new Set(previous);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  if (loading && rows.length === 0) {
    return <div className="hint">{t('common.loading')}</div>;
  }

  if (rows.length === 0) {
    return <>{emptyState}</>;
  }

  const displayRows = rows.flatMap<ProviderGroup | { row: ProviderRow; nested: boolean }>(
    (item) => {
      if (!('members' in item)) return [{ row: item, nested: false }];
      if (!expandedGroups.has(item.key)) return [item];
      return [item, ...item.members.map((row) => ({ row, nested: true }))];
    }
  );

  const handleRowKeyDown = (event: KeyboardEvent<HTMLDivElement>, row: ProviderRow) => {
    if (event.target !== event.currentTarget) return;
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      onShowDetail(row);
    }
  };

  return (
    <div className={styles.table} role="table" aria-label={t('ai_providers.table_aria_label')}>
      <div className={`${styles.headerRow}`} role="row">
        <span role="columnheader">{t('ai_providers.table_col_type')}</span>
        <span role="columnheader">{t('ai_providers.table_col_identity')}</span>
        <span role="columnheader">{t('common.base_url')}</span>
        <span role="columnheader" className={styles.cellModelsHeader}>
          {t('ai_providers.table_col_models')}
        </span>
        <span role="columnheader" className={styles.cellPriorityHeader}>
          {t('common.priority')}
        </span>
        <span role="columnheader" className={styles.cellRecentHeader}>
          {t('ai_providers.table_col_recent')}
        </span>
        <span role="columnheader">{t('ai_providers.config_toggle_label')}</span>
        <span role="columnheader" className={styles.cellActionsHeader}>
          {t('ai_providers.table_col_actions')}
        </span>
      </div>

      {displayRows.map((item) => {
        if ('members' in item) {
          return (
            <GroupRow
              key={item.key}
              members={item.members}
              theme={resolvedTheme}
              expanded={expandedGroups.has(item.key)}
              onExpand={() => toggleGroup(item.key)}
            />
          );
        }
        const { row, nested } = item;
        const kindLabel = PROVIDER_KIND_LABELS[row.kind];
        return (
          <div
            key={row.key}
            role="row"
            tabIndex={0}
            className={`${styles.row} ${row.enabled ? '' : styles.rowDisabled} ${nested ? styles.groupMember : ''}`}
            onClick={() => onShowDetail(row)}
            onKeyDown={(event) => handleRowKeyDown(event, row)}
            aria-label={`${kindLabel} ${row.label}`}
          >
            <KindCell kind={row.kind} theme={resolvedTheme} />

            <div className={styles.cellIdentity} role="cell">
              <div className={styles.identityMain}>
                <span className={styles.identityLabel} title={row.label}>
                  {row.label}
                </span>
                {nested && row.kind !== 'openai' && row.raw.name && (
                  <span className={styles.identityMeta}>{maskApiKey(row.raw.apiKey)}</span>
                )}
                {row.kind === 'openai' && (
                  <span className={styles.identityMeta}>
                    {t('ai_providers.openai_keys_count')}: {row.keyCount}
                  </span>
                )}
              </div>
              <CoolingCredentials provider={row.raw} cooling={cooling} disabled={actionsDisabled} />
              {row.disabledReason && (
                <span className={styles.disabledReason} title={row.disabledReason}>
                  {row.disabledReason}
                </span>
              )}
            </div>

            <div className={styles.cellUrl} role="cell" title={row.baseUrl || undefined}>
              {row.baseUrl || '—'}
            </div>

            <div className={`${styles.cellModels} ${styles.cellNumeric}`} role="cell">
              <span className={styles.cellCaption}>{t('ai_providers.table_col_models')}</span>
              {row.modelCount}
            </div>

            <div className={`${styles.cellPriority} ${styles.cellNumeric}`} role="cell">
              <span className={styles.cellCaption}>{t('common.priority')}</span>
              <PriorityControl
                key={`${row.key}:${row.priority ?? 'unset'}`}
                row={row}
                disabled={actionsDisabled}
                editLabel={t('ai_providers.priority_edit')}
                hintTitle={t('ai_providers.priority_hint')}
                onPriorityChange={onPriorityChange}
              />
            </div>

            <div className={styles.cellRecent} role="cell">
              {row.stats.success + row.stats.failure > 0 ? (
                <>
                  <RequestCounts {...row.stats} />
                  <div className={styles.recentBarWrap}>
                    <ProviderStatusBar statusData={row.statusData} />
                  </div>
                </>
              ) : (
                <span className={styles.noRecent}>{t('status_bar.no_requests')}</span>
              )}
            </div>

            <div className={styles.cellToggle} role="cell" onClick={stopPropagation}>
              <ToggleSwitch
                ariaLabel={t('ai_providers.config_toggle_label')}
                checked={row.enabled}
                disabled={toggleDisabled}
                onChange={(value) => onToggle(row, value)}
              />
            </div>

            <div className={styles.cellActions} role="cell" onClick={stopPropagation}>
              {onPelicanTest && (
                <Button
                  variant="secondary"
                  size="xs"
                  iconOnly
                  onClick={() => onPelicanTest(row)}
                  disabled={actionsDisabled}
                  aria-label={t('ai_providers.pelican_button')}
                  title={t('ai_providers.pelican_button')}
                >
                  <IconFlask size={14} />
                </Button>
              )}
              <Button
                variant="secondary"
                size="xs"
                iconOnly
                onClick={() => onEdit(row)}
                disabled={actionsDisabled}
                aria-label={t('common.edit')}
                title={t('common.edit')}
              >
                <IconPencil size={14} />
              </Button>
              {onDuplicate && (
                <Button
                  variant="secondary"
                  size="xs"
                  iconOnly
                  onClick={() => onDuplicate(row)}
                  disabled={actionsDisabled}
                  aria-label={t('ai_providers.duplicate')}
                  title={t('ai_providers.duplicate')}
                >
                  <IconCopy size={14} />
                </Button>
              )}
              <Button
                variant="danger"
                size="xs"
                iconOnly
                onClick={() => onDelete(row)}
                disabled={actionsDisabled}
                aria-label={t('common.delete')}
                title={t('common.delete')}
              >
                <IconTrash2 size={14} />
              </Button>
              <Button
                variant="secondary"
                size="xs"
                iconOnly
                onClick={() => onShowDetail(row)}
                disabled={actionsDisabled}
                aria-label={t('ai_providers.detail_button')}
                title={t('ai_providers.detail_button')}
              >
                <IconEye size={14} />
              </Button>
            </div>
          </div>
        );
      })}
    </div>
  );
}

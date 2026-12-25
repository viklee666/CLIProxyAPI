import { Fragment, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useAppendedInput } from '@/hooks/useAppendedInput';
import { Button } from './Button';
import { IconSlidersHorizontal, IconX } from './icons';
import { ToggleSwitch } from './ToggleSwitch';
import type { ModelEntry } from './modelInputListUtils';
import styles from './ModelInputList.module.scss';

interface ModelInputListProps {
  entries: ModelEntry[];
  onChange: (entries: ModelEntry[]) => void;
  addLabel?: string;
  disabled?: boolean;
  namePlaceholder?: string;
  aliasPlaceholder?: string;
  hideAddButton?: boolean;
  onAdd?: () => void;
  className?: string;
  rowClassName?: string;
  inputClassName?: string;
  removeButtonClassName?: string;
  removeButtonTitle?: string;
  removeButtonAriaLabel?: string;
  compact?: boolean;
  showForceMapping?: boolean;
  showModalities?: boolean;
  showImage?: boolean;
  showThinking?: boolean;
  forceMappingLabel?: string;
  imageLabel?: string;
  inputModalitiesPlaceholder?: string;
  outputModalitiesPlaceholder?: string;
  thinkingPlaceholder?: string;
}

const parseModalities = (value: string) =>
  value
    .split(/[\n,]+/)
    .map((item) => item.trim())
    .filter(Boolean);

export function ModelInputList({
  entries,
  onChange,
  addLabel,
  disabled = false,
  namePlaceholder = 'model-name',
  aliasPlaceholder = 'alias (optional)',
  hideAddButton = false,
  onAdd,
  className = '',
  rowClassName = '',
  inputClassName = '',
  removeButtonClassName = '',
  removeButtonTitle = 'Remove',
  removeButtonAriaLabel = 'Remove',
  compact = false,
  showForceMapping = false,
  showModalities = false,
  showImage = false,
  showThinking = false,
  forceMappingLabel = 'Rewrite response model',
  imageLabel = 'Image model',
  inputModalitiesPlaceholder = 'Input modalities: text, image',
  outputModalitiesPlaceholder = 'Output modalities: text, image',
  thinkingPlaceholder = 'Thinking JSON',
}: ModelInputListProps) {
  const { t } = useTranslation();
  const [search, setSearch] = useState('');
  const [editing, setEditing] = useState<number | null>(null);
  const [expanded, setExpanded] = useState<number | null>(null);
  const currentEntries = entries.length ? entries : [{ name: '', alias: '' }];
  const lastNameInput = useAppendedInput(currentEntries.length);
  const hasOptions = showForceMapping || showModalities || showImage || showThinking;
  const query = search.trim().toLowerCase();
  // Keep original indices for all edits, including rows that stop matching while typing.
  const visible = currentEntries
    .map((entry, index) => ({ entry, index }))
    .filter(
      ({ entry, index }) =>
        !query ||
        index === editing ||
        (!entry.name && !entry.alias) ||
        entry.name.toLowerCase().includes(query) ||
        entry.alias.toLowerCase().includes(query)
    );
  const containerClassName = ['header-input-list', className].filter(Boolean).join(' ');
  const inputClassNames = ['input', inputClassName].filter(Boolean).join(' ');
  const rowClassNames = ['header-input-row', rowClassName].filter(Boolean).join(' ');

  const updateEntry = (index: number, field: 'name' | 'alias', value: string) => {
    const next = currentEntries.map((entry, idx) =>
      idx === index ? { ...entry, [field]: value } : entry
    );
    onChange(next);
  };

  const updateAdvancedEntry = (index: number, patch: Partial<ModelEntry>) => {
    const next = currentEntries.map((entry, idx) =>
      idx === index ? { ...entry, ...patch } : entry
    );
    onChange(next);
  };

  const addEntry = () => {
    if (onAdd) {
      onAdd();
    } else {
      onChange([...currentEntries, { name: '', alias: '' }]);
    }
  };

  const removeEntry = (index: number) => {
    const next = currentEntries.filter((_, idx) => idx !== index);
    setEditing(null);
    setExpanded(null);
    onChange(next.length ? next : [{ name: '', alias: '' }]);
  };

  return (
    <div className={containerClassName}>
      {compact && (currentEntries.length >= 8 || search) && (
        <input
          type="search"
          className="input"
          aria-label={t('ai_providers.editor.filter_models')}
          placeholder={t('ai_providers.editor.filter_models')}
          value={search}
          onChange={(event) => {
            setEditing(null);
            setSearch(event.target.value);
          }}
        />
      )}
      {!visible.length && <div className="hint">{t('ai_providers.editor.no_matches')}</div>}
      {visible.map(({ entry, index }) => (
        <Fragment key={index}>
          <div className={rowClassNames} onFocus={query ? () => setEditing(index) : undefined}>
            <input
              className={inputClassNames}
              ref={compact && index === currentEntries.length - 1 ? lastNameInput : undefined}
              aria-label={namePlaceholder}
              placeholder={namePlaceholder}
              value={entry.name}
              onChange={(e) => updateEntry(index, 'name', e.target.value)}
              disabled={disabled}
            />
            <span className="header-separator">→</span>
            <input
              className={inputClassNames}
              aria-label={aliasPlaceholder}
              placeholder={aliasPlaceholder}
              value={entry.alias}
              onChange={(e) => updateEntry(index, 'alias', e.target.value)}
              disabled={disabled}
            />
            <div className={styles.actions}>
              {compact && hasOptions && (
                <button
                  type="button"
                  className={styles.optionsButton}
                  data-configured={Boolean(
                    entry.forceMapping ||
                    entry.image ||
                    entry.inputModalities?.length ||
                    entry.outputModalities?.length ||
                    entry.thinking
                  )}
                  aria-expanded={expanded === index}
                  title={t('ai_providers.editor.model_options')}
                  aria-label={`${t('ai_providers.editor.model_options')} ${entry.name || index + 1}`}
                  onClick={() => setExpanded(expanded === index ? null : index)}
                >
                  <IconSlidersHorizontal size={16} aria-hidden />
                </button>
              )}
              <Button
                variant="ghost"
                size="xs"
                iconOnly
                onClick={() => removeEntry(index)}
                disabled={disabled || currentEntries.length <= 1}
                className={removeButtonClassName}
                title={removeButtonTitle}
                aria-label={removeButtonAriaLabel}
              >
                <IconX size={14} />
              </Button>
            </div>
          </div>
          {hasOptions && (!compact || expanded === index) && (
            <div className={styles.advancedRow}>
              {showForceMapping && (
                <ToggleSwitch
                  label={forceMappingLabel}
                  labelPosition="left"
                  checked={Boolean(entry.forceMapping)}
                  onChange={(forceMapping) => updateAdvancedEntry(index, { forceMapping })}
                  disabled={disabled}
                />
              )}
              {showImage && (
                <ToggleSwitch
                  label={imageLabel}
                  labelPosition="left"
                  checked={Boolean(entry.image)}
                  onChange={(image) => updateAdvancedEntry(index, { image })}
                  disabled={disabled}
                />
              )}
              {showModalities && (
                <>
                  <input
                    className={inputClassNames}
                    placeholder={inputModalitiesPlaceholder}
                    value={entry.inputModalitiesDraft ?? (entry.inputModalities ?? []).join(', ')}
                    aria-label={inputModalitiesPlaceholder}
                    onChange={(event) => {
                      const inputModalitiesDraft = event.target.value;
                      updateAdvancedEntry(index, {
                        inputModalitiesDraft,
                        inputModalities: parseModalities(inputModalitiesDraft),
                      });
                    }}
                    disabled={disabled}
                  />
                  <input
                    className={inputClassNames}
                    placeholder={outputModalitiesPlaceholder}
                    value={entry.outputModalitiesDraft ?? (entry.outputModalities ?? []).join(', ')}
                    aria-label={outputModalitiesPlaceholder}
                    onChange={(event) => {
                      const outputModalitiesDraft = event.target.value;
                      updateAdvancedEntry(index, {
                        outputModalitiesDraft,
                        outputModalities: parseModalities(outputModalitiesDraft),
                      });
                    }}
                    disabled={disabled}
                  />
                </>
              )}
              {showThinking && (
                <textarea
                  className={inputClassNames}
                  placeholder={thinkingPlaceholder}
                  value={
                    entry.thinkingDraft ?? (entry.thinking ? JSON.stringify(entry.thinking) : '')
                  }
                  aria-label={thinkingPlaceholder}
                  onChange={(event) => {
                    const thinkingDraft = event.target.value;
                    let thinking = entry.thinking;
                    const trimmed = thinkingDraft.trim();
                    if (!trimmed) {
                      thinking = undefined;
                    } else {
                      try {
                        const parsed: unknown = JSON.parse(trimmed);
                        thinking =
                          parsed && typeof parsed === 'object' && !Array.isArray(parsed)
                            ? (parsed as Record<string, unknown>)
                            : undefined;
                      } catch {
                        // Preserve the draft so the page can report a validation error on save.
                      }
                    }
                    updateAdvancedEntry(index, { thinkingDraft, thinking });
                  }}
                  disabled={disabled}
                  rows={2}
                />
              )}
            </div>
          )}
        </Fragment>
      ))}
      {!hideAddButton && addLabel && (
        <Button
          variant="secondary"
          size="xs"
          onClick={addEntry}
          disabled={disabled}
          className="align-start"
        >
          {addLabel}
        </Button>
      )}
    </div>
  );
}

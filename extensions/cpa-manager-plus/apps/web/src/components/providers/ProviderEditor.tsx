import { Children, useId, useRef, useState, type ReactElement, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { SegmentedTabs } from '@/components/ui/SegmentedTabs';
import { IconKey, IconModelCluster, IconSettings, IconShield } from '@/components/ui/icons';
import { parseRequestScopedErrors } from '@/features/aiProviders/requestScopedErrors';
import type { ApiKeyEntry, RequestLimits } from '@/types';
import { validErrorPolicy } from './credentialErrorPolicy';
import { validRequestLimits } from './requestLimits';
import styles from './ProviderEditor.module.scss';

const tabs = [
  { id: 'connection', icon: IconKey },
  { id: 'models', icon: IconModelCluster },
  { id: 'policies', icon: IconShield },
  { id: 'advanced', icon: IconSettings },
] as const;

type Tab = (typeof tabs)[number]['id'];

type SectionProps = {
  tab: Tab;
  title?: string;
  paired?: boolean;
  children: ReactNode;
};

export function ProviderSection({ title, paired, children }: SectionProps) {
  return (
    <div className={paired ? styles.paired : styles.section}>
      {title && <h3>{title}</h3>}
      {children}
    </div>
  );
}

type ProviderEditorProps = {
  form: RequestLimits & { requestScopedErrorsText?: string; apiKeyEntries?: ApiKeyEntry[] };
  models: { name: string }[];
  modelsRequired?: boolean;
  children: ReactElement<SectionProps>[];
};

export function ProviderEditor({ form, models, modelsRequired, children }: ProviderEditorProps) {
  const { t } = useTranslation();
  const idBase = useId();
  const root = useRef<HTMLDivElement>(null);
  const navigation = useRef<HTMLDivElement>(null);
  const [activeTab, setActiveTab] = useState<Tab>('connection');
  const modelCount = models.filter((entry) => entry.name.trim()).length;
  const invalid = {
    connection: form.apiKeyEntries?.some((key) => !validErrorPolicy(key.errorPolicy)),
    models: modelsRequired && !modelCount,
    policies:
      !validRequestLimits(form) ||
      (form.requestScopedErrorsText &&
        parseRequestScopedErrors(form.requestScopedErrorsText).error),
    advanced: false,
  };

  const changeTab = (tab: Tab) => {
    setActiveTab(tab);
    const editor = root.current;
    const nav = navigation.current;
    if (editor && nav && editor.getBoundingClientRect().top < nav.getBoundingClientRect().top) {
      editor.scrollIntoView({ block: 'start' });
    }
  };

  return (
    <div ref={root} className={styles.editor}>
      <div ref={navigation} className={styles.navigation}>
        <SegmentedTabs
          idBase={idBase}
          className={styles.tabs}
          fullWidth
          equalWidth
          ariaLabel={t('ai_providers.editor.label')}
          activeTab={activeTab}
          onChange={changeTab}
          items={tabs.map(({ id, icon: Icon }) => ({
            id,
            label: (
              <span className={styles.tabLabel}>
                <Icon size={16} aria-hidden />
                {t(`ai_providers.editor.${id}`)}
                {id === 'models' && modelCount > 0 && (
                  <span className={styles.count}>{modelCount}</span>
                )}
                {invalid[id] && (
                  <span
                    className={styles.invalid}
                    aria-label={t('ai_providers.editor.invalid')}
                    role="img"
                  >
                    !
                  </span>
                )}
              </span>
            ),
          }))}
        />
      </div>
      {/* Keep every panel mounted so drafts and expanded rows survive tab changes. */}
      {tabs.map(({ id }) => (
        <div
          key={id}
          role="tabpanel"
          aria-labelledby={`${idBase}-${id}`}
          hidden={activeTab !== id}
          className={styles.panel}
        >
          {Children.map(children, (section) => (section.props.tab === id ? section : null))}
        </div>
      ))}
    </div>
  );
}

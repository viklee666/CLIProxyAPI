import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/Button';
import { candyPrompt, pelicanBenchmarks, pelicanPrompt } from './pelicanTest';
import styles from './PelicanTestDrawer.module.scss';

type Question = { id: string; name: string; prompt: string };
const storageKey = 'cpa:model-comparison:questions:v1';
const builtins = ['animation', 'candy'] as const;

function loadQuestions(): Question[] {
  const data: unknown = JSON.parse(localStorage.getItem(storageKey) ?? '[]');
  if (
    !Array.isArray(data) ||
    !data.every(
      (item) =>
        item &&
        typeof item.id === 'string' &&
        typeof item.name === 'string' &&
        typeof item.prompt === 'string'
    )
  )
    throw new Error('Invalid question library');
  return data;
}

export function QuestionEditor({
  prompt,
  onChange,
  disabled,
}: {
  prompt: string;
  onChange: (prompt: string) => void;
  disabled: boolean;
}) {
  const { t } = useTranslation();
  const [initial] = useState(() => {
    try {
      return { items: loadQuestions(), message: '' };
    } catch {
      return { items: [], message: 'storage_error' };
    }
  });
  const [items, setItems] = useState<Question[]>(initial.items);
  const [id, setId] = useState('animation');
  const [name, setName] = useState('');
  const [message, setMessage] = useState(initial.message);
  const builtin = id === 'animation' || id === 'candy';
  const saved = items.find((item) => item.id === id);
  const dirty =
    (saved?.prompt ?? (builtin ? pelicanBenchmarks[id] : '')) !== prompt || (saved?.name ?? '') !== name;

  useEffect(() => {
    onChange(initial.items.find((item) => item.id === 'animation')?.prompt ?? pelicanPrompt);
  }, [initial, onChange]);

  const select = (key: string, library = items) => {
    const item = library.find((entry) => entry.id === key);
    setMessage('');
    setId(key);
    setName(item?.name ?? '');
    onChange(item?.prompt ?? (key === 'animation' ? pelicanPrompt : key === 'candy' ? candyPrompt : ''));
  };
  const persist = (remove = false) => {
    try {
      const library = loadQuestions();
      const key = id === 'custom' ? `q-${Date.now()}` : id;
      const next = library.filter((entry) => entry.id !== key);
      if (!remove) next.push({ id: key, name: name.trim(), prompt });
      localStorage.setItem(storageKey, JSON.stringify(next));
      setItems(next);
      select(remove && !builtin ? 'animation' : key, next);
      setMessage('saved');
    } catch {
      setMessage('storage_error');
    }
  };

  return (
    <>
      <label className={styles.prompt}>
        <span>{t('ai_providers.pelican_benchmark')}</span>
        <select
          aria-label={t('ai_providers.pelican_benchmark')}
          value={id}
          disabled={disabled}
          onChange={(event) => select(event.target.value)}
        >
          {builtins.map((key) => (
            <option key={key} value={key}>
              {t(`ai_providers.pelican_benchmark_${key}`)}
            </option>
          ))}
          {items
            .filter((item) => item.id.startsWith('q-'))
            .map((item) => (
              <option key={item.id} value={item.id}>
                {item.name}
              </option>
            ))}
          <option value="custom">{t('ai_providers.pelican_benchmark_custom')}</option>
        </select>
      </label>
      {!builtin && (
        <label className={styles.prompt}>
          {t('questions.name')}
          <input
            value={name}
            maxLength={100}
            disabled={disabled}
            onChange={(e) => {
              setName(e.target.value);
              setMessage('');
            }}
          />
        </label>
      )}
      <label className={styles.prompt}>
        <span>{t('ai_providers.pelican_prompt')}</span>
        <textarea
          aria-label={t('ai_providers.pelican_prompt')}
          value={prompt}
          placeholder={t('ai_providers.pelican_custom_placeholder')}
          maxLength={100000}
          rows={id === 'candy' ? 14 : 4}
          disabled={disabled}
          onChange={(e) => {
            onChange(e.target.value);
            setMessage('');
          }}
        />
      </label>
      <div className={styles.actions}>
        <Button variant="secondary" size="sm" disabled={disabled} onClick={() => select('custom')}>
          {t('questions.add')}
        </Button>
        <Button
          size="sm"
          disabled={disabled || !dirty || !prompt.trim() || (!builtin && !name.trim())}
          onClick={() => persist()}
        >
          {t('questions.save')}
        </Button>
        {saved && (
          <Button
            variant="secondary"
            size="sm"
            disabled={disabled}
            onClick={() => {
              if (window.confirm(t(builtin ? 'questions.restore' : 'questions.delete'))) persist(true);
            }}
          >
            {t(builtin ? 'common.reset' : 'common.delete')}
          </Button>
        )}
        <small className={message === 'storage_error' ? styles.error : styles.status} aria-live="polite">
          {t(`questions.${message || 'local'}`)}
        </small>
      </div>
    </>
  );
}

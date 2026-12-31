import { act } from 'react';
import { create, type ReactTestInstance, type ReactTestRenderer } from 'react-test-renderer';
import { describe, expect, it, vi } from 'vitest';
import { Button } from '@/components/ui/Button';
import { ToggleSwitch } from '@/components/ui/ToggleSwitch';
import type { ProviderKeyConfig } from '@/types';
import { buildRecentRequestCompositeKey } from '@/utils/recentRequests';
import { ProviderStatusBar } from '../ProviderStatusBar';
import type { ProviderRecentUsageMap } from '../utils';
import { buildProviderRows, type ProviderRow } from './rowData';
import { filterAndSortProviderRows } from './sort';
import { groupProviderRows, type ProviderTableItem } from './group';
import { ProviderTable } from './ProviderTable';

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string) => key,
  }),
}));

const emptyInput = {
  gemini: [],
  codex: [],
  claude: [],
  vertex: [],
  openai: [],
  usageByProvider: new Map() as ProviderRecentUsageMap,
};

const getRows = (renderer: ReactTestRenderer) =>
  renderer.root.findAll(
    (node) => node.type === 'div' && node.props.role === 'row' && node.props.tabIndex === 0
  );

const getText = (node: ReactTestInstance): string =>
  node.children.map((child) => (typeof child === 'string' ? child : getText(child))).join('');

const clickButton = (button: ReactTestInstance) => {
  const onClick = button.props.onClick as (() => void) | undefined;
  if (!onClick) throw new Error('Button click handler not found');

  act(() => {
    onClick();
  });
};

const toggleSwitch = (toggle: ReactTestInstance, value: boolean) => {
  const onChange = toggle.props.onChange as ((value: boolean) => void) | undefined;
  if (!onChange) throw new Error('Toggle change handler not found');

  act(() => {
    onChange(value);
  });
};

const changeInput = (input: ReactTestInstance, value: string) => {
  const onChange = input.props.onChange as
    | ((event: { target: { value: string } }) => void)
    | undefined;
  if (!onChange) throw new Error('Input change handler not found');

  act(() => {
    onChange({ target: { value } });
  });
};

const blurInput = (input: ReactTestInstance) => {
  const onBlur = input.props.onBlur as (() => void) | undefined;
  if (!onBlur) throw new Error('Input blur handler not found');

  act(() => {
    onBlur();
  });
};

const keyDownInput = (input: ReactTestInstance, key: string) => {
  const onKeyDown = input.props.onKeyDown as
    | ((event: {
        key: string;
        preventDefault: () => void;
        currentTarget: { blur: () => void };
      }) => void)
    | undefined;
  const onBlur = input.props.onBlur as (() => void) | undefined;
  if (!onKeyDown || !onBlur) throw new Error('Input keyboard handlers not found');

  act(() => {
    onKeyDown({
      key,
      preventDefault: vi.fn(),
      currentTarget: {
        blur: onBlur,
      },
    });
  });
};

const getPriorityEditTrigger = (row: ReactTestInstance) => {
  const trigger = row
    .findAll((node) => node.type === 'button')
    .find(
      (button) =>
        button.props.type === 'button' &&
        button.props['aria-label'] === 'ai_providers.priority_edit'
    );
  if (!trigger) throw new Error('Priority edit trigger not found');
  return trigger;
};

const getPriorityInput = (row: ReactTestInstance) => {
  const input = getPriorityInputs(row)[0];
  if (!input) throw new Error('Priority input not found');
  return input;
};

const getPriorityInputs = (row: ReactTestInstance) =>
  row
    .findAll((node) => node.type === 'input')
    .filter((node) => node.props['aria-label'] === 'ai_providers.priority_edit');

const openPriorityEditor = (renderer: ReactTestRenderer, rowIndex = 0) => {
  clickButton(getPriorityEditTrigger(getRows(renderer)[rowIndex]));
  return getPriorityInput(getRows(renderer)[rowIndex]);
};

describe('ProviderTable', () => {
  it('uses the original enable switch for a runtime-disabled credential and displays its HTTP code', () => {
    const rows = buildProviderRows({
      ...emptyInput,
      codex: [{
        apiKey: 'disabled-by-error',
        credentialStatus: { id: 'codex:disabled', disabled: true, statusMessage: 'automatically disabled after HTTP 503' },
      }],
    });
    const onToggle = vi.fn();
    const renderer = renderTable(rows, { onToggle });
    const row = getRows(renderer)[0];
    const toggle = row.findByType(ToggleSwitch);
    expect(toggle.props.checked).toBe(false);
    expect(getText(row)).toContain('HTTP 503');
    toggleSwitch(toggle, true);
    expect(onToggle).toHaveBeenCalledWith(rows[0], true);
  });

  const codexConfigs: ProviderKeyConfig[] = [
    { apiKey: 'low-key', baseUrl: 'https://low.example.com/v1', priority: 1 },
    {
      apiKey: 'disabled-key',
      baseUrl: 'https://disabled.example.com/v1',
      priority: 99,
      excludedModels: ['*'],
    },
    { apiKey: 'high-key', baseUrl: 'https://high.example.com/v1', priority: 9 },
    { apiKey: 'unset-key', baseUrl: 'https://unset.example.com/v1' },
  ];

  const renderTable = (
    rows: ProviderTableItem[],
    handlers: {
      onDuplicate?: (row: ProviderRow) => void;
      onShowDetail?: (row: ProviderRow) => void;
      onEdit?: (row: ProviderRow) => void;
      onDelete?: (row: ProviderRow) => void;
      onToggle?: (row: ProviderRow, enabled: boolean) => void;
      onPriorityChange?: (row: ProviderRow, priority: number) => void;
    } = {},
    options: {
      actionsDisabled?: boolean;
      toggleDisabled?: boolean;
    } = {}
  ) => {
    let renderer!: ReactTestRenderer;
    act(() => {
      renderer = create(
        <ProviderTable
          rows={rows}
          loading={false}
          actionsDisabled={options.actionsDisabled ?? false}
          toggleDisabled={options.toggleDisabled ?? false}
          resolvedTheme="light"
          emptyState={<div>empty</div>}
          onShowDetail={handlers.onShowDetail ?? (() => {})}
          onEdit={handlers.onEdit ?? (() => {})}
          onDuplicate={handlers.onDuplicate}
          onDelete={handlers.onDelete ?? (() => {})}
          onToggle={handlers.onToggle ?? (() => {})}
          onPriorityChange={handlers.onPriorityChange ?? (() => {})}
        />
      );
    });
    return renderer;
  };

  it('collapses non-adjacent matches without combining their actions or settings', () => {
    const baseUrl = 'https://same.test/v1';
    const rows = buildProviderRows({
      ...emptyInput,
      codex: [
        { name: 'A', apiKey: 'first-secret-key', baseUrl, priority: 1, excludedModels: ['*'] },
        { name: 'B', apiKey: 'other', baseUrl: 'https://other.test', priority: 5 },
        { name: 'C', apiKey: 'third-secret-key', baseUrl: 'https://SAME.test/v1/', priority: 9 },
      ],
    });
    const sorted = filterAndSortProviderRows(rows);
    const items = groupProviderRows(sorted);
    expect(items).toEqual([{ key: expect.any(String), members: [rows[2], rows[0]] }, rows[1]]);
    const onDuplicate = vi.fn();
    const onToggle = vi.fn();
    const renderer = renderTable(items, { onDuplicate, onToggle });
    const groupButton = (expanded: boolean) => renderer.root.findByProps({ 'aria-expanded': expanded });
    expect(getRows(renderer)).toHaveLength(1);
    expect(getText(renderer.root)).toContain('1/2');
    expect(getText(renderer.root)).toContain('1–9');
    clickButton(groupButton(false));
    const children = getRows(renderer);
    expect(children).toHaveLength(3);
    expect(getText(renderer.root)).not.toContain('secret-key');
    clickButton(children[0].findByProps({ 'aria-label': 'ai_providers.duplicate' }));
    expect(onDuplicate).toHaveBeenCalledWith(rows[2]);
    toggleSwitch(children[1].findByType(ToggleSwitch), true);
    expect(onToggle).toHaveBeenCalledWith(rows[0], true);
    clickButton(groupButton(true));
    expect(getRows(renderer)).toHaveLength(1);
  });

  it('keeps endpoints, protocols and OpenAI providers separate and groups only filtered rows', () => {
    const baseUrl = 'https://same.test/Path';
    const rows = buildProviderRows({
      ...emptyInput,
      gemini: [{ apiKey: 'a' }, { apiKey: 'b' }],
      interactions: [{ apiKey: 'i' }],
      decisions: [
        { apiKey: 'd1', baseUrl, protocol: 'openai' },
        { apiKey: 'd2', baseUrl, protocol: 'gemini' },
      ],
      codex: [{ apiKey: 'c1', baseUrl }, { apiKey: 'c2', baseUrl: baseUrl.toLowerCase() }],
      claude: [{ apiKey: 'cl', baseUrl }],
      openai: ['first', 'second'].map((name) => ({ name, baseUrl, apiKeyEntries: [] })),
    });
    expect(groupProviderRows(rows)).toEqual([
      { key: expect.any(String), members: rows.slice(0, 2) },
      ...rows.slice(2),
    ]);
    const filtered = filterAndSortProviderRows(rows, { kind: 'gemini', searchText: 'a' });
    expect(groupProviderRows(filtered)).toEqual([rows[0]]);
  });

  it('keeps sorted row actions mapped to original config indexes', () => {
    const rows = filterAndSortProviderRows(
      buildProviderRows({ ...emptyInput, codex: codexConfigs })
    );
    const onEdit = vi.fn();
    const onToggle = vi.fn();
    const onShowDetail = vi.fn();

    const renderer = renderTable(rows, { onEdit, onToggle, onShowDetail });

    const renderedRows = getRows(renderer);
    expect(renderedRows).toHaveLength(4);

    // Descending priority by default, with disabled rows last.
    expect(getText(renderedRows[0])).toContain('https://high.example.com/v1');
    expect(getText(renderedRows[renderedRows.length - 1])).toContain(
      'https://disabled.example.com/v1'
    );

    const editButton = renderedRows[0]
      .findAllByType(Button)
      .find((button) => button.props['aria-label'] === 'common.edit');
    expect(editButton).toBeTruthy();
    clickButton(editButton!);
    expect(onEdit).toHaveBeenLastCalledWith(
      expect.objectContaining({ kind: 'codex', originalIndex: 2 })
    );

    toggleSwitch(renderedRows[0].findByType(ToggleSwitch), false);
    expect(onToggle).toHaveBeenLastCalledWith(
      expect.objectContaining({ kind: 'codex', originalIndex: 2 }),
      false
    );

    // Clicking a row opens its details.
    act(() => {
      renderedRows[0].props.onClick();
    });
    expect(onShowDetail).toHaveBeenLastCalledWith(
      expect.objectContaining({ kind: 'codex', originalIndex: 2 })
    );
  });

  it('marks disabled rows and renders disabled toggle state', () => {
    const rows = filterAndSortProviderRows(
      buildProviderRows({ ...emptyInput, codex: codexConfigs })
    );
    const renderer = renderTable(rows);

    const lastRow = getRows(renderer)[3];

    const lastToggle = lastRow.findByType(ToggleSwitch);
    expect(lastToggle.props.checked).toBe(false);
  });

  it('shows priority as an edit trigger before entering edit mode', () => {
    const rows = filterAndSortProviderRows(
      buildProviderRows({ ...emptyInput, codex: codexConfigs })
    );
    const renderer = renderTable(rows);

    const firstRow = getRows(renderer)[0];
    const priorityTrigger = getPriorityEditTrigger(firstRow);
    expect(getText(priorityTrigger)).toBe('9');
    expect(getPriorityInputs(firstRow)).toHaveLength(0);

    const priorityInput = openPriorityEditor(renderer);
    expect(priorityInput.props.value).toBe('9');
  });

  it('commits a direct priority edit on blur without opening row detail', () => {
    const rows = filterAndSortProviderRows(
      buildProviderRows({ ...emptyInput, codex: codexConfigs })
    );
    const onPriorityChange = vi.fn();
    const onShowDetail = vi.fn();
    const renderer = renderTable(rows, { onPriorityChange, onShowDetail });

    const priorityInput = openPriorityEditor(renderer);

    changeInput(priorityInput, '42');
    blurInput(priorityInput);

    expect(onPriorityChange).toHaveBeenLastCalledWith(
      expect.objectContaining({ kind: 'codex', originalIndex: 2 }),
      42
    );
    expect(onShowDetail).not.toHaveBeenCalled();
  });

  it('commits a direct priority edit with Enter only once', () => {
    const rows = filterAndSortProviderRows(
      buildProviderRows({ ...emptyInput, codex: codexConfigs })
    );
    const onPriorityChange = vi.fn();
    const renderer = renderTable(rows, { onPriorityChange });

    const priorityInput = openPriorityEditor(renderer);

    changeInput(priorityInput, '12');
    keyDownInput(priorityInput, 'Enter');

    expect(onPriorityChange).toHaveBeenCalledTimes(1);
    expect(onPriorityChange).toHaveBeenLastCalledWith(
      expect.objectContaining({ kind: 'codex', originalIndex: 2 }),
      12
    );
  });

  it('cancels a direct priority edit with Escape without committing on blur', () => {
    const rows = filterAndSortProviderRows(
      buildProviderRows({ ...emptyInput, codex: codexConfigs })
    );
    const onPriorityChange = vi.fn();
    const renderer = renderTable(rows, { onPriorityChange });

    const priorityInput = openPriorityEditor(renderer);

    changeInput(priorityInput, '12');
    keyDownInput(priorityInput, 'Escape');

    const updatedTrigger = getPriorityEditTrigger(getRows(renderer)[0]);
    expect(getText(updatedTrigger)).toBe('9');
    expect(onPriorityChange).not.toHaveBeenCalled();
  });

  it('restores blank or invalid direct priority drafts without committing', () => {
    const rows = filterAndSortProviderRows(
      buildProviderRows({ ...emptyInput, codex: codexConfigs })
    );
    const onPriorityChange = vi.fn();
    const renderer = renderTable(rows, { onPriorityChange });

    let priorityInput = openPriorityEditor(renderer);

    changeInput(priorityInput, '');
    blurInput(priorityInput);
    let priorityTrigger = getPriorityEditTrigger(getRows(renderer)[0]);
    expect(getText(priorityTrigger)).toBe('9');

    priorityInput = openPriorityEditor(renderer);
    changeInput(priorityInput, 'not-a-number');
    blurInput(priorityInput);
    priorityTrigger = getPriorityEditTrigger(getRows(renderer)[0]);
    expect(getText(priorityTrigger)).toBe('9');
    expect(onPriorityChange).not.toHaveBeenCalled();
  });

  it('does not submit unchanged direct priority edits', () => {
    const rows = filterAndSortProviderRows(
      buildProviderRows({ ...emptyInput, codex: codexConfigs })
    );
    const onPriorityChange = vi.fn();
    const renderer = renderTable(rows, { onPriorityChange });

    const priorityInput = openPriorityEditor(renderer);

    changeInput(priorityInput, '9');
    blurInput(priorityInput);

    expect(onPriorityChange).not.toHaveBeenCalled();
  });

  it('disables inline priority controls with the rest of row actions', () => {
    const rows = filterAndSortProviderRows(
      buildProviderRows({ ...emptyInput, codex: codexConfigs })
    );
    const renderer = renderTable(rows, {}, { actionsDisabled: true });

    const firstRow = getRows(renderer)[0];
    const priorityTrigger = getPriorityEditTrigger(firstRow);

    expect(priorityTrigger.props.disabled).toBe(true);
    expect(getPriorityInputs(firstRow)).toHaveLength(0);
  });

  it('renders the provided empty state when there are no rows', () => {
    const renderer = renderTable([]);
    expect(getText(renderer.root as unknown as ReactTestInstance)).toContain('empty');
  });

  it('shows a placeholder instead of the status bar for zero-traffic rows', () => {
    const usageByProvider: ProviderRecentUsageMap = new Map([
      [
        'codex',
        new Map([
          [
            buildRecentRequestCompositeKey('https://high.example.com/v1', 'high-key'),
            { success: 82, failed: 6, recentRequests: [] },
          ],
        ]),
      ],
    ]);
    const rows = filterAndSortProviderRows(
      buildProviderRows({ ...emptyInput, codex: codexConfigs, usageByProvider })
    );
    const renderer = renderTable(rows);

    const renderedRows = getRows(renderer);
    // The active row renders counts and a status bar.
    expect(getText(renderedRows[0])).toContain('82');
    expect(renderedRows[0].findAllByType(ProviderStatusBar)).toHaveLength(1);
    expect(getText(renderedRows[0])).not.toContain('status_bar.no_requests');

    // Idle rows render only the placeholder.
    expect(getText(renderedRows[1])).toContain('status_bar.no_requests');
    expect(renderedRows[1].findAllByType(ProviderStatusBar)).toHaveLength(0);
  });
});

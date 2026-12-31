import type { ProviderRow } from './rowData';

export interface ProviderGroup {
  key: string;
  members: ProviderRow[];
}

export type ProviderTableItem = ProviderRow | ProviderGroup;

function endpointKey(row: ProviderRow): string {
  const protocol = row.kind === 'decisions' ? row.raw.protocol : '';
  const address = row.baseUrl.trim().replace(/\/+$/, '');
  // Hostnames are case-insensitive, but paths can identify different routes.
  const normalized = address.replace(/^https?:\/\/[^/?#@]+(?=[/?#]|$)/i, (host) =>
    host.toLowerCase()
  );
  return `group:${row.kind}:${protocol}:${normalized}`;
}

// Group after filtering/sorting and before pagination. The first matching row
// determines the group's position; member actions still use the original rows.
export function groupProviderRows(rows: ProviderRow[]): ProviderTableItem[] {
  const buckets = new Map<string, ProviderRow[]>();
  for (const row of rows) {
    const key = row.kind === 'openai' ? row.key : endpointKey(row);
    const members = buckets.get(key);
    if (members) members.push(row);
    else buckets.set(key, [row]);
  }
  return Array.from(buckets, ([key, members]) =>
    members.length === 1 ? members[0] : { key, members }
  );
}

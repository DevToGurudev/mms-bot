export type PendingKind = 'field' | 'tz' | 'inactivity' | 'settings';

const PENDING_KINDS: readonly PendingKind[] = ['field', 'tz', 'inactivity', 'settings'];

export function pendingKind(p: { kind?: string } | null | undefined): PendingKind {
  const kind = p?.kind;
  return PENDING_KINDS.includes(kind as PendingKind) ? (kind as PendingKind) : 'field';
}

import { describe, expect, it } from 'vitest';
import { pendingKind } from '../src/pending';

describe('pendingKind', () => {
  it('treats old pending without kind and unknown kinds as field', () => {
    expect(pendingKind(undefined)).toBe('field');
    expect(pendingKind({})).toBe('field');
    expect(pendingKind({ kind: 'nope' })).toBe('field');
  });

  it('keeps known kinds', () => {
    for (const kind of ['field', 'tz', 'inactivity', 'settings']) {
      expect(pendingKind({ kind })).toBe(kind);
    }
  });
});

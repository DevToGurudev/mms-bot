import { describe, expect, it } from 'vitest';
import { cardMidFor, isLatestCard, latestCardMid, withCard } from '../src/cards';

describe('cards', () => {
  it('keeps one card per date and finds the latest card', () => {
    const cards = { '2026-12-28': '10', '2026-12-29': '20' };
    expect(latestCardMid(cards)).toBe(20);
    expect(isLatestCard(cards, 20)).toBe(true);
    expect(isLatestCard(cards, 10)).toBe(false);
    expect(withCard(cards, '2026-12-28', 30)).toEqual({ '2026-12-28': '30', '2026-12-29': '20' });
  });

  it('falls back to legacy card fields only for the same date', () => {
    expect(cardMidFor({}, '2026-12-29', { card_message_id: '15', card_date: '2026-12-29' })).toBe(15);
    expect(cardMidFor({}, '2026-12-28', { card_message_id: '15', card_date: '2026-12-29' })).toBeUndefined();
    expect(latestCardMid(undefined, { card_message_id: '15', card_date: '2026-12-29' })).toBe(15);
  });
});

export type CardMap = Record<string, string>;

interface LegacyCard {
  card_message_id?: string;
  card_date?: string;
}

function positiveMid(raw: string | undefined): number | undefined {
  if (raw === undefined) return undefined;
  const mid = Number(raw);
  return Number.isFinite(mid) && mid > 0 ? mid : undefined;
}

export function latestCardMid(cards: CardMap | undefined, legacy?: LegacyCard): number | undefined {
  const values = cards ? Object.values(cards) : [];
  if (values.length > 0) {
    let latest: number | undefined;
    for (const raw of values) {
      const mid = positiveMid(raw);
      if (mid !== undefined && (latest === undefined || mid > latest)) latest = mid;
    }
    return latest;
  }
  return positiveMid(legacy?.card_message_id);
}

export function cardMidFor(
  cards: CardMap | undefined,
  dateISO: string,
  legacy?: LegacyCard
): number | undefined {
  const fromMap = positiveMid(cards?.[dateISO]);
  if (fromMap !== undefined) return fromMap;
  if (legacy?.card_date === dateISO) return positiveMid(legacy.card_message_id);
  return undefined;
}

export function isLatestCard(cards: CardMap | undefined, mid: number): boolean {
  return latestCardMid(cards) === mid;
}

export function withCard(cards: CardMap | undefined, dateISO: string, mid: number): CardMap {
  return { ...(cards ?? {}), [dateISO]: String(mid) };
}

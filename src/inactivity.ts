import { localDate, parseISODate, zoneOf } from './dates';
import type { PBClient, Link } from './pb';
import { INACTIVITY_PING } from './texts';

export interface PingInput {
  lastFilledDate: string;
  linkedDate: string;
  lastPingDate: string;
  today: string;
  days: number;
}

export function shouldPing(input: PingInput): boolean {
  if (input.days <= 0) return false;
  const reference = input.lastFilledDate || input.linkedDate;
  if (!reference) return false;
  let today: Date;
  let referenceDay: Date;
  try {
    today = parseISODate(input.today);
    referenceDay = parseISODate(reference);
  } catch {
    return false;
  }
  if (Math.floor((today.getTime() - referenceDay.getTime()) / 86_400_000) < input.days) {
    return false;
  }
  if (input.lastPingDate) {
    try {
      const lastPing = parseISODate(input.lastPingDate);
      if (Math.floor((today.getTime() - lastPing.getTime()) / 86_400_000) < input.days) {
        return false;
      }
    } catch {
      return false;
    }
  }
  return true;
}

export function parseInactivityDays(raw: string): number | null {
  const value = raw.trim();
  if (!/^\d+$/.test(value)) return null;
  const days = Number(value);
  return days >= 0 && days <= 365 ? days : null;
}

export function linkedDate(created: string, timeZone: string): string {
  const normalized = created.includes(' ') ? created.replace(' ', 'T') : created;
  const parsed = new Date(normalized);
  if (!Number.isNaN(parsed.getTime())) return localDate(parsed, timeZone);
  return created.slice(0, 10);
}

export async function checkInactivity(
  client: PBClient,
  now: Date,
  send: (chatId: number, text: string) => Promise<void>,
  defaultTZ: string
): Promise<void> {
  const links = await client.listLinks();
  for (const link of links) {
    const tz = zoneOf(link.tz ?? '', defaultTZ);
    const today = localDate(now, tz);
    let lastFilled = '';
    try {
      lastFilled = await client.lastFilledDate(link.user);
    } catch (err) {
      console.error(`inactivity: last filled for ${link.id}:`, err);
      continue;
    }
    if (
      !shouldPing({
        lastFilledDate: lastFilled,
        linkedDate: linkedDate(link.created ?? '', tz),
        lastPingDate: link.last_inactivity_ping ?? '',
        today,
        days: link.inactivity_days ?? 7,
      })
    ) {
      continue;
    }
    const chatId = Number(link.telegram_id);
    if (!Number.isFinite(chatId)) {
      console.error(`inactivity: bad telegram id "${link.telegram_id}"`);
      continue;
    }
    try {
      await send(chatId, INACTIVITY_PING);
    } catch (err) {
      console.error(`inactivity: send to ${chatId}:`, err);
    }
    try {
      await client.updateLink(link.id, { last_inactivity_ping: today });
    } catch (err) {
      console.error(`inactivity: record ping ${link.id}:`, err);
    }
  }
}

export const msgInactivity = INACTIVITY_PING;

export type { Link };

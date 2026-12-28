import { parseZone } from './config';

export function localDate(now: Date, timeZone: string): string {
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone: safeZone(timeZone),
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).formatToParts(now);
  const get = (type: string) => parts.find((p) => p.type === type)?.value ?? '';
  return `${get('year')}-${get('month')}-${get('day')}`;
}

export function localTime(now: Date, timeZone: string): string {
  const parts = new Intl.DateTimeFormat('en-GB', {
    timeZone: safeZone(timeZone),
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  }).formatToParts(now);
  const get = (type: string) => parts.find((p) => p.type === type)?.value ?? '';
  return `${get('hour')}:${get('minute')}`;
}

export function parseISODate(value: string): Date {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) throw new Error(`invalid date "${value}"`);
  const [y, m, d] = value.split('-').map(Number);
  const date = new Date(Date.UTC(y, m - 1, d, 0, 0, 0, 0));
  if (date.toISOString().slice(0, 10) !== value) throw new Error(`invalid date "${value}"`);
  return date;
}

export function shiftDays(dateISO: string, days: number): string {
  const date = parseISODate(dateISO);
  date.setUTCDate(date.getUTCDate() + days);
  return date.toISOString().slice(0, 10);
}

/** Карточки старше вчерашнего дня — устаревшие: их кнопки не должны писать в прошлое. */
export function isEditableDate(dateISO: string, todayISO: string): boolean {
  return dateISO === todayISO || dateISO === shiftDays(todayISO, -1);
}

export function zoneOf(stored: string, fallback: string): string {
  for (const candidate of [stored, fallback]) {
    if (!candidate) continue;
    try {
      return parseZone(candidate);
    } catch {
      // try next
    }
  }
  return 'UTC';
}

function safeZone(zone: string): string {
  try {
    return parseZone(zone);
  } catch {
    return 'UTC';
  }
}

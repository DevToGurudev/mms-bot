import { describe, expect, it } from 'vitest';
import { loadConfig, normalizeUsername, parseTelegramApiEnv, parseZone, verifyBotUsername } from '../src/config';
import { isEditableDate, localDate, localTime, shiftDays, zoneOf } from '../src/dates';
import { parseInactivityDays, shouldPing } from '../src/inactivity';
import { claimCode, validCodeFormat } from '../src/link';
import { askKeyboard, cardKeyboard, emptyValues, parseValue, renderCard, mergeValues, TIME_METRICS } from '../src/sadhana';

describe('config', () => {
  const env = (over: Record<string, string> = {}) => (name: string) => ({
    BOT_TOKEN: '123:abc',
    TELEGRAM_BOT_USERNAME: '@mmdsadhanabot',
    TELEGRAM_API_ENV: 'prod',
    PB_URL: 'http://127.0.0.1:8090/',
    PB_SUPER_EMAIL: 'a@b.c',
    PB_SUPER_PASS: 'secret',
    DEFAULT_TZ: 'Europe/Moscow',
    ...over,
  })[name];

  it('loads config and strips trailing slash', () => {
    const cfg = loadConfig(env());
    expect(cfg.pbUrl).toBe('http://127.0.0.1:8090');
    expect(cfg.botUsername).toBe('mmdsadhanabot');
    expect(cfg.telegramApiEnv).toBe('prod');
  });

  it('rejects unknown TELEGRAM_API_ENV and missing keys', () => {
    expect(() => loadConfig(env({ TELEGRAM_API_ENV: 'staging' }))).toThrow();
    expect(() => loadConfig(env({ BOT_TOKEN: '' }))).toThrow(/BOT_TOKEN/);
    expect(parseTelegramApiEnv('test')).toBe('test');
    expect(parseTelegramApiEnv('')).toBe('prod');
  });

  it('verifies bot username case-insensitively and strips @', () => {
    expect(normalizeUsername('@MMDsadhanaBot')).toBe('mmdsadhanabot');
    expect(() => verifyBotUsername('@mmdsadhanabot', 'mmdsadhanabot')).not.toThrow();
    expect(() => verifyBotUsername('mmdsadhanabot', 'other')).toThrow();
  });

  it('validates zones and rejects Local', () => {
    expect(parseZone('Asia/Kolkata')).toBe('Asia/Kolkata');
    expect(parseZone('UTC')).toBe('UTC');
    expect(() => parseZone('Local')).toThrow();
    expect(() => parseZone('europe/moscow')).toThrow();
  });
});

describe('dates', () => {
  it('computes local dates and shifts calendar days', () => {
    const at = new Date(Date.UTC(2026, 11, 16, 20, 0));
    expect(localDate(at, 'Europe/Moscow')).toBe('2026-12-16');
    expect(localDate(at, 'Asia/Kolkata')).toBe('2026-12-17');
    expect(shiftDays('2026-12-01', -1)).toBe('2026-11-30');
    expect(zoneOf('Mars/Olympus', 'Europe/Moscow')).toBe('Europe/Moscow');
  });

  it('allows editing only today and yesterday card dates', () => {
    expect(isEditableDate('2026-12-28', '2026-12-28')).toBe(true);
    expect(isEditableDate('2026-12-27', '2026-12-28')).toBe(true);
    // reported bug: a card from 2026-12-26 tapped on 2026-12-28 saved into the 26th
    expect(isEditableDate('2026-12-26', '2026-12-28')).toBe(false);
    expect(isEditableDate('2026-12-29', '2026-12-28')).toBe(false);
    expect(isEditableDate('2026-11-30', '2026-12-01')).toBe(true);
    expect(isEditableDate('2026-10-31', '2026-12-01')).toBe(false);
  });

  it('formats local time in the person timezone', () => {
    const at = new Date('2026-12-26T00:30:00Z');
    expect(localTime(at, 'Asia/Vladivostok')).toBe('10:30');
    expect(localTime(at, 'Europe/Moscow')).toBe('03:30');
    expect(localTime(at, 'UTC')).toBe('00:30');
    expect(localTime(new Date('2026-12-26T15:05:00Z'), 'Asia/Kolkata')).toBe('20:35');
  });
});

describe('sadhana', () => {
  it('parses and canonicalises values strictly', () => {
    expect(parseValue('wake_up_time', '6:05')).toBe('06:05');
    expect(parseValue('japa_rounds', '16')).toBe('16');
    expect(parseValue('reading_minutes', '1440')).toBe('1440');
    expect(() => parseValue('wake_up_time', '630')).toThrow();
    expect(() => parseValue('wake_up_time', '24:00')).toThrow();
    expect(() => parseValue('japa_rounds', '101')).toThrow();
    expect(() => parseValue('reading_minutes', '1441')).toThrow();
  });

  it('renders a card and keeps other metrics on merge', () => {
    const values = emptyValues();
    values.japa_rounds = '5';
    const merged = mergeValues(values, 'reading_minutes', '45');
    expect(merged.japa_rounds).toBe('5');
    expect(merged.reading_minutes).toBe('45');
    const text = renderCard('2026-12-18', merged);
    expect(text).toContain('18 декабря');
    expect(text).toContain('Общее число кругов: 5');
    expect(text).toContain('Чтение книг: 45 мин');
    expect(cardKeyboard('2026-12-18').inline_keyboard[0][0].callback_data).toBe(
      'f:wake_up_time:2026-12-18'
    );
  });

  it('offers a Now button only for time fields', () => {
    for (const metric of TIME_METRICS) {
      const buttons = askKeyboard(metric, '2026-12-18').inline_keyboard[0];
      expect(buttons.map((b) => b.text)).toEqual(['Сейчас', 'Отмена']);
      expect(buttons[0].callback_data).toBe(`n:${metric}:2026-12-18`);
      expect(buttons[1].callback_data).toBe(`x:${metric}:2026-12-18`);
    }
    for (const metric of ['japa_rounds', 'reading_minutes', 'lecture_minutes'] as const) {
      const buttons = askKeyboard(metric, '2026-12-18').inline_keyboard[0];
      expect(buttons.map((b) => b.text)).toEqual(['Отмена']);
    }
  });
});

describe('link', () => {
  it('validates code shape before lookup', () => {
    expect(validCodeFormat('abc123def456')).toBe(true);
    expect(validCodeFormat("x' || code != ''")).toBe(false);
  });

  it('refuses a code for another linked account', async () => {
    const calls: string[] = [];
    const client = {
      findLinkByTelegramId: async () => ({ id: 'l1', user: 'u2', telegram_id: '777' }),
      findCode: async () => ({ id: 'c1', code: 'abc123def456', user: 'u1', expires: '2099-01-01T00:00:00Z' }),
      deleteCode: async () => { calls.push('delete'); },
      createLink: async () => { calls.push('create'); return {}; },
    } as never;
    const result = await claimCode(client, {
      code: 'abc123def456', telegramId: '777', telegramUsername: 'v', defaultTZ: 'Europe/Moscow',
    }, new Date('2026-12-18T10:00:00Z'));
    expect(result.ok).toBe(false);
    expect(result.reason).toBe('conflict');
    expect(calls).toEqual([]);
  });
});

describe('inactivity', () => {
  it('pings after N days and respects last ping', () => {
    expect(shouldPing({ lastFilledDate: '', linkedDate: '2026-12-01', lastPingDate: '', today: '2026-12-08', days: 7 })).toBe(true);
    expect(shouldPing({ lastFilledDate: '', linkedDate: '2026-12-02', lastPingDate: '', today: '2026-12-08', days: 7 })).toBe(false);
    expect(shouldPing({ lastFilledDate: '', linkedDate: '2026-12-01', lastPingDate: '2026-12-06', today: '2026-12-08', days: 7 })).toBe(false);
    expect(shouldPing({ lastFilledDate: '', linkedDate: '2026-12-01', lastPingDate: '', today: '2026-12-08', days: 0 })).toBe(false);
    expect(parseInactivityDays('0')).toBe(0);
    expect(parseInactivityDays('366')).toBeNull();
  });
});

export type ApiEnv = 'prod' | 'test';

export interface Config {
  botToken: string;
  botUsername: string;
  telegramApiEnv: ApiEnv;
  pbUrl: string;
  superEmail: string;
  superPass: string;
  defaultTZ: string;
  webhookSecret: string;
  cronSecret: string;
}

export function loadConfig(getenv: (name: string) => string | undefined): Config {
  const apiEnv = parseTelegramApiEnv(getenv('TELEGRAM_API_ENV'));
  const cfg: Config = {
    botToken: (getenv('BOT_TOKEN') ?? '').trim(),
    botUsername: normalizeUsername(getenv('TELEGRAM_BOT_USERNAME') ?? ''),
    telegramApiEnv: apiEnv,
    pbUrl: (getenv('PB_URL') ?? '').trim().replace(/\/+$/, ''),
    superEmail: (getenv('PB_SUPER_EMAIL') ?? '').trim(),
    superPass: (getenv('PB_SUPER_PASS') ?? '').trim(),
    defaultTZ: (getenv('DEFAULT_TZ') ?? '').trim() || 'Europe/Moscow',
    webhookSecret: (getenv('TELEGRAM_WEBHOOK_SECRET') ?? '').trim(),
    cronSecret: (getenv('CRON_SECRET') ?? '').trim(),
  };
  const missing: string[] = [];
  for (const [name, value] of [
    ['BOT_TOKEN', cfg.botToken],
    ['TELEGRAM_BOT_USERNAME', cfg.botUsername],
    ['PB_URL', cfg.pbUrl],
    ['PB_SUPER_EMAIL', cfg.superEmail],
    ['PB_SUPER_PASS', cfg.superPass],
  ] as const) {
    if (!value) missing.push(name);
  }
  if (missing.length > 0) {
    throw new Error(`missing environment: ${missing.join(', ')}`);
  }
  try {
    cfg.defaultTZ = parseZone(cfg.defaultTZ);
  } catch (err) {
    throw new Error(`DEFAULT_TZ: ${(err as Error).message}`);
  }
  return cfg;
}

export function parseTelegramApiEnv(raw: string | undefined): ApiEnv {
  const value = (raw ?? '').trim().toLowerCase();
  if (value === '' || value === 'prod') return 'prod';
  if (value === 'test') return 'test';
  throw new Error(`TELEGRAM_API_ENV must be prod or test, got "${(raw ?? '').trim()}"`);
}

export function normalizeUsername(name: string): string {
  const trimmed = name.trim();
  return trimmed.replace(/^@/, '').trim().toLowerCase();
}

export function verifyBotUsername(expected: string, actual: string): void {
  const want = normalizeUsername(expected);
  const got = normalizeUsername(actual);
  if (!want) throw new Error('expected bot username is empty');
  if (!got) throw new Error(`telegram returned an empty bot username for token expecting @${want}`);
  if (want !== got) throw new Error(`bot token belongs to @${got}, expected @${want}`);
}

/** Validates an IANA zone name. UTC is allowed; Local is rejected. */
export function parseZone(raw: string): string {
  const name = raw.trim();
  if (!name) throw new Error('empty timezone');
  if (name === 'UTC') return 'UTC';
  if (name === 'Local') throw new Error(`unknown timezone "${name}"`);
  for (const segment of name.split('/')) {
    if (!segment) throw new Error(`unknown timezone "${name}"`);
    const first = segment[0];
    if (!((first >= 'A' && first <= 'Z') || (first >= '0' && first <= '9'))) {
      throw new Error(`unknown timezone "${name}"`);
    }
  }
  try {
    const resolved = new Intl.DateTimeFormat('en-US', { timeZone: name }).resolvedOptions().timeZone;
    if (resolved !== name && resolved !== 'Asia/Calcutta') {
      throw new Error(`unknown timezone "${name}"`);
    }
  } catch {
    throw new Error(`unknown timezone "${name}"`);
  }
  return name;
}

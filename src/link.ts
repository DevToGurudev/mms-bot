import { AccountLinkedError, type Link, type LinkCode, type PBClient } from './pb';

export const ClaimReason = {
  Code: 'code',
  Conflict: 'conflict',
  AccountLinked: 'account_linked',
} as const;

export interface ClaimResult {
  ok: boolean;
  reason?: string;
  link?: Link;
}

const CODE_FORMAT = /^[A-Za-z0-9]{12}$/;

export function validCodeFormat(code: string): boolean {
  return CODE_FORMAT.test(code);
}

export interface ClaimInput {
  code: string;
  telegramId: string;
  telegramUsername: string;
  defaultTZ: string;
}

export async function claimCode(
  client: PBClient,
  input: ClaimInput,
  now: Date = new Date()
): Promise<ClaimResult> {
  if (!validCodeFormat(input.code)) return { ok: false, reason: ClaimReason.Code };

  const existing = await client.findLinkByTelegramId(input.telegramId);
  const code: LinkCode | null = await client.findCode(input.code);
  if (!code) return { ok: false, reason: ClaimReason.Code };
  const expires = Date.parse(code.expires ?? '');
  if (Number.isNaN(expires) || now.getTime() >= expires) {
    return { ok: false, reason: ClaimReason.Code };
  }

  if (existing) {
    if (code.user !== existing.user) return { ok: false, reason: ClaimReason.Conflict };
    await client.deleteCode(code.id);
    return { ok: true, link: existing };
  }

  try {
    const created = await client.createLink({
      user: code.user,
      telegram_id: input.telegramId,
      telegram_username: input.telegramUsername,
      tz: input.defaultTZ,
      inactivity_days: 7,
    });
    await client.deleteCode(code.id).catch(() => undefined);
    return { ok: true, link: created };
  } catch (err) {
    if (err instanceof AccountLinkedError) {
      return { ok: false, reason: ClaimReason.AccountLinked };
    }
    throw err;
  }
}

export async function unlink(client: PBClient, telegramId: string): Promise<boolean> {
  const link = await client.findLinkByTelegramId(telegramId);
  if (!link) return false;
  await client.deleteLink(link.id);
  return true;
}

import type { CardMap } from './cards';
import type { Config } from './config';
import type { PendingKind } from './pending';
import { emptyValues, type Metric, type Values } from './sadhana';

export interface Link {
  id: string;
  user: string;
  telegram_id: string;
  telegram_username?: string;
  tz?: string;
  inactivity_days?: number;
  last_inactivity_ping?: string;
  card_message_id?: string;
  card_date?: string;
  cards?: CardMap;
  created?: string;
}

export interface LinkCode {
  id: string;
  code: string;
  user: string;
  expires?: string;
}

export interface Pending {
  chat_id: string;
  kind?: PendingKind;
  metric?: Metric;
  date?: string;
  expires: string;
  question_message_id?: string;
}

interface ListResponse<T> {
  page: number;
  perPage: number;
  totalItems: number;
  items: T[];
}

export class PBError extends Error {
  status: number;
  body: string;
  constructor(status: number, body: string) {
    super(`pocketbase ${status}: ${body}`);
    this.status = status;
    this.body = body;
  }
}

export class AccountLinkedError extends Error {
  constructor() {
    super('account already linked to another telegram');
  }
}

export class PBClient {
  private superToken = '';
  private superTokenExpires = 0;
  private userTokens = new Map<string, { token: string; expires: number }>();

  constructor(
    private readonly cfg: Config,
    private readonly fetchImpl: typeof fetch = fetch
  ) {}

  private async request(
    method: string,
    path: string,
    body: unknown,
    token: string
  ): Promise<unknown> {
    const headers: Record<string, string> = { accept: 'application/json' };
    if (body !== undefined) headers['content-type'] = 'application/json';
    if (token) headers.authorization = token;
    const res = await this.fetchImpl(this.cfg.pbUrl + path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    const text = await res.text();
    if (res.status >= 400) throw new PBError(res.status, text);
    return text ? JSON.parse(text) : null;
  }

  private async superRequest(method: string, path: string, body?: unknown): Promise<unknown> {
    const token = await this.getSuperToken(false);
    try {
      return await this.request(method, path, body, token);
    } catch (err) {
      if (err instanceof PBError && err.status === 401) {
        const fresh = await this.getSuperToken(true);
        return this.request(method, path, body, fresh);
      }
      throw err;
    }
  }

  private async getSuperToken(force: boolean): Promise<string> {
    if (!force && this.superToken && Date.now() < this.superTokenExpires) {
      return this.superToken;
    }
    const answer = (await this.request(
      'POST',
      '/api/collections/_superusers/auth-with-password',
      { identity: this.cfg.superEmail, password: this.cfg.superPass },
      ''
    )) as { token?: string };
    if (!answer?.token) throw new Error('pocketbase auth returned no token');
    this.superToken = answer.token;
    this.superTokenExpires = Date.now() + 240_000;
    return this.superToken;
  }

  private async impersonate(userId: string, force: boolean): Promise<string> {
    const cached = this.userTokens.get(userId);
    if (!force && cached && Date.now() < cached.expires) return cached.token;
    const answer = (await this.superRequest(
      'POST',
      `/api/collections/users/impersonate/${encodeURIComponent(userId)}`
    )) as { token?: string };
    if (!answer?.token) throw new Error('impersonate returned no token');
    this.userTokens.set(userId, { token: answer.token, expires: Date.now() + 240_000 });
    return answer.token;
  }

  private async userRequest(
    userId: string,
    method: string,
    path: string,
    body?: unknown
  ): Promise<unknown> {
    const token = await this.impersonate(userId, false);
    try {
      return await this.request(method, path, body, token);
    } catch (err) {
      if (err instanceof PBError && err.status === 401) {
        const fresh = await this.impersonate(userId, true);
        return this.request(method, path, body, fresh);
      }
      throw err;
    }
  }

  private async listRecords(
    collection: string,
    filter: string,
    sort: string,
    perPage: number,
    page = 1
  ): Promise<unknown[]> {
    const query = new URLSearchParams();
    query.set('perPage', String(perPage));
    query.set('page', String(page));
    if (filter) query.set('filter', filter);
    if (sort) query.set('sort', sort);
    const answer = (await this.superRequest(
      'GET',
      `/api/collections/${collection}/records?${query.toString()}`
    )) as ListResponse<unknown>;
    return answer.items ?? [];
  }

  async findLinkByTelegramId(telegramId: string): Promise<Link | null> {
    const items = await this.listRecords(
      'telegram_links',
      `telegram_id = '${filterQuote(telegramId)}'`,
      '',
      1
    );
    return (items[0] as Link) ?? null;
  }

  async createLink(link: Partial<Link>): Promise<Link> {
    try {
      return (await this.superRequest(
        'POST',
        '/api/collections/telegram_links/records',
        link
      )) as Link;
    } catch (err) {
      if (err instanceof PBError && err.status === 400 && isUniqueField(err.body, 'user')) {
        throw new AccountLinkedError();
      }
      throw err;
    }
  }

  async updateLink(id: string, fields: Record<string, unknown>): Promise<void> {
    await this.superRequest(
      'PATCH',
      `/api/collections/telegram_links/records/${encodeURIComponent(id)}`,
      fields
    );
  }

  async deleteLink(id: string): Promise<void> {
    await this.superRequest(
      'DELETE',
      `/api/collections/telegram_links/records/${encodeURIComponent(id)}`
    );
  }

  async listLinks(): Promise<Link[]> {
    const links: Link[] = [];
    for (let page = 1; page <= 100; page++) {
      const query = new URLSearchParams();
      query.set('perPage', '200');
      query.set('page', String(page));
      query.set('sort', 'created');
      const answer = (await this.superRequest(
        'GET',
        `/api/collections/telegram_links/records?${query.toString()}`
      )) as ListResponse<Link>;
      links.push(...(answer.items ?? []));
      if ((answer.items ?? []).length < 200) break;
    }
    return links;
  }

  async findCode(code: string): Promise<LinkCode | null> {
    const items = await this.listRecords(
      'telegram_link_codes',
      `code = '${filterQuote(code)}'`,
      '',
      1
    );
    return (items[0] as LinkCode) ?? null;
  }

  async deleteCode(id: string): Promise<void> {
    await this.superRequest(
      'DELETE',
      `/api/collections/telegram_link_codes/records/${encodeURIComponent(id)}`
    );
  }

  async savePending(pending: Pending): Promise<void> {
    const body = {
      ...pending,
      kind: pending.kind ?? 'field',
      metric: pending.metric ?? '',
      date: pending.date ?? '',
      question_message_id: pending.question_message_id ?? '',
    };
    const existing = await this.findPending(Number(pending.chat_id));
    if (existing) {
      await this.superRequest(
        'PATCH',
        `/api/collections/telegram_pending/records/${encodeURIComponent(existing.id ?? '')}`,
        body
      );
      return;
    }
    await this.superRequest('POST', '/api/collections/telegram_pending/records', body);
  }

  async findPending(chatId: number): Promise<(Pending & { id?: string }) | null> {
    const items = await this.listRecords(
      'telegram_pending',
      `chat_id = '${chatId}'`,
      '',
      1
    );
    return (items[0] as Pending & { id?: string }) ?? null;
  }

  async deletePendingByChat(chatId: number): Promise<void> {
    const existing = await this.findPending(chatId);
    if (existing?.id) {
      await this.superRequest(
        'DELETE',
        `/api/collections/telegram_pending/records/${encodeURIComponent(existing.id)}`
      );
    }
  }

  async deletePendingIf(chatId: number, metric: string, date: string): Promise<void> {
    const existing = await this.findPending(chatId);
    if (existing?.id && existing.metric === metric && existing.date === date) {
      await this.superRequest(
        'DELETE',
        `/api/collections/telegram_pending/records/${encodeURIComponent(existing.id)}`
      );
    }
  }

  async lastFilledDate(userId: string): Promise<string> {
    for (let page = 1; page <= 100; page++) {
      const query = new URLSearchParams();
      query.set('perPage', '200');
      query.set('page', String(page));
      query.set('sort', '-date');
      query.set('filter', `user = '${filterQuote(userId)}'`);
      const answer = (await this.superRequest(
        'GET',
        `/api/collections/sadhana/records?${query.toString()}`
      )) as ListResponse<Record<string, unknown>>;
      const items = answer.items ?? [];
      for (const row of items) {
        for (const metric of METRICS) {
          const value = row[metric];
          if (typeof value === 'string' && value !== '') {
            return String(row.date ?? '');
          }
        }
      }
      if (items.length < 200) break;
    }
    return '';
  }

  async readDay(userId: string, dateISO: string): Promise<Values> {
    const values = emptyValues();
    if (dateISO.length < 7) throw new Error(`invalid date "${dateISO}"`);
    const data = (await this.userRequest(
      userId,
      'GET',
      `/api/public/sadhana?month=${encodeURIComponent(dateISO.slice(0, 7))}`
    )) as { items?: Record<string, unknown>[] };
    for (const item of data.items ?? []) {
      if (item.user !== userId) continue;
      if (item.date !== dateISO) continue;
      for (const metric of METRICS) {
        if (typeof item[metric] === 'string') values[metric] = item[metric] as string;
      }
    }
    return values;
  }

  async saveDay(userId: string, dateISO: string, metric: Metric, value: string): Promise<void> {
    const values = await this.readDay(userId, dateISO);
    const body: Record<string, string> = { date: dateISO };
    for (const name of METRICS) body[name] = values[name];
    body[metric] = value;
    await this.userRequest(userId, 'POST', '/api/public/sadhana', body);
  }
}

export const METRICS = [
  'wake_up_time',
  'japa_rounds',
  'rounds_completed_time',
  'reading_minutes',
  'lecture_minutes',
  'sleep_time',
] as const;

function filterQuote(value: string): string {
  return value.replace(/\\/g, '\\\\').replace(/'/g, "\\'");
}

function isUniqueField(body: string, field: string): boolean {
  try {
    const parsed = JSON.parse(body) as { data?: Record<string, { code?: string }> };
    return parsed.data?.[field]?.code === 'validation_not_unique';
  } catch {
    return false;
  }
}

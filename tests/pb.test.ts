import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { createServer, type Server } from 'node:http';
import { PBClient } from '../src/pb';
import type { Config } from '../src/config';

interface Req { method: string; url: string; body: any; auth: string }
let server: Server;
let baseUrl = '';
let requests: Req[] = [];
let routes: Record<string, (req: Req) => { status: number; body: unknown }> = {};
let onRequest: (req: Req) => { status: number; body: unknown } = () => ({ status: 404, body: {} });

beforeEach(async () => {
  requests = [];
  server = createServer((req, res) => {
    let raw = '';
    req.on('data', (c) => (raw += c));
    req.on('end', () => {
      const r: Req = { method: req.method ?? '', url: req.url ?? '', body: raw ? JSON.parse(raw) : undefined, auth: String(req.headers.authorization ?? '') };
      requests.push(r);
      const handler = routes[`${r.method} ${r.url.split('?')[0]}`] ?? onRequest;
      const out = handler(r);
      res.writeHead(out.status, { 'content-type': 'application/json' });
      res.end(JSON.stringify(out.body));
    });
  });
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
  const addr = server.address() as { port: number };
  baseUrl = `http://127.0.0.1:${addr.port}`;
});
afterEach(async () => {
  await new Promise<void>((resolve) => server.close(() => resolve()));
});

const makeClient = () => new PBClient({
  botToken: 't', botUsername: 'b', telegramApiEnv: 'prod', pbUrl: baseUrl,
  superEmail: 'a@b', superPass: 'p', defaultTZ: 'Europe/Moscow', webhookSecret: 'w', cronSecret: 'c',
} as Config);

function setupAuth() {
  routes['POST /api/collections/_superusers/auth-with-password'] = () => ({ status: 200, body: { token: 'super-token' } });
  routes['POST /api/collections/users/impersonate/u1'] = () => ({ status: 200, body: { token: 'user-token' } });
}

describe('PBClient', () => {
  it('reads and merges a day, ignoring other users rows', async () => {
    setupAuth();
    let posted: any;
    routes['GET /api/public/sadhana'] = () => ({
      status: 200,
      body: { items: [
        { user: 'u2', date: '2026-12-16', japa_rounds: '99', reading_minutes: '100' },
        { user: 'u1', date: '2026-12-16', japa_rounds: '5', reading_minutes: '45' },
      ] },
    });
    routes['POST /api/public/sadhana'] = (r) => { posted = r.body; return { status: 200, body: { id: 's1' } }; };
    const client = makeClient();
    const day = await client.readDay('u1', '2026-12-16');
    expect(day.japa_rounds).toBe('5');
    expect(day.reading_minutes).toBe('45');
    await client.saveDay('u1', '2026-12-16', 'japa_rounds', '12');
    expect(posted).toMatchObject({ date: '2026-12-16', japa_rounds: '12', reading_minutes: '45' });
    expect(posted.wake_up_time).toBe('');
  });

  it('maps unique user conflict on CreateLink to AccountLinkedError', async () => {
    setupAuth();
    routes['POST /api/collections/telegram_links/records'] = () => ({
      status: 400,
      body: { data: { user: { code: 'validation_not_unique' } } },
    });
    const client = makeClient();
    await expect(client.createLink({ user: 'u1' })).rejects.toThrow('account already linked');
  });

  it('saves and clears pending via telegram_pending', async () => {
    setupAuth();
    let record: any = null;
    routes['GET /api/collections/telegram_pending/records'] = () => ({
      status: 200, body: { page: 1, perPage: 1, totalItems: record ? 1 : 0, items: record ? [record] : [] },
    });
    routes['POST /api/collections/telegram_pending/records'] = (r) => { record = { id: 'p1', ...r.body }; return { status: 200, body: record }; };
    routes['PATCH /api/collections/telegram_pending/records/p1'] = (r) => { record = { ...record, ...r.body }; return { status: 200, body: record }; };
    routes['DELETE /api/collections/telegram_pending/records/p1'] = () => { record = null; return { status: 200, body: { ok: true } }; };
    const client = makeClient();
    await client.savePending({ chat_id: '42', metric: 'japa_rounds', date: '2026-12-16', expires: '2099-01-01T00:00:00Z' });
    expect((await client.findPending(42))?.metric).toBe('japa_rounds');
    await client.deletePendingIf(42, 'reading_minutes', '2026-12-16');
    expect(await client.findPending(42)).not.toBeNull();
    await client.deletePendingIf(42, 'japa_rounds', '2026-12-16');
    expect(await client.findPending(42)).toBeNull();
  });

  it('clears stale field data when switching pending kind', async () => {
    setupAuth();
    let record: any = null;
    routes['GET /api/collections/telegram_pending/records'] = () => ({
      status: 200, body: { page: 1, perPage: 1, totalItems: record ? 1 : 0, items: record ? [record] : [] },
    });
    routes['POST /api/collections/telegram_pending/records'] = (r) => { record = { id: 'p1', ...r.body }; return { status: 200, body: record }; };
    routes['PATCH /api/collections/telegram_pending/records/p1'] = (r) => { record = { ...record, ...r.body }; return { status: 200, body: record }; };
    const client = makeClient();
    await client.savePending({
      chat_id: '42',
      kind: 'field',
      metric: 'japa_rounds',
      date: '2026-12-16',
      expires: '2099-01-01T00:00:00Z',
      question_message_id: '99',
    });
    await client.savePending({ chat_id: '42', kind: 'tz', expires: '2099-01-01T00:00:00Z' });
    const pending = await client.findPending(42);
    expect(pending?.kind).toBe('tz');
    expect(pending?.metric).toBe('');
    expect(pending?.date).toBe('');
    expect(pending?.question_message_id).toBe('');
  });
});

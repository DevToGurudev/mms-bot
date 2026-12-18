import { webhookCallback } from 'grammy';
import { Bot } from 'grammy';
import { loadConfig, verifyBotUsername } from '../src/config';
import { createBot } from '../src/bot';
import { PBClient } from '../src/pb';
import type { VercelRequest, VercelResponse } from '@vercel/node';

let cachedBot: Bot | null = null;
let initPromise: Promise<Bot> | null = null;

async function getBot(): Promise<Bot> {
  if (cachedBot) return cachedBot;
  if (!initPromise) {
    initPromise = (async () => {
      const cfg = loadConfig((name) => process.env[name]);
      const client = new PBClient(cfg);
      const bot = new Bot(cfg.botToken, { client: { environment: cfg.telegramApiEnv } });
      const me = await bot.api.getMe();
      verifyBotUsername(cfg.botUsername, me.username ?? '');
      createBot({ cfg, client }, bot);
      cachedBot = bot;
      return bot;
    })();
  }
  return initPromise;
}

export default async function handler(req: VercelRequest, res: VercelResponse) {
  if (req.method !== 'POST') {
    res.status(405).json({ ok: false });
    return;
  }
  try {
    const cfg = loadConfig((name) => process.env[name]);
    const secret = req.headers['x-telegram-bot-api-secret-token'];
    if (!cfg.webhookSecret || secret !== cfg.webhookSecret) {
      res.status(401).json({ ok: false });
      return;
    }
    const bot = await getBot();
    const callback = webhookCallback(bot, 'http');
    await callback(req, res);
  } catch (err) {
    console.error('webhook error:', err);
    if (!res.headersSent) res.status(500).json({ ok: false });
  }
}

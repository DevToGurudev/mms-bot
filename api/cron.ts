import type { VercelRequest, VercelResponse } from '@vercel/node';
import { loadConfig } from '../src/config';
import { runInactivity } from '../src/bot';
import { PBClient } from '../src/pb';

export default async function handler(req: VercelRequest, res: VercelResponse) {
  try {
    const cfg = loadConfig((name) => process.env[name]);
    const auth = req.headers.authorization ?? '';
    if (!cfg.cronSecret || auth !== `Bearer ${cfg.cronSecret}`) {
      res.status(401).json({ ok: false });
      return;
    }
    const client = new PBClient(cfg);
    await runInactivity({ cfg, client });
    res.status(200).json({ ok: true });
  } catch (err) {
    console.error('cron error:', err);
    res.status(500).json({ ok: false });
  }
}

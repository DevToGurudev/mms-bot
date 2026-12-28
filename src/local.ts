import { Bot } from 'grammy';
import { loadConfig, verifyBotUsername } from './config';
import { createBot } from './bot';
import { PBClient } from './pb';

/**
 * Локальный запуск без webhook: long polling (bot.start() сам снимает webhook).
 * Переменные окружения подхватываются node --env-file=.env в скрипте dev;
 * для тестового окружения Telegram в .env нужен TELEGRAM_API_ENV=test и токен тест-бота.
 */
async function main(): Promise<void> {
  const cfg = loadConfig((name) => process.env[name]);
  const client = new PBClient(cfg);
  const bot = new Bot(cfg.botToken, {
    client: { environment: cfg.telegramApiEnv },
  });
  // Проверка username до start(): при несовпадении падаем, не трогая webhook.
  const me = await bot.api.getMe();
  verifyBotUsername(cfg.botUsername, me.username ?? '');
  createBot({ cfg, client }, bot);
  process.once('SIGINT', () => bot.stop());
  process.once('SIGTERM', () => bot.stop());
  console.log(
    `@${me.username} long polling (${cfg.telegramApiEnv}), PB ${cfg.pbUrl} — Ctrl+C для остановки`
  );
  await bot.start({ drop_pending_updates: true });
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});

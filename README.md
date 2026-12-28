# mms-bot

Telegram-бот для садханы портала Madana-mohan sanga на Vercel Functions: TypeScript + grammY, webhook, состояние в PocketBase, напоминания неактивности — внешний cron (cron-job.org).

## Функции Vercel

- `api/webhook.ts` — приём updates Telegram (проверка заголовка `X-Telegram-Bot-Api-Secret-Token` = `TELEGRAM_WEBHOOK_SECRET`); при первом вызове проверяет `getMe` и username (`TELEGRAM_BOT_USERNAME`).
- `api/cron.ts` — напоминания «давно не заполняли»; вызывается внешним кроном (cron-job.org) методом `POST` с `Authorization: Bearer <CRON_SECRET>`.

## Таймзона по городу

`/tz <город>` (например `/tz Дели`) определяет IANA-таймзону через геокодинг
Open-Meteo и сохраняет её в `telegram_links.tz`. `/tz <зона>` (например
`/tz Asia/Dubai`) работает как раньше. При недоступности геокодинга зона не
меняется. Геокодинг: powered by Open-Meteo.com.

## Кнопка «Сейчас» у полей времени

Когда в боте выбрано поле времени («Подъём», «Окончание кругов», «Сон»), в
сообщении с вопросом рядом с «Отмена» появляется кнопка «Сейчас»: она сразу
сохраняет текущее время в часовом поясе из `/tz` (или `DEFAULT_TZ`) и обновляет
карточку дня. Кнопки карточек старше вчерашнего дня считаются устаревшими
(«Кнопка устарела — откройте /today»): данные по ним не сохраняются.

## Переменные окружения (Vercel → Settings → Environment Variables)

```
BOT_TOKEN=
TELEGRAM_BOT_USERNAME=mmdsadhanabot
TELEGRAM_API_ENV=prod
PB_URL=https://mms.pada-sevanam.ru
PB_SUPER_EMAIL=
PB_SUPER_PASS=
DEFAULT_TZ=Europe/Moscow
TELEGRAM_WEBHOOK_SECRET=
CRON_SECRET=
```

`TELEGRAM_API_ENV=test` переключает grammY на Telegram Test Server (`/test/`-путь).

## Локально

```bash
cp .env.example .env
npm install
npm run typecheck
npm test
npm run dev
```

`src/local.ts` поднимает бота через `bot.start()` (long polling на тестовом
сервере Telegram; grammY сам снимает webhook у этого токена), туннель не нужен.
В `.env` для этого запуска нужны токен и username бота с тестового сервера
Telegram ([core.telegram.org/bots/test-servers](https://core.telegram.org/bots/test-servers)):
`TELEGRAM_API_ENV=test`, а `PB_URL` — локальный PocketBase (по умолчанию
`http://127.0.0.1:8090` из `.env.example`). Username проверяется через `getMe`
до старта polling. С токеном прода `npm run dev` запускать нельзя одновременно
с Vercel: polling снимет продовый webhook. Полная привязка локально: код
привязки выдаёт портал на том же локальном PocketBase, либо запись
`telegram_links` с тестовым `telegram_id` заводится вручную в админке PocketBase;
без привязки `/start` отвечает подсказкой про портал.

В npm-скриптах `vercel dev` не используется: `vercel dev` запускает
`npm run dev` как dev-команду и падает с `DEV_RECURSIVE_INVOCATION`.
Webhook-путь проверяется на деплое Vercel (установка webhook — ниже).

## Установка webhook (после деплоя на Vercel)

```bash
curl -s "https://api.telegram.org/bot<BOT_TOKEN>/setWebhook" \
  -d "url=https://<vercel-домен>/api/webhook" \
  -d "secret_token=<TELEGRAM_WEBHOOK_SECRET>"
```

## Cron (cron-job.org)

`POST /api/cron` раз в час вызывает внешний крон [cron-job.org](https://cron-job.org) (D110):

- URL: `https://mms-bot-cyan.vercel.app/api/cron`
- Method: `POST`, тело пустое
- Header: `Authorization: Bearer <CRON_SECRET>` (значение — `CRON_SECRET` из env Vercel)
- Расписание: `0 * * * *` (каждый час в :00)
- Timeout: 30 с (у функции `api/cron.ts` `maxDuration: 30`)

Проверка: без верного Bearer — `401`, с верным — `200 {"ok":true}`. Триггер раньше
жил в `mms-back` (`cronAdd`), но с VPS недоступны anycast-IP Vercel, в которые
резолвится `*.vercel.app`; `pb_hooks/telegram-cron.pb.js` удалён.

## Схема PocketBase

- `telegram_links` / `telegram_link_codes` — привязка и одноразовые коды (хуки `public-telegram.pb.js`).
- `telegram_pending` — выбранное поле/дата/сообщение-вопрос (одна запись на чат).
- `sadhana` — запись от имени участника через `impersonate/{id}` + `POST /api/public/sadhana`.

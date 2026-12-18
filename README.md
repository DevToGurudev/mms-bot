# mms-bot

Telegram-бот для садханы портала Madana-mohan sanga на Vercel Functions: TypeScript + grammY, webhook, состояние в PocketBase, напоминания неактивности — cron в `mms-back`.

## Функции Vercel

- `api/webhook.ts` — приём updates Telegram (проверка заголовка `X-Telegram-Bot-Api-Secret-Token` = `TELEGRAM_WEBHOOK_SECRET`); при первом вызове проверяет `getMe` и username (`TELEGRAM_BOT_USERNAME`).
- `api/cron.ts` — напоминания «давно не заполняли»; вызывается cron'ом `mms-back` с `Authorization: Bearer <CRON_SECRET>`.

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
npm run dev   # vercel dev, затем туннель и setWebhook на /api/webhook
```

## Установка webhook (после деплоя на Vercel)

```bash
curl -s "https://api.telegram.org/bot<BOT_TOKEN>/setWebhook" \
  -d "url=https://<vercel-домен>/api/webhook" \
  -d "secret_token=<TELEGRAM_WEBHOOK_SECRET>"
```

## Cron в PocketBase (`mms-back`)

`pb_hooks/telegram-cron.pb.js` раз в час вызывает `TELEGRAM_CRON_URL` (URL Vercel `/api/cron`) с `TELEGRAM_CRON_SECRET`. В `/opt/mms-back/.env` нужны `TELEGRAM_CRON_URL`, `TELEGRAM_CRON_SECRET`, `TELEGRAM_BOT_USERNAME=mmdsadhanabot`.

## Схема PocketBase

- `telegram_links` / `telegram_link_codes` — привязка и одноразовые коды (хуки `public-telegram.pb.js`).
- `telegram_pending` — выбранное поле/дата/сообщение-вопрос (одна запись на чат).
- `sadhana` — запись от имени участника через `impersonate/{id}` + `POST /api/public/sadhana`.

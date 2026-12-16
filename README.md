# mms-bot

Telegram-бот для садханы портала Madana-mohan sanga. Человек в личке с ботом
заполняет свою садхану по одному полю: подъём, круги, время окончания кругов,
чтение, лекции, сон. Данные ложатся в ту же строку `sadhana`, что и в портале, —
бот пишет от имени участника через публичный API PocketBase.

Подробности: `../mms-home/docs/superpowers/specs/2026-12-16-telegram-sadhana-bot-design.md`.

## Что нужно

- Go 1.22+ (локально проверено на 1.27).
- Запущенный PocketBase `mms-back` (`make serve` в соседнем репозитории).
- Суперпользователь PocketBase — им бот читает состояние связи и выдаёт
  одноразовые токены участника.

## Настройка

```bash
cp .env.example .env   # и вписать BOT_TOKEN, PB_SUPER_EMAIL, PB_SUPER_PASS
make run
```

`BOT_TOKEN` выдаёт `@BotFather`. Токен не пересылайте в чат и не коммитьте:
`.env` в `.gitignore`, на сервере — `EnvironmentFile` systemd.

## Команды

| Команда | Что делает |
| --- | --- |
| `/start <код>` | привязывает Telegram к аккаунту по одноразовому коду с портала |
| `/today`, `/yesterday` | карточка дня с кнопками полей |
| `/tz [зона]` | часовой пояс участника (по умолчанию `Europe/Moscow`) |
| `/settings`, `/inactivity <N>` | напоминание «давно не заполнял», `0` — выкл |
| `/unlink` | отвязывает Telegram от аккаунта |

## Проверки

```bash
make test     # go test ./...
make fmt      # gofmt
```

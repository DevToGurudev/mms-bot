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

### Два окружения и два бота

Код и бинарь одни, но боты и токены **разные**: Telegram не даёт двум процессам
опрашивать одного бота одним токеном (`409 Conflict`), а локальный запуск с
продовым токеном получал бы сообщения реальных участников.

| Окружение | Где запуск | `.env` бота | Бот | `TELEGRAM_BOT_USERNAME` в `mms-back/.env` |
| --- | --- | --- | --- | --- |
| Тест | локально на Mac | `repos/mms-bot/.env` | `@mmdsadhanabot` | `mmdsadhanabot` (локальный `mms-back/.env`) |
| Прод | VPS, systemd | `/opt/mms-bot/.env` | прод-бот из BotFather | имя прод-бота (`/opt/mms-back/.env`) |

`TELEGRAM_BOT_USERNAME` в `.env` бота — обязательный ключ: на старте бот
вызывает `getMe` и сверяет username (регистр и `@` не важны). Несовпадение или
`401` — процесс завершается до начала polling. Это защищает от перепутанных
токенов между окружениями. Имя для ссылки `t.me/...` на портале берётся из
`TELEGRAM_BOT_USERNAME` в `.env` соответствующего `mms-back`.

`make run` всегда берёт локальный `repos/mms-bot/.env` — это тестовый бот и
локальный PocketBase. Продовый токен в локальный `.env` не кладём.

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
make vet      # go vet ./...
make fmt      # gofmt
```

## Деплой

Бот живёт на том же VPS, что и PocketBase: `/opt/mms-bot` (владелец `deploy`),
systemd-юнит `deploy/mms-bot.service` работает под `deploy`, база PocketBase —
по loopback `http://127.0.0.1:8090`. Секреты — в `/opt/mms-bot/.env` (права
`600`), а не в юните.

Первичная настройка сервера (один раз, нужен sudo пользователя):

```bash
scp deploy/mms-bot.service deploy@46.29.161.180:/tmp/mms-bot.service
ssh deploy@46.29.161.180 'sudo mkdir -p /opt/mms-bot && sudo chown deploy:deploy /opt/mms-bot'
ssh deploy@46.29.161.180 'sudo install -m 644 /tmp/mms-bot.service /etc/systemd/system/mms-bot.service && sudo systemctl daemon-reload'
ssh deploy@46.29.161.180 'echo "deploy ALL=(root) NOPASSWD: /usr/bin/systemctl restart mms-bot, /usr/bin/systemctl status mms-bot, /usr/bin/journalctl -u mms-bot *" | sudo tee /etc/sudoers.d/mms-bot && sudo chmod 440 /etc/sudoers.d/mms-bot && sudo visudo -c'
```

`.env` на сервере — **продовое** окружение (ключи как в `.env.example`; креды
PocketBase можно взять из `/opt/mms-back/.env`, `TELEGRAM_BOT_USERNAME` —
имя прод-бота):

```bash
ssh deploy@46.29.161.180 'umask 077; { grep -E "^(PB_SUPER_EMAIL|PB_SUPER_PASS)=" /opt/mms-back/.env; printf "PB_URL=http://127.0.0.1:8090\nDEFAULT_TZ=Europe/Moscow\nTELEGRAM_BOT_USERNAME=<прод-бот>\nBOT_TOKEN=\n"; } > /opt/mms-bot/.env && chmod 600 /opt/mms-bot/.env'
ssh -t deploy@46.29.161.180 'nano /opt/mms-bot/.env'   # вписать прод-токен
```

Перед выкаткой хуков в `/opt/mms-back/.env` на сервере должна быть
`TELEGRAM_BOT_USERNAME=<прод-бот>` — иначе портал выдаст ссылку на другого
бота. `make deploy` перезаписывает только бинарь и юнит, `/opt/mms-bot/.env` не
трогает.

Дальше:

```bash
make deploy
ssh deploy@46.29.161.180 'sudo systemctl enable --now mms-bot'
ssh deploy@46.29.161.180 'sudo -n systemctl status mms-bot --no-pager | head -8'
ssh deploy@46.29.161.180 'sudo -n journalctl -u mms-bot -n 20 --no-pager'
```

`make deploy` собирает статический бинарь под `linux/amd64`, кладёт его в
`/opt/mms-bot`, обновляет копию юнита в `/tmp` и перезапускает сервис.
Юнит ставится вручную один раз — прав на `/etc/systemd/system` у
деплоя нет.

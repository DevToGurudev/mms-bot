import { Bot, Context, InlineKeyboard } from 'grammy';
import type { Config } from './config';
import { localDate, localTime, shiftDays, zoneOf } from './dates';
import { resolveTzArgument } from './geocode';
import { checkInactivity, parseInactivityDays } from './inactivity';
import { claimCode, ClaimReason, unlink } from './link';
import { PBClient } from './pb';
import {
  askKeyboard,
  cardKeyboard,
  emptyValues,
  isMetric,
  isTimeMetric,
  LABELS,
  mergeValues,
  parseValue,
  renderCard,
  type Metric,
} from './sadhana';

export const MSG = {
  startNoLink:
    'Чтобы подключить аккаунт, откройте портал, страницу «Мой профиль» и нажмите «Подключить Telegram» — бот получит одноразовую ссылку.',
  conflict:
    'Этот Telegram уже привязан к другому аккаунту. Сначала отвяжите его командой /unlink под текущим аккаунтом.',
  accountLinked:
    'Этот аккаунт уже привязан к другому Telegram. Отвяжите его на портале или командой /unlink в старом Telegram, затем получите новый код.',
  privateOnly: 'Бот работает только в личных сообщениях.',
  badCode:
    'Код недействителен или истёк. Получите новый на странице «Мой профиль» на портале.',
  tzFooter: (zone: string) => `Часовой пояс: ${zone} — /tz, если он не ваш.`,
  unlinked:
    'Telegram отвязан. Чтобы подключить снова, получите ссылку на портале, страница «Мой профиль».',
  noLink: 'Этот Telegram ещё не привязан. Получите ссылку на портале, страница «Мой профиль».',
  nothingToUnlink: 'Нечего отвязывать: этот Telegram не привязан.',
  tzAsk: (zone: string) =>
    `Часовой пояс: ${zone}\nВыберите другой или отправьте /tz <зона или город>, например /tz Asia/Dubai или /tz Дели.`,
  tzSaved: (zone: string) => `Часовой пояс: ${zone}`,
  tzInvalid: 'Неизвестный часовой пояс. Пример: /tz Asia/Dubai. Значение не изменено.',
  tzCityNotFound: (city: string) =>
    `Город «${city}» не найден. Проверьте название или укажите зону: /tz Asia/Dubai. Значение не изменено.`,
  tzGeocodeUnavailable:
    'Не удалось проверить город — сервис геокодинга недоступен. Попробуйте позже или укажите зону: /tz Asia/Dubai.',
  pbUnavailable: 'PocketBase сейчас недоступен — ничего не сохранено. Повторите позже.',
  pickField: 'Выберите поле на карточке — /today.',
  cancelled: 'Отменено.',
  askValue: (label: string) => `${label}: отправьте значение.`,
  savedValue: (label: string, value: string) => `✅ ${label} ${value}`,
  staleButton: 'Кнопка устарела — откройте /today.',
  settings: (zone: string, reminder: string) =>
    `Настройки:\nЧасовой пояс: ${zone} — /tz\nНапоминание: ${reminder} — /inactivity <число>\nОтвязка: /unlink`,
  inactivityDays: (days: number) => `${days} дн. без записи`,
  inactivityOff: 'выключено',
  inactivitySaved: (days: number) => `Напоминание: ${days} дн. без записи.`,
  inactivityUsage: 'Укажите число дней от 0 до 365: /inactivity 7. 0 — выключить.',
  inactivityDisabled: 'Напоминание выключено.',
  tzChoices: ['Europe/Moscow', 'Asia/Kolkata', 'UTC'],
};

export interface BotDeps {
  cfg: Config;
  client: PBClient;
  now?: () => Date;
}

export function createBot(deps: BotDeps, bot: Bot<Context>): Bot<Context> {
  const { cfg, client } = deps;
  const now = deps.now ?? (() => new Date());

  const send = async (ctx: Context, chatId: number, text: string, markup?: InlineKeyboard) => {
    try {
      await bot.api.sendMessage(chatId, text, markup ? { reply_markup: markup } : undefined);
    } catch (err) {
      console.error(`send message to ${chatId}:`, err);
    }
  };

  const edit = async (
    chatId: number,
    messageId: number,
    text: string,
    markup?: InlineKeyboard
  ) => {
    try {
      await bot.api.editMessageText(chatId, messageId, text, markup ? { reply_markup: markup } : undefined);
    } catch (err) {
      if (!isNotModified(err)) console.error(`edit message ${messageId}:`, err);
    }
  };

  const linkOf = async (ctx: Context, chatId: number, telegramId: string) => {
    try {
      const link = await client.findLinkByTelegramId(telegramId);
      if (!link) {
        await send(ctx, chatId, MSG.noLink);
        return null;
      }
      return link;
    } catch (err) {
      console.error('find link:', err);
      await send(ctx, chatId, MSG.pbUnavailable);
      return null;
    }
  };

  const zoneName = (link: { tz?: string }) => zoneOf(link.tz ?? '', cfg.defaultTZ);

  const showCard = async (
    ctx: Context,
    chatId: number,
    link: { id: string; user: string; card_message_id?: string; card_date?: string; tz?: string },
    dateISO: string,
    footer: string
  ) => {
    let values;
    try {
      values = await client.readDay(link.user, dateISO);
    } catch (err) {
      console.error(`read day ${dateISO}:`, err);
      await send(ctx, chatId, MSG.pbUnavailable);
      return;
    }
    const text = renderCard(dateISO, values) + (footer ? `\n\n${footer}` : '');
    const keyboard = cardInlineKeyboard(dateISO);
    const messageId = Number(link.card_message_id ?? '');
    if (link.card_message_id && link.card_date === dateISO && Number.isFinite(messageId)) {
      try {
        await bot.api.editMessageText(chatId, messageId, text, { reply_markup: keyboard });
        return;
      } catch (err) {
        if (isNotModified(err)) return;
        console.error(`edit card ${messageId}:`, err);
      }
    }
    const sent = await bot.api.sendMessage(chatId, text, { reply_markup: keyboard });
    link.card_message_id = String(sent.message_id);
    link.card_date = dateISO;
    try {
      await client.updateLink(link.id, {
        card_message_id: link.card_message_id,
        card_date: link.card_date,
      });
    } catch (err) {
      console.error('save card id:', err);
    }
  };

  const refreshCard = async (
    ctx: Context,
    chatId: number,
    link: { user: string; card_message_id?: string; card_date?: string; tz?: string },
    dateISO: string
  ) => {
    if (!link.card_message_id || link.card_date !== dateISO) return;
    const messageId = Number(link.card_message_id);
    if (!Number.isFinite(messageId)) return;
    let values;
    try {
      values = await client.readDay(link.user, dateISO);
    } catch (err) {
      console.error('refresh card:', err);
      return;
    }
    const text = renderCard(dateISO, values) + `\n\n${MSG.tzFooter(zoneName(link))}`;
    await edit(chatId, messageId, text, cardInlineKeyboard(dateISO));
  };

  const requirePrivate = async (ctx: Context): Promise<boolean> => {
    if (ctx.chat?.type === 'private' && ctx.from) return true;
    if (ctx.chat) await send(ctx, ctx.chat.id, MSG.privateOnly);
    return false;
  };

  const cardForDay = async (ctx: Context, shift: number) => {
    if (!(await requirePrivate(ctx))) return;
    const chatId = ctx.chat!.id;
    const telegramId = String(ctx.from!.id);
    const link = await linkOf(ctx, chatId, telegramId);
    if (!link) return;
    try {
      await client.deletePendingByChat(chatId);
    } catch (err) {
      console.error('clear pending:', err);
    }
    const today = localDate(now(), zoneName(link));
    let dateISO = today;
    if (shift !== 0) {
      try {
        dateISO = shiftDays(today, shift);
      } catch (err) {
        console.error('shift date:', err);
        await send(ctx, chatId, MSG.pbUnavailable);
        return;
      }
    }
    await showCard(ctx, chatId, link, dateISO, MSG.tzFooter(zoneName(link)));
  };

  bot.command('start', async (ctx) => {
    if (!(await requirePrivate(ctx))) return;
    const chatId = ctx.chat.id;
    const telegramId = String(ctx.from!.id);
    const arg = (ctx.match ?? '').trim().split(/\s+/)[0] ?? '';
    let link;
    try {
      link = await client.findLinkByTelegramId(telegramId);
    } catch (err) {
      console.error('find link:', err);
      await send(ctx, chatId, MSG.pbUnavailable);
      return;
    }
    if (arg) {
      try {
        const result = await claimCode(client, {
          code: arg,
          telegramId,
          telegramUsername: ctx.from!.username ?? '',
          defaultTZ: cfg.defaultTZ,
        });
        if (!result.ok) {
          if (result.reason === ClaimReason.Conflict) await send(ctx, chatId, MSG.conflict);
          else if (result.reason === ClaimReason.AccountLinked) await send(ctx, chatId, MSG.accountLinked);
          else await send(ctx, chatId, MSG.badCode);
          return;
        }
        link = result.link;
      } catch (err) {
        console.error('claim code:', err);
        await send(ctx, chatId, MSG.pbUnavailable);
        return;
      }
    }
    if (!link) {
      await send(ctx, chatId, MSG.startNoLink);
      return;
    }
    const today = localDate(now(), zoneName(link));
    await showCard(ctx, chatId, link, today, MSG.tzFooter(zoneName(link)));
  });

  bot.command('today', (ctx) => cardForDay(ctx, 0));
  bot.command('yesterday', (ctx) => cardForDay(ctx, -1));

  bot.command('tz', async (ctx) => {
    if (!(await requirePrivate(ctx))) return;
    const chatId = ctx.chat.id;
    const link = await linkOf(ctx, chatId, String(ctx.from!.id));
    if (!link) return;
    const current = zoneName(link);
    const arg = (ctx.match ?? '').trim();
    if (!arg) {
      await send(ctx, chatId, MSG.tzAsk(current), tzKeyboard(current));
      return;
    }
    const resolution = await resolveTzArgument(arg);
    if (resolution.kind === 'notfound') {
      await send(ctx, chatId, MSG.tzCityNotFound(resolution.city));
      return;
    }
    if (resolution.kind === 'unavailable') {
      await send(ctx, chatId, MSG.tzGeocodeUnavailable);
      return;
    }
    try {
      await client.updateLink(link.id, { tz: resolution.zone });
    } catch (err) {
      console.error('update tz:', err);
      await send(ctx, chatId, MSG.pbUnavailable);
      return;
    }
    await send(ctx, chatId, MSG.tzSaved(resolution.zone));
  });

  bot.callbackQuery(/^tz:/, async (ctx) => {
    if (!ctx.chat || ctx.chat.type !== 'private') { await ctx.answerCallbackQuery(); return; }
    const data = ctx.callbackQuery.data ?? '';
    try {
      if (ctx.chat?.type !== 'private') {
        await ctx.answerCallbackQuery();
        return;
      }
      let zone: string;
      try {
        zone = (await import('./config')).parseZone(data.slice(3));
      } catch {
        await ctx.answerCallbackQuery({ text: MSG.tzInvalid });
        return;
      }
      const link = await client.findLinkByTelegramId(String(ctx.from.id));
      if (!link) {
        await ctx.answerCallbackQuery({ text: MSG.noLink });
        return;
      }
      try {
        await client.updateLink(link.id, { tz: zone });
      } catch (err) {
        console.error('update tz:', err);
        await ctx.answerCallbackQuery({ text: MSG.pbUnavailable });
        return;
      }
      await ctx.answerCallbackQuery({ text: MSG.tzSaved(zone) });
      if (ctx.callbackQuery.message) {
        await edit(
          ctx.chat.id,
          ctx.callbackQuery.message.message_id,
          MSG.tzAsk(zone),
          tzKeyboard(zone)
        );
      }
    } catch (err) {
      console.error('tz callback:', err);
      try {
        await ctx.answerCallbackQuery();
      } catch {
        // ignore
      }
    }
  });

  bot.command('settings', async (ctx) => {
    if (!(await requirePrivate(ctx))) return;
    const chatId = ctx.chat.id;
    const link = await linkOf(ctx, chatId, String(ctx.from!.id));
    if (!link) return;
    const days = (link.inactivity_days ?? 7) > 0 ? MSG.inactivityDays(link.inactivity_days ?? 7) : MSG.inactivityOff;
    await send(ctx, chatId, MSG.settings(zoneName(link), days));
  });

  bot.command('inactivity', async (ctx) => {
    if (!(await requirePrivate(ctx))) return;
    const chatId = ctx.chat.id;
    const link = await linkOf(ctx, chatId, String(ctx.from!.id));
    if (!link) return;
    const arg = (ctx.match ?? '').trim().split(/\s+/)[0] ?? '';
    if (!arg) {
      await send(ctx, chatId, MSG.inactivityUsage);
      return;
    }
    const days = parseInactivityDays(arg);
    if (days === null) {
      await send(ctx, chatId, MSG.inactivityUsage);
      return;
    }
    try {
      await client.updateLink(link.id, { inactivity_days: days });
    } catch (err) {
      console.error('update inactivity_days:', err);
      await send(ctx, chatId, MSG.pbUnavailable);
      return;
    }
    await send(ctx, chatId, days === 0 ? MSG.inactivityDisabled : MSG.inactivitySaved(days));
  });

  bot.command('unlink', async (ctx) => {
    if (!(await requirePrivate(ctx))) return;
    const chatId = ctx.chat.id;
    try {
      const unlinked = await unlink(client, String(ctx.from!.id));
      await send(ctx, chatId, unlinked ? MSG.unlinked : MSG.nothingToUnlink);
    } catch (err) {
      console.error('unlink:', err);
      await send(ctx, chatId, MSG.pbUnavailable);
    }
  });

  bot.callbackQuery(/^f:/, async (ctx) => {
    if (!ctx.chat || ctx.chat.type !== 'private') { await ctx.answerCallbackQuery(); return; }
    const data = ctx.callbackQuery.data ?? '';
    const answer = async (text?: string) => {
      try {
        await ctx.answerCallbackQuery(text ? { text } : undefined);
      } catch (err) {
        console.error('answer callback:', err);
      }
    };
    try {
      if (ctx.chat?.type !== 'private' || !ctx.callbackQuery.message) {
        await answer();
        return;
      }
      const parts = data.split(':');
      if (parts.length !== 3) {
        await answer(MSG.staleButton);
        return;
      }
      const [, metric, dateISO] = parts;
      if (!isMetric(metric)) {
        await answer(MSG.staleButton);
        return;
      }
      try {
        shiftDays(dateISO, 0);
      } catch {
        await answer(MSG.staleButton);
        return;
      }
      let link;
      try {
        link = await client.findLinkByTelegramId(String(ctx.from.id));
      } catch (err) {
        console.error('find link for callback:', err);
        await answer(MSG.pbUnavailable);
        return;
      }
      if (!link) {
        await answer(MSG.noLink);
        return;
      }
      const chatId = ctx.chat.id;
      try {
        const old = await client.findPending(chatId);
        if (old?.question_message_id) {
          await edit(chatId, Number(old.question_message_id), MSG.cancelled);
        }
      } catch (err) {
        console.error('retire old question:', err);
      }
      const expires = new Date(now().getTime() + 10 * 60 * 1000).toISOString();
      try {
        await client.savePending({
          chat_id: String(chatId),
          metric,
          date: dateISO,
          expires,
        });
      } catch (err) {
        console.error('save pending:', err);
        await answer(MSG.pbUnavailable);
        return;
      }
      await answer(`Поле «${LABELS[metric]}»`);
      const sent = await bot.api.sendMessage(
        chatId,
        MSG.askValue(LABELS[metric]),
        { reply_markup: askInlineKeyboard(metric, dateISO) }
      );
      await client.savePending({
        chat_id: String(chatId),
        metric,
        date: dateISO,
        expires,
        question_message_id: String(sent.message_id),
      });
    } catch (err) {
      console.error('field callback:', err);
      await answer();
    }
  });

  bot.callbackQuery(/^n:/, async (ctx) => {
    if (!ctx.chat || ctx.chat.type !== 'private') { await ctx.answerCallbackQuery(); return; }
    const data = ctx.callbackQuery.data ?? '';
    const answer = async (text?: string) => {
      try {
        await ctx.answerCallbackQuery(text ? { text } : undefined);
      } catch (err) {
        console.error('answer callback:', err);
      }
    };
    try {
      if (ctx.chat?.type !== 'private' || !ctx.callbackQuery.message) {
        await answer();
        return;
      }
      const parts = data.split(':');
      if (parts.length !== 3) {
        await answer(MSG.staleButton);
        return;
      }
      const [, metric, dateISO] = parts;
      if (!isMetric(metric) || !isTimeMetric(metric)) {
        await answer(MSG.staleButton);
        return;
      }
      try {
        shiftDays(dateISO, 0);
      } catch {
        await answer(MSG.staleButton);
        return;
      }
      let link;
      try {
        link = await client.findLinkByTelegramId(String(ctx.from.id));
      } catch (err) {
        console.error('find link for now:', err);
        await answer(MSG.pbUnavailable);
        return;
      }
      if (!link) {
        await answer(MSG.noLink);
        return;
      }
      const chatId = ctx.chat.id;
      let pending;
      try {
        pending = await client.findPending(chatId);
      } catch (err) {
        console.error('find pending for now:', err);
        await answer(MSG.pbUnavailable);
        return;
      }
      if (
        !pending ||
        pending.metric !== metric ||
        pending.date !== dateISO ||
        Date.parse(pending.expires) <= now().getTime()
      ) {
        await answer(MSG.staleButton);
        return;
      }
      const value = localTime(now(), zoneName(link));
      try {
        await client.saveDay(link.user, dateISO, metric, value);
      } catch (err) {
        console.error(`save now ${dateISO} ${metric}:`, err);
        await answer(MSG.pbUnavailable);
        return;
      }
      await client.deletePendingByChat(chatId).catch(() => undefined);
      const saved = MSG.savedValue(LABELS[metric], value);
      await answer(saved);
      if (pending.question_message_id) {
        await edit(chatId, Number(pending.question_message_id), saved, new InlineKeyboard());
      } else {
        await send(ctx, chatId, saved);
      }
      await refreshCard(ctx, chatId, link, dateISO);
    } catch (err) {
      console.error('now callback:', err);
      await answer();
    }
  });

  bot.callbackQuery(/^x:/, async (ctx) => {
    if (!ctx.chat || ctx.chat.type !== 'private') { await ctx.answerCallbackQuery(); return; }
    const data = ctx.callbackQuery.data ?? '';
    try {
      if (ctx.chat?.type !== 'private' || !ctx.callbackQuery.message) {
        await ctx.answerCallbackQuery();
        return;
      }
      const chatId = ctx.chat.id;
      const parts = data.split(':');
      if (parts.length === 3) {
        await client.deletePendingIf(chatId, parts[1], parts[2]);
      } else {
        await client.deletePendingByChat(chatId);
      }
      await ctx.answerCallbackQuery({ text: MSG.cancelled });
      await edit(chatId, ctx.callbackQuery.message.message_id, MSG.cancelled);
    } catch (err) {
      console.error('cancel callback:', err);
      try {
        await ctx.answerCallbackQuery();
      } catch {
        // ignore
      }
    }
  });

  bot.on('callback_query', async (ctx) => {
    if (!ctx.chat || ctx.chat.type !== 'private') { await ctx.answerCallbackQuery(); return; }
    try {
      await ctx.answerCallbackQuery();
    } catch {
      // ignore
    }
  });

  bot.on('message:text', async (ctx) => {
    if (!(await requirePrivate(ctx))) return;
    const chatId = ctx.chat.id;
    let link;
    try {
      link = await client.findLinkByTelegramId(String(ctx.from.id));
    } catch (err) {
      console.error('find link:', err);
      await send(ctx, chatId, MSG.pbUnavailable);
      return;
    }
    if (!link) {
      await send(ctx, chatId, MSG.noLink);
      return;
    }
    let pending;
    try {
      pending = await client.findPending(chatId);
    } catch (err) {
      console.error('find pending:', err);
      await send(ctx, chatId, MSG.pbUnavailable);
      return;
    }
    if (!pending || Date.parse(pending.expires) <= now().getTime()) {
      await send(ctx, chatId, MSG.pickField);
      return;
    }
    let value: string;
    try {
      value = parseValue(pending.metric, ctx.message.text);
    } catch (err) {
      await send(ctx, chatId, `${LABELS[pending.metric]}: ${(err as Error).message}`);
      return;
    }
    try {
      await client.saveDay(link.user, pending.date, pending.metric, value);
    } catch (err) {
      console.error(`save day ${pending.date} ${pending.metric}:`, err);
      await send(ctx, chatId, MSG.pbUnavailable);
      return;
    }
    await client.deletePendingByChat(chatId).catch(() => undefined);
    await refreshCard(ctx, chatId, link, pending.date);
    await send(ctx, chatId, MSG.savedValue(LABELS[pending.metric], value));
  });

  bot.catch((err) => {
    console.error('bot error:', err);
  });

  return bot;
}

function cardInlineKeyboard(dateISO: string): InlineKeyboard {
  const kb = new InlineKeyboard();
  const rows = cardKeyboard(dateISO).inline_keyboard;
  rows.forEach((row, i) => {
    row.forEach((btn) => kb.text(btn.text, btn.callback_data));
    if (i < rows.length - 1) kb.row();
  });
  return kb;
}

function askInlineKeyboard(metric: Metric, dateISO: string): InlineKeyboard {
  const kb = new InlineKeyboard();
  askKeyboard(metric, dateISO).inline_keyboard[0].forEach((btn) => kb.text(btn.text, btn.callback_data));
  return kb;
}

function tzKeyboard(current: string): InlineKeyboard {
  const kb = new InlineKeyboard();
  MSG.tzChoices.forEach((zone) => {
    kb.text(zone === current ? `✓ ${zone}` : zone, `tz:${zone}`);
  });
  return kb;
}

function isNotModified(err: unknown): boolean {
  return err instanceof Error && err.message.toLowerCase().includes('message is not modified');
}

export async function runInactivity(deps: BotDeps): Promise<void> {
  const bot = new Bot<Context>(deps.cfg.botToken, {
    client: { environment: deps.cfg.telegramApiEnv },
  });
  await checkInactivity(
    deps.client,
    (deps.now ?? (() => new Date()))(),
    async (chatId, text) => {
      await bot.api.sendMessage(chatId, text);
    },
    deps.cfg.defaultTZ
  );
}

export { emptyValues, mergeValues, type Metric };

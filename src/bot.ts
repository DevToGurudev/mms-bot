import { Bot, Context, InlineKeyboard } from 'grammy';
import { cardMidFor, latestCardMid, withCard } from './cards';
import { parseZone, type Config } from './config';
import { isEditableDate, localDate, localTime, shiftDays, zoneOf } from './dates';
import { resolveTzArgument } from './geocode';
import { checkInactivity, parseInactivityDays } from './inactivity';
import { claimCode, ClaimReason, unlink } from './link';
import { PBClient, type Link, type Pending } from './pb';
import { pendingKind, type PendingKind } from './pending';
import {
  askKeyboard,
  cardKeyboard,
  emptyValues,
  isMetric,
  isTimeMetric,
  mergeValues,
  parseValue,
  renderCard,
  type Metric,
  type Values,
} from './sadhana';
import { LABELS, MSG, VALUE_HINTS } from './texts';

const PENDING_TTL_MS = 10 * 60 * 1000;

type PendingRecord = Pending & { id?: string };

export interface BotDeps {
  cfg: Config;
  client: PBClient;
  now?: () => Date;
}

export function createBot(deps: BotDeps, bot: Bot<Context>): Bot<Context> {
  const { cfg, client } = deps;
  const now = deps.now ?? (() => new Date());

  const send = async (
    chatId: number,
    text: string,
    markup?: InlineKeyboard
  ): Promise<number | undefined> => {
    try {
      const sent = await bot.api.sendMessage(
        chatId,
        text,
        markup ? { parse_mode: 'Markdown', reply_markup: markup } : { parse_mode: 'Markdown' }
      );
      return sent.message_id;
    } catch (err) {
      console.error(`send message to ${chatId}:`, err);
      return undefined;
    }
  };

  const sendTemp = async (
    _ctx: Context,
    chatId: number,
    text: string,
    markup?: InlineKeyboard
  ): Promise<number | undefined> => send(chatId, text, markup);

  const edit = async (
    chatId: number,
    messageId: number,
    text: string,
    markup?: InlineKeyboard
  ): Promise<boolean> => {
    try {
      await bot.api.editMessageText(
        chatId,
        messageId,
        text,
        markup ? { parse_mode: 'Markdown', reply_markup: markup } : { parse_mode: 'Markdown' }
      );
      return true;
    } catch (err) {
      if (isNotModified(err)) return true;
      console.error(`edit message ${messageId}:`, err);
      return false;
    }
  };

  const deleteMessage = async (chatId: number, messageId: number | undefined): Promise<void> => {
    if (messageId === undefined || !Number.isFinite(messageId) || messageId <= 0) return;
    try {
      await bot.api.deleteMessage(chatId, messageId);
    } catch {
      // best-effort: отказ Telegram (старое/чужое сообщение) не должен ронять handler
    }
  };

  const deleteMessages = async (
    chatId: number,
    ids: Array<number | undefined>
  ): Promise<void> => {
    const seen = new Set<number>();
    for (const raw of ids) {
      if (raw === undefined) continue;
      const messageId = Number(raw);
      if (!Number.isFinite(messageId) || messageId <= 0 || seen.has(messageId)) continue;
      seen.add(messageId);
      await deleteMessage(chatId, messageId);
    }
  };

  const answerCb = async (ctx: Context, text?: string): Promise<void> => {
    try {
      await ctx.answerCallbackQuery(text ? { text } : undefined);
    } catch (err) {
      console.error('answer callback:', err);
    }
  };

  const linkOf = async (ctx: Context, chatId: number, telegramId: string) => {
    try {
      const link = await client.findLinkByTelegramId(telegramId);
      if (!link) {
        await send(chatId, MSG.noLink);
        return null;
      }
      return link;
    } catch (err) {
      console.error('find link:', err);
      await send(chatId, MSG.pbUnavailable);
      return null;
    }
  };

  const zoneName = (link: { tz?: string }) => zoneOf(link.tz ?? '', cfg.defaultTZ);
  const daysOf = (link: { inactivity_days?: number }) => link.inactivity_days ?? 7;
  const footer = (link: { tz?: string; inactivity_days?: number }) =>
    MSG.cardFooter(zoneName(link), daysOf(link));

  const pendingQuestionId = (pending?: Pending | null): number | undefined => {
    const raw = pending?.question_message_id;
    if (!raw) return undefined;
    const mid = Number(raw);
    return Number.isFinite(mid) && mid > 0 ? mid : undefined;
  };

  const isExpired = (pending: Pending): boolean => {
    const expires = Date.parse(pending.expires);
    return !Number.isFinite(expires) || expires <= now().getTime();
  };

  const clearPending = async (
    chatId: number,
    pending?: Pending | null,
    userMessageId?: number
  ): Promise<void> => {
    await deleteMessages(chatId, [pendingQuestionId(pending), userMessageId]);
    try {
      await client.deletePendingByChat(chatId);
    } catch (err) {
      console.error('clear pending:', err);
    }
  };

  const discardPending = async (chatId: number): Promise<void> => {
    let pending: PendingRecord | null = null;
    try {
      pending = await client.findPending(chatId);
    } catch (err) {
      console.error('find pending:', err);
    }
    if (pending) await clearPending(chatId, pending);
  };

  const safeDate = (value: string | undefined, fallback: string): string => {
    if (!value) return fallback;
    try {
      shiftDays(value, 0);
      return value;
    } catch {
      return fallback;
    }
  };

  const cardDateOrToday = (link: Link): string =>
    safeDate(link.card_date, localDate(now(), zoneName(link)));

  const cardView = (link: Link, dateISO: string, values: Values, notice?: string) => ({
    text: renderCard(dateISO, values) + `\n\n${footer(link)}` + (notice ? `\n${notice}` : ''),
    kb: cardInlineKeyboard(dateISO),
  });

  const fieldPromptView = (metric: Metric, dateISO: string, error?: string) => ({
    text: error
      ? MSG.fieldPromptError(LABELS[metric], error)
      : MSG.fieldPrompt(LABELS[metric], VALUE_HINTS[metric]),
    kb: askInlineKeyboard(metric, dateISO),
  });

  const tzPromptView = (link: { tz?: string }, notice?: string) => ({
    text: notice ?? MSG.tzPrompt,
    kb: tzKeyboard(zoneName(link)),
  });

  const inactivityPromptView = (notice?: string) => ({
    text: notice ?? MSG.inactivityPrompt,
    kb: inactivityKeyboard(),
  });

  const settingsView = (link: Link) => ({
    text: MSG.settingsScreen(
      zoneName(link),
      daysOf(link) > 0 ? MSG.inactivityDays(daysOf(link)) : MSG.inactivityOff
    ),
    kb: settingsKeyboard(),
  });

  const startPendingMode = async (
    ctx: Context,
    chatId: number,
    data: { kind: PendingKind; metric?: Metric; date?: string },
    text: string,
    kb: InlineKeyboard,
    onError?: () => Promise<void>
  ): Promise<boolean> => {
    const mid = await sendTemp(ctx, chatId, text, kb);
    const expires = new Date(now().getTime() + PENDING_TTL_MS).toISOString();
    try {
      await client.savePending({
        chat_id: String(chatId),
        kind: data.kind,
        metric: data.metric,
        date: data.date,
        expires,
        question_message_id: mid ? String(mid) : undefined,
      });
      return true;
    } catch (err) {
      console.error(`save pending ${data.kind}:`, err);
      if (mid) await deleteMessages(chatId, [mid]);
      if (onError) await onError();
      else await send(chatId, MSG.pbUnavailable);
      return false;
    }
  };

  const updatePrompt = async (
    ctx: Context,
    chatId: number,
    pending: PendingRecord,
    text: string,
    kb: InlineKeyboard
  ): Promise<void> => {
    const mid = pendingQuestionId(pending);
    if (mid !== undefined) {
      const edited = await edit(chatId, mid, text, kb);
      if (edited) return;
    }
    const newMid = await sendTemp(ctx, chatId, text, kb);
    if (newMid === undefined) return;
    try {
      await client.savePending({
        chat_id: String(chatId),
        kind: pendingKind(pending),
        metric: pending.metric,
        date: pending.date,
        expires: pending.expires,
        question_message_id: String(newMid),
      });
    } catch (err) {
      console.error('update prompt message id:', err);
    }
  };

  const finalizeCard = async (
    chatId: number,
    link: Link,
    dateISO: string,
    pending?: Pending | null,
    userMessageId?: number,
    notice?: string
  ): Promise<void> => {
    let values: Values;
    try {
      values = await client.readDay(link.user, dateISO);
    } catch (err) {
      console.error(`read day ${dateISO}:`, err);
      let toClear = pending ?? undefined;
      if (!toClear) {
        try {
          toClear = (await client.findPending(chatId)) ?? undefined;
        } catch (findErr) {
          console.error('find pending for finalize:', findErr);
        }
      }
      await clearPending(chatId, toClear, userMessageId);
      await send(chatId, MSG.pbUnavailable);
      return;
    }

    const oldMid = cardMidFor(link.cards, dateISO, link);
    let toClear = pending ?? undefined;
    if (!toClear) {
      try {
        toClear = (await client.findPending(chatId)) ?? undefined;
      } catch (err) {
        console.error('find pending for finalize:', err);
      }
    }
    await clearPending(chatId, toClear, userMessageId);

    const view = cardView(link, dateISO, values, notice);
    const oldIsLast = oldMid !== undefined && oldMid === latestCardMid(link.cards, link);
    let mid: number | undefined;
    if (oldIsLast && oldMid !== undefined) {
      const edited = await edit(chatId, oldMid, view.text, view.kb);
      if (edited) mid = oldMid;
    }
    if (mid === undefined) {
      const sentMid = await send(chatId, view.text, view.kb);
      if (sentMid === undefined) return;
      mid = sentMid;
      if (oldMid !== undefined && oldMid !== mid) await deleteMessages(chatId, [oldMid]);
    }

    link.cards = withCard(link.cards, dateISO, mid);
    link.card_message_id = String(mid);
    link.card_date = dateISO;
    try {
      await client.updateLink(link.id, {
        cards: link.cards,
        card_message_id: link.card_message_id,
        card_date: dateISO,
      });
    } catch (err) {
      console.error('save card id:', err);
    }
  };

  const requirePrivate = async (ctx: Context): Promise<boolean> => {
    if (ctx.chat?.type === 'private' && ctx.from) return true;
    if (ctx.chat) await send(ctx.chat.id, MSG.privateOnly);
    return false;
  };

  const cardForDay = async (ctx: Context, shift: number) => {
    if (!(await requirePrivate(ctx))) return;
    const chatId = ctx.chat!.id;
    const telegramId = String(ctx.from!.id);
    const link = await linkOf(ctx, chatId, telegramId);
    if (!link) return;
    await deleteMessages(chatId, [ctx.message?.message_id]);
    const today = localDate(now(), zoneName(link));
    let dateISO = today;
    if (shift !== 0) {
      try {
        dateISO = shiftDays(today, shift);
      } catch (err) {
        console.error('shift date:', err);
        await send(chatId, MSG.pbUnavailable);
        return;
      }
    }
    await finalizeCard(chatId, link, dateISO);
  };

  bot.command('start', async (ctx) => {
    if (!(await requirePrivate(ctx))) return;
    const chatId = ctx.chat.id;
    const telegramId = String(ctx.from!.id);
    const arg = (ctx.match ?? '').trim().split(/\s+/)[0] ?? '';
    let link: Link | null = null;
    try {
      link = await client.findLinkByTelegramId(telegramId);
    } catch (err) {
      console.error('find link:', err);
      await send(chatId, MSG.pbUnavailable);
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
          if (result.reason === ClaimReason.Conflict) await send(chatId, MSG.conflict);
          else if (result.reason === ClaimReason.AccountLinked) await send(chatId, MSG.accountLinked);
          else await send(chatId, MSG.badCode);
          return;
        }
        if (result.link) link = result.link;
      } catch (err) {
        console.error('claim code:', err);
        await send(chatId, MSG.pbUnavailable);
        return;
      }
    }
    if (!link) {
      await send(chatId, MSG.startNoLink);
      return;
    }
    await deleteMessages(chatId, [ctx.message?.message_id]);
    await finalizeCard(chatId, link, localDate(now(), zoneName(link)));
  });

  bot.command('today', (ctx) => cardForDay(ctx, 0));
  bot.command('yesterday', (ctx) => cardForDay(ctx, -1));

  bot.command('tz', async (ctx) => {
    if (!(await requirePrivate(ctx))) return;
    const chatId = ctx.chat.id;
    const link = await linkOf(ctx, chatId, String(ctx.from!.id));
    if (!link) return;
    await deleteMessages(chatId, [ctx.message?.message_id]);
    await discardPending(chatId);
    const arg = (ctx.match ?? '').trim();
    if (!arg) {
      const view = tzPromptView(link);
      await startPendingMode(ctx, chatId, { kind: 'tz' }, view.text, view.kb);
      return;
    }
    const today = localDate(now(), zoneName(link));
    const resolution = await resolveTzArgument(arg);
    if (resolution.kind === 'ok') {
      try {
        await client.updateLink(link.id, { tz: resolution.zone });
      } catch (err) {
        console.error('update tz:', err);
        await send(chatId, MSG.pbUnavailable);
        return;
      }
      link.tz = resolution.zone;
      await finalizeCard(chatId, link, today);
      return;
    }
    const notice =
      resolution.kind === 'notfound'
        ? MSG.tzCityNotFound(resolution.city)
        : MSG.tzGeocodeUnavailable;
    await finalizeCard(chatId, link, today, undefined, undefined, notice);
  });

  bot.callbackQuery(/^tz:/, async (ctx) => {
    if (!ctx.chat || ctx.chat.type !== 'private') {
      await answerCb(ctx);
      return;
    }
    const chatId = ctx.chat.id;
    try {
      const data = ctx.callbackQuery.data ?? '';
      let zone: string;
      try {
        zone = parseZone(data.slice(3));
      } catch {
        await answerCb(ctx, MSG.tzInvalid);
        return;
      }
      let link: Link | null;
      try {
        link = await client.findLinkByTelegramId(String(ctx.from.id));
      } catch (err) {
        console.error('find link for tz callback:', err);
        await answerCb(ctx, MSG.pbUnavailable);
        return;
      }
      if (!link) {
        await answerCb(ctx, MSG.noLink);
        return;
      }
      try {
        await client.updateLink(link.id, { tz: zone });
      } catch (err) {
        console.error('update tz:', err);
        await answerCb(ctx, MSG.pbUnavailable);
        return;
      }
      link.tz = zone;
      let pending: PendingRecord | null = null;
      try {
        pending = await client.findPending(chatId);
      } catch (err) {
        console.error('find pending for tz callback:', err);
      }
      await answerCb(ctx, MSG.tzSavedPlain(zone));
      await finalizeCard(chatId, link, cardDateOrToday(link), pending ?? undefined);
    } catch (err) {
      console.error('tz callback:', err);
      await answerCb(ctx);
    }
  });

  bot.command('settings', async (ctx) => {
    if (!(await requirePrivate(ctx))) return;
    const chatId = ctx.chat.id;
    const link = await linkOf(ctx, chatId, String(ctx.from!.id));
    if (!link) return;
    await deleteMessages(chatId, [ctx.message?.message_id]);
    await discardPending(chatId);
    const view = settingsView(link);
    await startPendingMode(ctx, chatId, { kind: 'settings' }, view.text, view.kb);
  });

  bot.command('inactivity', async (ctx) => {
    if (!(await requirePrivate(ctx))) return;
    const chatId = ctx.chat.id;
    const link = await linkOf(ctx, chatId, String(ctx.from!.id));
    if (!link) return;
    await deleteMessages(chatId, [ctx.message?.message_id]);
    await discardPending(chatId);
    const arg = (ctx.match ?? '').trim().split(/\s+/)[0] ?? '';
    const today = localDate(now(), zoneName(link));
    if (!arg) {
      const view = inactivityPromptView();
      await startPendingMode(ctx, chatId, { kind: 'inactivity' }, view.text, view.kb);
      return;
    }
    const days = parseInactivityDays(arg);
    if (days === null) {
      await finalizeCard(chatId, link, today, undefined, undefined, MSG.inactivityUsage);
      return;
    }
    try {
      await client.updateLink(link.id, { inactivity_days: days });
    } catch (err) {
      console.error('update inactivity_days:', err);
      await send(chatId, MSG.pbUnavailable);
      return;
    }
    link.inactivity_days = days;
    await finalizeCard(chatId, link, today);
  });

  bot.callbackQuery(/^i:/, async (ctx) => {
    if (!ctx.chat || ctx.chat.type !== 'private') {
      await answerCb(ctx);
      return;
    }
    const chatId = ctx.chat.id;
    try {
      const days = parseInactivityDays((ctx.callbackQuery.data ?? '').slice(2));
      if (days === null) {
        await answerCb(ctx, MSG.inactivityUsage);
        return;
      }
      let link: Link | null;
      try {
        link = await client.findLinkByTelegramId(String(ctx.from.id));
      } catch (err) {
        console.error('find link for inactivity callback:', err);
        await answerCb(ctx, MSG.pbUnavailable);
        return;
      }
      if (!link) {
        await answerCb(ctx, MSG.noLink);
        return;
      }
      try {
        await client.updateLink(link.id, { inactivity_days: days });
      } catch (err) {
        console.error('update inactivity_days:', err);
        await answerCb(ctx, MSG.pbUnavailable);
        return;
      }
      link.inactivity_days = days;
      let pending: PendingRecord | null = null;
      try {
        pending = await client.findPending(chatId);
      } catch (err) {
        console.error('find pending for inactivity callback:', err);
      }
      await answerCb(ctx, days === 0 ? MSG.inactivityDisabled : MSG.inactivitySaved(days));
      await finalizeCard(chatId, link, cardDateOrToday(link), pending ?? undefined);
    } catch (err) {
      console.error('inactivity callback:', err);
      await answerCb(ctx);
    }
  });

  bot.callbackQuery(/^s:/, async (ctx) => {
    if (!ctx.chat || ctx.chat.type !== 'private') {
      await answerCb(ctx);
      return;
    }
    const chatId = ctx.chat.id;
    try {
      await answerCb(ctx);
      let link: Link | null;
      try {
        link = await client.findLinkByTelegramId(String(ctx.from.id));
      } catch (err) {
        console.error('find link for settings callback:', err);
        await send(chatId, MSG.pbUnavailable);
        return;
      }
      if (!link) {
        await send(chatId, MSG.noLink);
        return;
      }
      const what = (ctx.callbackQuery.data ?? '').slice(2);
      await deleteMessages(chatId, [ctx.callbackQuery.message?.message_id]);
      await discardPending(chatId);
      if (what === 'card') {
        await finalizeCard(chatId, link, cardDateOrToday(link));
        return;
      }
      if (what === 'tz') {
        const view = tzPromptView(link);
        await startPendingMode(ctx, chatId, { kind: 'tz' }, view.text, view.kb);
        return;
      }
      if (what === 'inactivity') {
        const view = inactivityPromptView();
        await startPendingMode(ctx, chatId, { kind: 'inactivity' }, view.text, view.kb);
      }
    } catch (err) {
      console.error('settings callback:', err);
    }
  });

  bot.command('unlink', async (ctx) => {
    if (!(await requirePrivate(ctx))) return;
    const chatId = ctx.chat.id;
    const telegramId = String(ctx.from!.id);
    try {
      const link = await client.findLinkByTelegramId(telegramId);
      if (!link) {
        await deleteMessages(chatId, [ctx.message?.message_id]);
        await send(chatId, MSG.nothingToUnlink);
        return;
      }
      let pending: PendingRecord | null = null;
      try {
        pending = await client.findPending(chatId);
      } catch (err) {
        console.error('find pending for unlink:', err);
      }
      const cardIds: Array<number | undefined> = [];
      for (const raw of Object.values(link.cards ?? {})) {
        const mid = Number(raw);
        if (Number.isFinite(mid) && mid > 0) cardIds.push(mid);
      }
      const legacyMid = Number(link.card_message_id ?? '');
      if (Number.isFinite(legacyMid) && legacyMid > 0) cardIds.push(legacyMid);
      const questionMid = pendingQuestionId(pending);
      if (questionMid !== undefined) cardIds.push(questionMid);

      const unlinked = await unlink(client, telegramId);
      if (!unlinked) {
        await deleteMessages(chatId, [ctx.message?.message_id]);
        await send(chatId, MSG.nothingToUnlink);
        return;
      }
      await deleteMessages(chatId, [...cardIds, ctx.message?.message_id]);
      try {
        await client.deletePendingByChat(chatId);
      } catch (err) {
        console.error('clear pending on unlink:', err);
      }
      await send(chatId, MSG.unlinked);
    } catch (err) {
      console.error('unlink:', err);
      await send(chatId, MSG.pbUnavailable);
    }
  });

  bot.callbackQuery(/^f:/, async (ctx) => {
    if (!ctx.chat || ctx.chat.type !== 'private') {
      await answerCb(ctx);
      return;
    }
    const chatId = ctx.chat.id;
    try {
      const data = ctx.callbackQuery.data ?? '';
      const parts = data.split(':');
      if (parts.length !== 3) {
        await answerCb(ctx, MSG.staleButton);
        return;
      }
      const [, metric, dateISO] = parts;
      if (!isMetric(metric)) {
        await answerCb(ctx, MSG.staleButton);
        return;
      }
      try {
        shiftDays(dateISO, 0);
      } catch {
        await answerCb(ctx, MSG.staleButton);
        return;
      }
      let link: Link | null;
      try {
        link = await client.findLinkByTelegramId(String(ctx.from.id));
      } catch (err) {
        console.error('find link for callback:', err);
        await answerCb(ctx, MSG.pbUnavailable);
        return;
      }
      if (!link) {
        await answerCb(ctx, MSG.noLink);
        return;
      }
      if (!isEditableDate(dateISO, localDate(now(), zoneName(link)))) {
        await answerCb(ctx, MSG.staleButton);
        return;
      }
      await discardPending(chatId);
      const view = fieldPromptView(metric, dateISO);
      const started = await startPendingMode(
        ctx,
        chatId,
        { kind: 'field', metric, date: dateISO },
        view.text,
        view.kb,
        () => answerCb(ctx, MSG.pbUnavailable)
      );
      if (!started) return;
      await answerCb(ctx, MSG.fieldSelected(LABELS[metric]));
    } catch (err) {
      console.error('field callback:', err);
      await answerCb(ctx);
    }
  });

  bot.callbackQuery(/^n:/, async (ctx) => {
    if (!ctx.chat || ctx.chat.type !== 'private') {
      await answerCb(ctx);
      return;
    }
    const chatId = ctx.chat.id;
    try {
      const data = ctx.callbackQuery.data ?? '';
      const parts = data.split(':');
      if (parts.length !== 3) {
        await answerCb(ctx, MSG.staleButton);
        return;
      }
      const [, metric, dateISO] = parts;
      if (!isMetric(metric) || !isTimeMetric(metric)) {
        await answerCb(ctx, MSG.staleButton);
        return;
      }
      try {
        shiftDays(dateISO, 0);
      } catch {
        await answerCb(ctx, MSG.staleButton);
        return;
      }
      let link: Link | null;
      try {
        link = await client.findLinkByTelegramId(String(ctx.from.id));
      } catch (err) {
        console.error('find link for now:', err);
        await answerCb(ctx, MSG.pbUnavailable);
        return;
      }
      if (!link) {
        await answerCb(ctx, MSG.noLink);
        return;
      }
      if (!isEditableDate(dateISO, localDate(now(), zoneName(link)))) {
        await answerCb(ctx, MSG.staleButton);
        return;
      }
      let pending: PendingRecord | null;
      try {
        pending = await client.findPending(chatId);
      } catch (err) {
        console.error('find pending for now:', err);
        await answerCb(ctx, MSG.pbUnavailable);
        return;
      }
      if (
        !pending ||
        pendingKind(pending) !== 'field' ||
        pending.metric !== metric ||
        pending.date !== dateISO
      ) {
        await answerCb(ctx, MSG.staleButton);
        return;
      }
      if (isExpired(pending)) {
        await discardPending(chatId);
        await answerCb(ctx, MSG.staleButton);
        return;
      }
      const value = localTime(now(), zoneName(link));
      try {
        await client.saveDay(link.user, dateISO, metric, value);
      } catch (err) {
        console.error(`save now ${dateISO} ${metric}:`, err);
        await answerCb(ctx, MSG.pbUnavailable);
        return;
      }
      await answerCb(ctx, MSG.savedValuePlain(LABELS[metric], value));
      await finalizeCard(chatId, link, dateISO, pending);
    } catch (err) {
      console.error('now callback:', err);
      await answerCb(ctx);
    }
  });

  bot.callbackQuery(/^x:/, async (ctx) => {
    if (!ctx.chat || ctx.chat.type !== 'private') {
      await answerCb(ctx);
      return;
    }
    const chatId = ctx.chat.id;
    try {
      await answerCb(ctx, MSG.cancelled);
      let link: Link | null = null;
      try {
        link = await client.findLinkByTelegramId(String(ctx.from.id));
      } catch (err) {
        console.error('find link for cancel:', err);
      }
      let pending: PendingRecord | null = null;
      try {
        pending = await client.findPending(chatId);
      } catch (err) {
        console.error('find pending for cancel:', err);
      }
      if (!link) {
        await clearPending(chatId, pending ?? undefined, ctx.callbackQuery.message?.message_id);
        return;
      }
      const today = localDate(now(), zoneName(link));
      const pendingDate =
        pending && pendingKind(pending) === 'field' ? pending.date : undefined;
      const dateISO = safeDate(pendingDate ?? link.card_date, today);
      await finalizeCard(
        chatId,
        link,
        dateISO,
        pending ?? undefined,
        ctx.callbackQuery.message?.message_id
      );
    } catch (err) {
      console.error('cancel callback:', err);
      await answerCb(ctx);
    }
  });

  bot.on('callback_query', async (ctx) => {
    if (!ctx.chat || ctx.chat.type !== 'private') {
      await answerCb(ctx);
      return;
    }
    await answerCb(ctx);
  });

  bot.on('message:text', async (ctx) => {
    if (!(await requirePrivate(ctx))) return;
    const chatId = ctx.chat.id;
    const userMessageId = ctx.message.message_id;
    let link: Link | null;
    try {
      link = await client.findLinkByTelegramId(String(ctx.from.id));
    } catch (err) {
      console.error('find link:', err);
      await send(chatId, MSG.pbUnavailable);
      return;
    }
    if (!link) {
      await send(chatId, MSG.noLink);
      return;
    }
    let pending: PendingRecord | null;
    try {
      pending = await client.findPending(chatId);
    } catch (err) {
      console.error('find pending:', err);
      await send(chatId, MSG.pbUnavailable);
      return;
    }
    if (!pending || isExpired(pending)) {
      if (pending) await clearPending(chatId, pending, userMessageId);
      else await deleteMessages(chatId, [userMessageId]);
      await sendTemp(ctx, chatId, MSG.pickField);
      return;
    }

    const kind = pendingKind(pending);
    const today = localDate(now(), zoneName(link));

    if (kind === 'field') {
      if (!pending.metric || !isMetric(pending.metric) || !pending.date) {
        await clearPending(chatId, pending, userMessageId);
        await sendTemp(ctx, chatId, MSG.pickField);
        return;
      }
      const metric = pending.metric;
      const dateISO = pending.date;
      let value: string;
      try {
        value = parseValue(metric, ctx.message.text);
      } catch (err) {
        const view = fieldPromptView(metric, dateISO, (err as Error).message);
        await updatePrompt(ctx, chatId, pending, view.text, view.kb);
        await deleteMessages(chatId, [userMessageId]);
        return;
      }
      try {
        await client.saveDay(link.user, dateISO, metric, value);
      } catch (err) {
        console.error(`save day ${dateISO} ${metric}:`, err);
        await send(chatId, MSG.pbUnavailable);
        return;
      }
      await finalizeCard(chatId, link, dateISO, pending, userMessageId);
      return;
    }

    if (kind === 'tz') {
      const resolution = await resolveTzArgument(ctx.message.text);
      if (resolution.kind === 'ok') {
        try {
          await client.updateLink(link.id, { tz: resolution.zone });
        } catch (err) {
          console.error('update tz:', err);
          await send(chatId, MSG.pbUnavailable);
          return;
        }
        link.tz = resolution.zone;
        await finalizeCard(chatId, link, cardDateOrToday(link), pending, userMessageId);
        return;
      }
      const view = tzPromptView(
        link,
        resolution.kind === 'notfound'
          ? MSG.tzCityNotFound(resolution.city)
          : MSG.tzGeocodeUnavailable
      );
      await updatePrompt(ctx, chatId, pending, view.text, view.kb);
      await deleteMessages(chatId, [userMessageId]);
      return;
    }

    if (kind === 'inactivity') {
      const arg = ctx.message.text.trim().split(/\s+/)[0] ?? '';
      const days = parseInactivityDays(arg);
      if (days === null) {
        const view = inactivityPromptView(MSG.inactivityUsage);
        await updatePrompt(ctx, chatId, pending, view.text, view.kb);
        await deleteMessages(chatId, [userMessageId]);
        return;
      }
      try {
        await client.updateLink(link.id, { inactivity_days: days });
      } catch (err) {
        console.error('update inactivity_days:', err);
        await send(chatId, MSG.pbUnavailable);
        return;
      }
      link.inactivity_days = days;
      await finalizeCard(chatId, link, cardDateOrToday(link), pending, userMessageId);
      return;
    }

    // settings или неизвестный вид pending: убираем временные сообщения и подсказываем поле
    await clearPending(chatId, pending, userMessageId);
    await sendTemp(ctx, chatId, MSG.pickField);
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
  askKeyboard(metric, dateISO).inline_keyboard[0].forEach((btn) =>
    kb.text(btn.text, btn.callback_data)
  );
  return kb;
}

function tzKeyboard(current: string): InlineKeyboard {
  const kb = new InlineKeyboard();
  MSG.tzChoices.forEach((zone) => {
    kb.text(zone === current ? `✓ ${zone}` : zone, `tz:${zone}`);
  });
  kb.row().text('Отмена', 'x:cancel');
  return kb;
}

function inactivityKeyboard(): InlineKeyboard {
  const kb = new InlineKeyboard();
  for (const days of [0, 3, 7, 14, 30]) {
    kb.text(String(days), `i:${days}`);
  }
  kb.row().text('Отмена', 'x:cancel');
  return kb;
}

function settingsKeyboard(): InlineKeyboard {
  return new InlineKeyboard()
    .text('Часовой пояс', 's:tz')
    .text('Напоминание', 's:inactivity')
    .row()
    .text('Карточка дня', 's:card');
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
      await bot.api.sendMessage(chatId, text, { parse_mode: 'Markdown' });
    },
    deps.cfg.defaultTZ
  );
}

export { emptyValues, mergeValues, type Metric };

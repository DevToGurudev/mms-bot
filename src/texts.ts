import type { Metric } from './sadhana';

/** Все тексты, которые видит пользователь бота — в одном файле. */

export const LABELS: Record<Metric, string> = {
  wake_up_time: 'Подъём',
  japa_rounds: 'Круги',
  rounds_completed_time: 'Окончание кругов',
  reading_minutes: 'Чтение',
  lecture_minutes: 'Лекция',
  sleep_time: 'Сон',
};

export const SHORT_LABELS: Record<Metric, string> = {
  wake_up_time: 'Подъём',
  japa_rounds: 'Круги',
  rounds_completed_time: 'Окончание',
  reading_minutes: 'Чтение',
  lecture_minutes: 'Лекция',
  sleep_time: 'Сон',
};

export const MONTHS = [
  'января', 'февраля', 'марта', 'апреля', 'мая', 'июня',
  'июля', 'августа', 'сентября', 'октября', 'ноября', 'декабря',
];

export const BUTTON_CANCEL = 'Отмена';
export const BUTTON_NOW = 'Сейчас';

export const CARD_EMPTY = '—';
export const MINUTES_SUFFIX = ' мин';

export function cardTitle(day: number, monthName: string): string {
  return `Садхана · ${day} ${monthName}`;
}


export const ERRORS = {
  emptyValue: 'пустое значение',
  timeFormat: 'формат ЧЧ:ММ',
  unknownMetric: 'неизвестное поле',
  integerRange: (max: number) => `целое число от 0 до ${max}`,
};

export const INACTIVITY_PING = 'Давно не заполняли садхану. Карточка дня — /today.';

export const MSG = {
  startNoLink:
    'Чтобы подключить аккаунт, откройте портал, страницу «Мой профиль» и нажмите «🔗». Получите ссылку для привязки и перейдите по ней',
  conflict:
    'Этот Telegram уже привязан к другому аккаунту. Сначала отвяжите его командой /unlink под текущим аккаунтом.',
  accountLinked:
    'Этот аккаунт уже привязан к другому Telegram. Отвяжите его на портале или командой /unlink в старом Telegram, затем получите новый код.',
  privateOnly: 'Бот работает только в личных сообщениях.',
  badCode:
    'Код недействителен или истёк. Получите новый на странице «Мой профиль» на портале.',
  unlinked:
    'Telegram отвязан. Чтобы подключить снова, получите ссылку на портале, страница «Мой профиль».',
  noLink: 'Этот Telegram ещё не привязан. Получите ссылку на портале, страница «Мой профиль».',
  nothingToUnlink: 'Нечего отвязывать: этот Telegram не привязан.',
  tzFooter: (zone: string) => `Часовой пояс: ${zone} — /tz, если он не ваш.`,
  tzAsk: (zone: string) =>
    `Часовой пояс: ${zone}\nВыберите другой или отправьте /tz <зона или город>, например /tz Asia/Dubai или /tz Дели.`,
  tzSaved: (zone: string) => `Часовой пояс: ${zone}`,
  tzInvalid: 'Неизвестный часовой пояс. Пример: /tz Asia/Dubai. Значение не изменено.',
  tzCityNotFound: (city: string) =>
    `Город «${city}» не найден. Проверьте название или укажите зону: /tz Asia/Dubai. Значение не изменено.`,
  tzGeocodeUnavailable:
    'Не удалось проверить город — сервис геокодинга недоступен. Попробуйте позже или укажите зону: /tz Asia/Dubai.',
  tzChoices: ['Europe/Moscow', 'Asia/Kolkata', 'UTC'],
  pbUnavailable: 'PocketBase сейчас недоступен — ничего не сохранено. Повторите позже.',
  pickField: 'Выберите поле на карточке — /today.',
  cancelled: 'Отменено.',
  askValue: (label: string) => `${label}: отправьте значение.`,
  fieldSelected: (label: string) => `Поле «${label}»`,
  savedValue: (label: string, value: string) =>
    `✅ ${label} ${value}`,
  staleButton: 'Кнопка устарела — откройте /today.',
  settings: (zone: string, reminder: string) =>
    `Настройки:\nЧасовой пояс: ${zone} — /tz\nНапоминание: ${reminder} — /inactivity <число>\nОтвязка: /unlink`,
  inactivityDays: (days: number) => `${days} дн. без записи`,
  inactivityOff: 'выключено',
  inactivitySaved: (days: number) => `Напоминание: ${days} дн. без записи.`,
  inactivityUsage: 'Укажите число дней от 0 до 365: /inactivity 7. 0 — выключить.',
  inactivityDisabled: 'Напоминание выключено.',
};

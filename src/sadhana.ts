import {
  BUTTON_CANCEL,
  BUTTON_NOW,
  CARD_EMPTY,
  ERRORS,
  LABELS,
  MINUTES_SUFFIX,
  MONTHS,
  SHORT_LABELS,
  cardTitle,
  escapeMarkdown,
} from './texts';

export const METRICS = [
  'wake_up_time',
  'japa_rounds',
  'rounds_completed_time',
  'reading_minutes',
  'lecture_minutes',
  'sleep_time',
] as const;

export type Metric = (typeof METRICS)[number];
export type Values = Record<Metric, string>;

export { LABELS, SHORT_LABELS };

export function isMetric(value: string): value is Metric {
  return (METRICS as readonly string[]).includes(value);
}

export const TIME_METRICS = ['wake_up_time', 'rounds_completed_time', 'sleep_time'] as const;

export function isTimeMetric(metric: Metric): boolean {
  return (TIME_METRICS as readonly string[]).includes(metric);
}

export function emptyValues(): Values {
  return Object.fromEntries(METRICS.map((m) => [m, ''])) as Values;
}

const timePattern = /^(\d{1,2}):([0-5]\d)$/;
const integerPattern = /^\d{1,4}$/;

export function parseValue(metric: Metric, raw: string): string {
  const value = raw.trim();
  if (!value) throw new Error(ERRORS.emptyValue);
  if (isTimeMetric(metric)) {
    const match = timePattern.exec(value);
    if (!match) throw new Error(ERRORS.timeFormat);
    const hour = Number(match[1]);
    if (hour > 23) throw new Error(ERRORS.timeFormat);
    return `${String(hour).padStart(2, '0')}:${match[2]}`;
  }
  if (metric === 'japa_rounds') return String(wholeNumber(value, 100));
  if (metric === 'reading_minutes' || metric === 'lecture_minutes') {
    return String(wholeNumber(value, 1440));
  }
  throw new Error(ERRORS.unknownMetric);
}

function wholeNumber(value: string, max: number): number {
  if (!integerPattern.test(value)) throw new Error(ERRORS.integerRange(max));
  const number = Number(value);
  if (number > max) throw new Error(ERRORS.integerRange(max));
  return number;
}

export function mergeValues(values: Values, metric: Metric, value: string): Values {
  return { ...values, [metric]: value };
}

export function renderCard(dateISO: string, values: Values): string {
  const [, month, day] = dateISO.split('-').map(Number);
  const lines = [cardTitle(day, MONTHS[month - 1])];
  for (const metric of METRICS) {
    lines.push(`${escapeMarkdown(LABELS[metric])}: ${cardValue(metric, values[metric])}`);
  }
  return lines.join('\n');
}

function cardValue(metric: Metric, value: string): string {
  if (!value) return CARD_EMPTY;
  const escaped = escapeMarkdown(value);
  if (metric === 'reading_minutes' || metric === 'lecture_minutes') return `${escaped}${MINUTES_SUFFIX}`;
  return escaped;
}

export function cardKeyboard(dateISO: string) {
  const rows: { text: string; callback_data: string }[][] = [];
  for (let i = 0; i < METRICS.length; i += 3) {
    rows.push(
      METRICS.slice(i, i + 3).map((metric) => ({
        text: SHORT_LABELS[metric],
        callback_data: `f:${metric}:${dateISO}`,
      }))
    );
  }
  return { inline_keyboard: rows };
}

export function askKeyboard(metric: Metric, dateISO: string) {
  const cancel = { text: BUTTON_CANCEL, callback_data: `x:${metric}:${dateISO}` };
  const buttons = isTimeMetric(metric)
    ? [{ text: BUTTON_NOW, callback_data: `n:${metric}:${dateISO}` }, cancel]
    : [cancel];
  return { inline_keyboard: [buttons] };
}

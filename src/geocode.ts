import { parseZone } from './config';

const GEOCODE_URL = 'https://geocoding-api.open-meteo.com/v1/search';
const TIMEOUT_MS = 5000;

export type GeocodeErrorKind = 'notfound' | 'unavailable';

export class GeocodeError extends Error {
  kind: GeocodeErrorKind;
  constructor(kind: GeocodeErrorKind, message: string) {
    super(message);
    this.kind = kind;
  }
}

export type TzResolution =
  | { kind: 'ok'; zone: string }
  | { kind: 'notfound'; city: string }
  | { kind: 'unavailable' };

export async function zoneForCity(
  city: string,
  fetchImpl: typeof fetch = fetch
): Promise<string> {
  const name = city.trim();
  if (!name) throw new GeocodeError('notfound', `empty city "${city}"`);
  const query = new URLSearchParams({
    name,
    count: '1',
    language: 'ru',
    format: 'json',
  });
  let res: Response;
  try {
    res = await fetchImpl(`${GEOCODE_URL}?${query.toString()}`, {
      signal: AbortSignal.timeout(TIMEOUT_MS),
    });
  } catch (err) {
    throw new GeocodeError(
      'unavailable',
      `geocoding request failed for "${name}": ${(err as Error).message}`
    );
  }
  if (!res.ok) {
    throw new GeocodeError('unavailable', `geocoding ${res.status} for "${name}"`);
  }
  let data: { results?: { timezone?: string }[] };
  try {
    data = (await res.json()) as { results?: { timezone?: string }[] };
  } catch {
    throw new GeocodeError('unavailable', `geocoding bad json for "${name}"`);
  }
  const zone = data.results?.[0]?.timezone;
  if (!zone) throw new GeocodeError('notfound', `city not found: "${name}"`);
  try {
    return parseZone(zone);
  } catch {
    throw new GeocodeError('notfound', `city "${name}" has invalid zone "${zone}"`);
  }
}

export async function resolveTzArgument(
  arg: string,
  fetchImpl: typeof fetch = fetch
): Promise<TzResolution> {
  const raw = arg.trim();
  const first = raw.split(/\s+/)[0] ?? '';
  try {
    return { kind: 'ok', zone: parseZone(first) };
  } catch {
    // not an IANA zone — try a city name
  }
  try {
    return { kind: 'ok', zone: await zoneForCity(raw, fetchImpl) };
  } catch (err) {
    if (err instanceof GeocodeError && err.kind === 'unavailable') {
      return { kind: 'unavailable' };
    }
    return { kind: 'notfound', city: raw };
  }
}

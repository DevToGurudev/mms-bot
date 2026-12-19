import { describe, expect, it, vi } from 'vitest';
import { resolveTzArgument, zoneForCity } from '../src/geocode';

const jsonFetch = (body: unknown, status = 200) =>
  vi.fn(async (_url: Parameters<typeof fetch>[0], _init?: Parameters<typeof fetch>[1]) =>
    new Response(JSON.stringify(body), { status }));
const asFetch = (fn: ReturnType<typeof jsonFetch>) => fn as unknown as typeof fetch;

describe('zoneForCity', () => {
  it('returns the IANA zone from the first result', async () => {
    await expect(zoneForCity('Дели', asFetch(jsonFetch({ results: [{ timezone: 'Asia/Kolkata' }] })))).resolves.toBe('Asia/Kolkata');
  });

  it('asks for one result in Russian', async () => {
    const fetchImpl = jsonFetch({ results: [{ timezone: 'Asia/Kolkata' }] });
    await zoneForCity('Дели', asFetch(fetchImpl));
    const url = new URL(fetchImpl.mock.calls[0][0] as string);
    expect(url.origin + url.pathname).toBe('https://geocoding-api.open-meteo.com/v1/search');
    expect(url.searchParams.get('name')).toBe('Дели');
    expect(url.searchParams.get('count')).toBe('1');
    expect(url.searchParams.get('language')).toBe('ru');
  });

  it('throws notfound when there are no results', async () => {
    await expect(zoneForCity('Абхазия', asFetch(jsonFetch({ results: [] })))).rejects.toMatchObject({ kind: 'notfound' });
  });

  it('throws unavailable on HTTP error', async () => {
    await expect(zoneForCity('Дели', asFetch(jsonFetch({ error: true }, 503)))).rejects.toMatchObject({ kind: 'unavailable' });
  });

  it('throws unavailable when the request fails (timeout, network)', async () => {
    const fetchImpl = vi.fn(async () => { throw new DOMException('aborted', 'AbortError'); });
    await expect(zoneForCity('Дели', asFetch(fetchImpl))).rejects.toMatchObject({ kind: 'unavailable' });
  });

  it('throws unavailable on bad json', async () => {
    const fetchImpl = vi.fn(async (_url: Parameters<typeof fetch>[0], _init?: Parameters<typeof fetch>[1]) =>
      new Response('not json', { status: 200 }));
    await expect(zoneForCity('Дели', asFetch(fetchImpl))).rejects.toMatchObject({ kind: 'unavailable' });
  });

  it('throws notfound for an empty city without calling fetch', async () => {
    const fetchImpl = vi.fn();
    await expect(zoneForCity('  ', asFetch(fetchImpl))).rejects.toMatchObject({ kind: 'notfound' });
    expect(fetchImpl).not.toHaveBeenCalled();
  });

  it('throws notfound when the response zone is invalid', async () => {
    await expect(zoneForCity('Олимп', asFetch(jsonFetch({ results: [{ timezone: 'Mars/Olympus' }] })))).rejects.toMatchObject({ kind: 'notfound' });
  });
});

describe('resolveTzArgument', () => {
  it('parses an IANA zone without calling geocoding', async () => {
    const fetchImpl = vi.fn();
    await expect(resolveTzArgument('Asia/Dubai', asFetch(fetchImpl))).resolves.toEqual({ kind: 'ok', zone: 'Asia/Dubai' });
    expect(fetchImpl).not.toHaveBeenCalled();
  });

  it('geocodes a city name', async () => {
    await expect(resolveTzArgument('Дели', asFetch(jsonFetch({ results: [{ timezone: 'Asia/Kolkata' }] })))).resolves.toEqual({ kind: 'ok', zone: 'Asia/Kolkata' });
  });

  it('geocodes a multi-word city as a whole', async () => {
    const fetchImpl = jsonFetch({ results: [{ timezone: 'America/Los_Angeles' }] });
    await expect(resolveTzArgument('Los Angeles', asFetch(fetchImpl))).resolves.toEqual({ kind: 'ok', zone: 'America/Los_Angeles' });
    expect(new URL(fetchImpl.mock.calls[0][0] as string).searchParams.get('name')).toBe('Los Angeles');
  });

  it('reports notfound for an unknown city', async () => {
    await expect(resolveTzArgument('Абхазия', asFetch(jsonFetch({ results: [] })))).resolves.toEqual({ kind: 'notfound', city: 'Абхазия' });
  });

  it('reports notfound for an empty argument without calling geocoding', async () => {
    const fetchImpl = vi.fn();
    await expect(resolveTzArgument('', asFetch(fetchImpl))).resolves.toEqual({ kind: 'notfound', city: '' });
    expect(fetchImpl).not.toHaveBeenCalled();
  });

  it('reports unavailable when geocoding fails', async () => {
    await expect(resolveTzArgument('Дели', asFetch(jsonFetch({}, 503)))).resolves.toEqual({ kind: 'unavailable' });
  });
});

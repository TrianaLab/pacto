/**
 * The shared time range (#600 P22b, amendment 26i): one URL value for every time filter.
 * A preset key (1h, 24h, 7d, 30d, 90d, all) or a custom range `from..to` of UTC instants
 * to the minute (either side may be open). Unknown text reads as the default.
 */

export const TIME_PRESETS = [
  { value: '1h', label: 'Last hour', ms: 3_600_000 },
  { value: '24h', label: 'Last 24 hours', ms: 86_400_000 },
  { value: '7d', label: 'Last 7 days', ms: 7 * 86_400_000 },
  { value: '30d', label: 'Last 30 days', ms: 30 * 86_400_000 },
  { value: '90d', label: 'Last 90 days', ms: 90 * 86_400_000 },
  { value: 'all', label: 'All time', ms: 0 },
] as const;

export type TimeBounds = { from?: number; to?: number; custom: boolean; preset?: string };

/** isoMinute is an instant as the URL keeps it: UTC, to the minute. */
export function isoMinute(ms: number): string {
  return new Date(ms).toISOString().slice(0, 16) + 'Z';
}

/** customRange is the URL value of a range; an open side stays empty. */
export function customRange(from?: number, to?: number): string {
  return `${from === undefined ? '' : isoMinute(from)}..${to === undefined ? '' : isoMinute(to)}`;
}

/** timeBounds reads a URL value into instants against `now`; a bad value is `fallback`. */
export function timeBounds(v: string | undefined, now: number = Date.now(), fallback = '24h'): TimeBounds {
  if (v?.includes('..')) {
    const [a, b] = v.split('..');
    const from = a ? Date.parse(a) : undefined;
    const to = b ? Date.parse(b) : undefined;
    const ok = !Number.isNaN(from) && !Number.isNaN(to) && (a || b) && (from === undefined || to === undefined || from <= to);
    if (ok) return { from, to, custom: true };
  }
  const p = TIME_PRESETS.find((x) => x.value === v) ?? TIME_PRESETS.find((x) => x.value === fallback) ?? TIME_PRESETS[1];
  return { from: p.ms ? now - p.ms : undefined, to: undefined, custom: false, preset: p.value };
}

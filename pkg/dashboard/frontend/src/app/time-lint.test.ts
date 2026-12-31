// One clock (W38, RC34): every time a person reads goes through the one 24 h formatter (localStamp, asOfText, localClock)
// and every duration through durText (kit/kit.ts). This walks every source under src/: a page that renders a raw ISO
// time, a locale-dependent date or a Go duration fails here.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { parse } from 'svelte/compiler';

const SRC = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (f === 'generated' ? [] : files(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
// the formatters themselves
const FORMATTERS = new Set(['app/kit/kit.ts', 'lib/format.ts']);
// the markup of a component: everything outside its <script> and <style>
// (cut by the Svelte parser's own ranges, never a regex over HTML)
const markup = (s: string) => {
  const r = parse(s, { modern: true });
  for (const c of [r.instance, r.module, r.css].filter((x) => !!x).sort((a, b) => b.start - a.start)) s = s.slice(0, c.start) + s.slice(c.end);
  return s;
};

describe('one clock and one duration formatter (W38, RC34)', () => {
  const all = files(SRC).map((f) => [relative(SRC, f), readFileSync(f, 'utf8')] as const);
  it('no source formats a date by the locale or in UTC', () => {
    const bad: string[] = [];
    for (const [f, s] of all) {
      if (FORMATTERS.has(f)) continue;
      for (const m of s.matchAll(/\.(toLocaleDateString|toLocaleTimeString|toUTCString)\(|\.toLocaleString\((?!'en-US')/g)) bad.push(`${f}: ${m[0]}`);
    }
    expect(bad).toEqual([]);
  });
  it('no markup renders a raw ISO time or a Go duration', () => {
    const bad: string[] = [];
    for (const [f, s] of all) {
      if (!f.endsWith('.svelte')) continue;
      for (const line of markup(s).split('\n')) {
        for (const m of line.matchAll(/\.toISOString\(\)/g)) if (!/localStamp\(|isoStamp\(|asOfText\(|value=|min=|max=|data-/.test(line)) bad.push(`${f}: ${m[0]}`);
        // a Go duration written as copy (168h, 1h0m0s) between tags
        for (const m of line.matchAll(/>[^<>{}]*?(?<![\w.:/-])(\d+(?:h\d+m\d+s|h\d+m|m\d+s|h))(?![\w-])[^<>{}]*</g)) bad.push(`${f}: ${m[1]}`);
      }
    }
    expect(bad).toEqual([]);
  });
  // R10-34 (RC34): an hour count, an age or a bucket age is written by the one duration formatter (lib/format.ts hoursText,
  // agoText, bucketAgo; kit/kit.ts durText), never by a template beside a unit (`${n} h`, `${n}d ago`). HAND_DURATIONS is
  // what each file still writes when the rule landed, and it only shrinks (geo.ts draws an SVG path, data/api/ops.ts sends
  // a window as data).
  it('no source writes a duration by hand outside the formatters (the list only shrinks)', () => {
    const HAND_DURATIONS: Record<string, number> = { 'app/views/arrives/ServiceBuilder.svelte': 6, 'app/iso/geo.ts': 1, 'app/data/api/ops.ts': 1 };
    const now = Object.fromEntries(all.filter(([f]) => !FORMATTERS.has(f)).map(([f, s]) => [f, (s.replace(/^\s*\/\/.*$/gm, '').match(/\$\{[^}]*\} ?(?:h|d|min)\b(?![a-z])/g) ?? []).length] as const).filter(([, n]) => n > 0));
    expect(Object.entries(now).filter(([f, n]) => n > (HAND_DURATIONS[f] ?? 0)).map(([f, n]) => `${f}: ${n}: write it with hoursText, agoText or durText`)).toEqual([]);
    expect(Object.entries(HAND_DURATIONS).filter(([f, n]) => (now[f] ?? 0) < n).map(([f, n]) => `${f}: listed ${n}, now ${now[f] ?? 0}: lower it`)).toEqual([]);
  });
  // R6-33 (RC34): a date, a time or a zone is formatted only in the formatters; reading the reader's zone id to send it as
  // data (resolvedOptions().timeZone) is no formatting
  it('no source formats a date, a time or a zone through Intl outside the formatters', () => {
    const bad: string[] = [];
    for (const [f, s] of all) {
      if (FORMATTERS.has(f)) continue;
      for (const m of s.matchAll(/(?:new )?Intl\.(?:DateTimeFormat|RelativeTimeFormat)\([^)]*\)(\.resolvedOptions\(\)\.timeZone)?/g)) if (!m[1]) bad.push(`${f}: ${m[0]}`);
    }
    expect(bad).toEqual([]);
  });
  // R8-35 (RC34): the reader's zone id (Europe/Madrid) is data a request carries, never words: a page names a zone only
  // through tzLabel (GMT+1), so the data box never says "(Europe/Madrid)" beside every other page's GMT+1
  it('the zone id is read only to send it as data', () => {
    const DATA_TZ = new Set(['app/data/api/build.ts']);
    const bad = all.filter(([f, s]) => !FORMATTERS.has(f) && !DATA_TZ.has(f) && /resolvedOptions\(\)\.timeZone/.test(s)).map(([f]) => f);
    expect(bad).toEqual([]);
  });
  // R4-14: a date is written whole beside the times it sits with ("2026-10-19", never "10-19"), and a time of day names
  // its zone (zoneName), never "your time"
  it('no markup cuts a date to month and day, and no copy says "your time"', () => {
    const bad: string[] = [];
    for (const [f, s] of all) {
      if (FORMATTERS.has(f)) continue;
      if (f.endsWith('.svelte')) for (const m of markup(s).matchAll(/\bday\.slice\(5,\s*10\)|\.slice\(5,\s*10\)\}/g)) bad.push(`${f}: ${m[0]}`);
      for (const m of s.matchAll(/[\w:]\s+your time\b(?! zone)/g)) bad.push(`${f}: ${m[0]}`);
    }
    expect(bad).toEqual([]);
  });
  // R7-35 (RC34): one duration unit rule. A duration counted in hours, minutes or seconds by hand ("168 hours") sat beside
  // durText's "7 days" for the same value; only the formatter words those units
  it('no source words a duration in hours, minutes or seconds outside durText', () => {
    const bad: string[] = [];
    for (const [f, s] of all) {
      if (FORMATTERS.has(f)) continue;
      for (const m of s.replace(/\/\/.*$/gm, '').matchAll(/plural\([^;]*?, '(hour|minute|second)'\)/g)) bad.push(`${f}: ${m[0].slice(-60)}`);
    }
    expect(bad).toEqual([]);
  });
});

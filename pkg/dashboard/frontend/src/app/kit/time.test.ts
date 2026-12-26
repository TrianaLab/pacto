import { describe, it, expect } from 'vitest';
import { localStamp, localClock, isoStamp, dateOnly } from './kit.ts';
import { zoneName } from '../../lib/format.ts';

// U39 (RC34): one time formatter; a UTC time of day reads on the reader's clock, and an export states its zone
describe('the one time formatter', () => {
  const at = new Date('2026-11-23T12:00:00Z');
  const local = (iso: string) => localStamp(iso).slice(11);
  // R13-17 (RC34): and names the reader's zone beside it, so a cause's time is never zoneless
  it('reads a UTC time of day on the reader clock, the way localStamp writes a time, naming the zone', () => {
    expect(localClock('Backs up every day at 02:00 UTC.', at)).toBe(`Backs up every day at ${local('2026-11-23T02:00:00Z')} ${zoneName(new Date('2026-11-23T02:00:00Z'))}.`);
    expect(localClock('no time here', at)).toBe('no time here');
  });
  it('writes an export time with its offset, and a date one way', () => {
    const s = isoStamp('2026-11-23T02:00:00Z');
    expect(s).toMatch(/^2026-11-2[23]T\d\d:00:00[+-]\d\d:\d\d$/);
    expect(new Date(s).toISOString()).toBe('2026-11-23T02:00:00.000Z');
    expect(dateOnly('2026-11-23T12:00:00Z')).toBe(localStamp('2026-11-23T12:00:00Z').slice(0, 10));
  });
});

// the class check of U39 across every route: no page draws a time a raw UTC way, a native date field in the browser's own
// format, or exports times in UTC
import fs from 'fs';
import path from 'path';
import { localTimes } from '../data/api/ops.ts';
describe('one way to write a time on every page', () => {
  const app = path.join(__dirname, '..');
  const src = fs.readdirSync(app, { recursive: true }).map(String).filter((f) => f.endsWith('.svelte'));
  // R9-36 (RC34) supersedes R5-12: a date a person types reads in the one format the dashboard writes (YYYY-MM-DD, the
  // kit's localDay), in the field and in the line under it; a native date field shows the browser's format (23/11/2026)
  // beside the command's, so no form draws one. The files below are other lanes' fields still to move (the list only shrinks).
  const NATIVE_TO_MOVE = ['views/entity/OpsGroup.svelte', 'views/ops/ViewAudit.svelte'];
  it('no native date field: a typed date reads in the one format, field and line alike', () => {
    const hits = src.filter((f) => /type="(date|datetime-local)"/.test(fs.readFileSync(path.join(app, f), 'utf8'))).map((f) => f.split(path.sep).join('/'));
    expect(hits.filter((f) => !NATIVE_TO_MOVE.includes(f))).toEqual([]);
    expect(NATIVE_TO_MOVE.filter((f) => !hits.includes(f)), 'a moved file leaves the list').toEqual([]);
  }, 30_000);
  it('no page writes a time of day in UTC: it reads on the reader clock (localClock, cronWords)', () => {
    const ts = fs.readdirSync(app, { recursive: true }).map(String).filter((f) => /\.(svelte|ts)$/.test(f) && !/\.test\./.test(f));
    const hits = ts.flatMap((f) => fs.readFileSync(path.join(app, f), 'utf8').split('\n').filter((l) => /\d['`}]?\)?:?\S* UTC\b|, UTC\b/.test(l) && !/^\s*\/\//.test(l)).map((l) => `${f}: ${l.trim().slice(0, 80)}`));
    expect(hits).toEqual([]);
  }, 30_000);
  it('V37 RC34: no page formats a time its own way (the browser locale reads 12 h): every time goes through localStamp', () => {
    const ts = fs.readdirSync(app, { recursive: true }).map(String).filter((f) => /\.(svelte|ts)$/.test(f) && !/\.test\./.test(f));
    const hits = ts.flatMap((f) => fs.readFileSync(path.join(app, f), 'utf8').split('\n').filter((l) => /toLocaleTimeString|toLocaleDateString|hour12|toLocaleString\([^)]*hour/.test(l) && !/^\s*\/\//.test(l)).map((l) => `${f}: ${l.trim().slice(0, 80)}`));
    expect(hits).toEqual([]);
  }, 30_000);
  it('an export reads its times on the reader clock with the offset, and a zero time stays', () => {
    const out = localTimes('time,registry\n2026-11-23T02:00:00.5Z,r\n0001-01-01T00:00:00Z,d\n');
    expect(out).not.toMatch(/2026-11-2\dT[\d:.]+Z/);
    expect(out).toContain('0001-01-01T00:00:00Z');
    expect(out).toContain(isoStamp('2026-11-23T02:00:00Z'));
  });
});

// W38 RC34: one duration formatter reads Go durations and seconds in units, at most two
import { durText } from './kit.ts';
import { human as humanD, humanText as humanTextD } from './human.ts';
describe('durText', () => {
  it.each([['1h0m0s', '1 hour'], ['168h', '7 days'], ['90m', '1 hour 30 minutes'], ['30s', '30 seconds'], [3600, '1 hour'], ['1h30m0s', '1 hour 30 minutes'], ['payments', 'payments']])('%s', (d, want) => expect(durText(d as string)).toBe(want));
  it('the humanizer reads a duration alone and inside a sentence', () => {
    expect(humanD('168h')).toBe('7 days');
    expect(humanTextD('The window is 1h0m0s long')).toBe('The window is 1 hour long');
  });
});

// R12-37 (RC34): the one duration input reads and writes the Go duration a setting stores
import { durDays, daysDur } from './kit.ts';
it('a duration setting reads in days and writes hours', () => {
  expect(durDays('168h')).toBe(7);
  expect(durDays('')).toBeNull();
  expect(daysDur('7')).toBe('168h');
  expect(daysDur('')).toBe('');
});

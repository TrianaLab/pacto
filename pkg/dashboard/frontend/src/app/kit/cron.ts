// A backup schedule (a cron expression, run in UTC) in words, on the reader's clock as every other time (unified audit
// round 1, U39, RC34): "every day at 03:00 CET" for 0 2 * * * in UTC+1, the zone named (R4-14), the weekday moving with it past midnight.
// cronPhrase is '' for a schedule it cannot say plainly; cronWords keeps such an expression as it is. The one wording:
// SchemaForm's inline hint and the builder read it too.
// ponytail: the day of a monthly schedule does not move past midnight; it reads its UTC day.
import { zoneName } from '../../lib/format.ts';

const DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
const pad = (n: number) => String(n).padStart(2, '0');
// a UTC weekday and time of day on the reader's clock, this week (so daylight saving reads as it is today)
function local(dow: number, h: number, m: number, now = new Date()) {
  const d = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate() - now.getUTCDay() + dow, h, m));
  return { dow: d.getDay(), at: `at ${pad(d.getHours())}:${pad(d.getMinutes())} ${zoneName(d)}` };
}
export function cronPhrase(c: string, now = new Date()): string {
  const f = c.trim().split(/\s+/);
  if (f.length !== 5) return '';
  const [mi, h, dom, mon, dow] = f, num = (x: string) => /^\d+$/.test(x);
  if (mon !== '*') return '';
  if (num(mi) && num(h)) {
    if (dom === '*' && dow === '*') return `every day ${local(0, +h, +mi, now).at}`;
    if (dom === '*' && num(dow) && +dow <= 7) { const l = local(+dow % 7, +h, +mi, now); return `every ${DAYS[l.dow]} ${l.at}`; }
    if (num(dom) && dow === '*') return `on day ${dom} of every month ${local(0, +h, +mi, now).at}`;
    return '';
  }
  if (dom !== '*' || dow !== '*') return '';
  if (num(mi) && h === '*') return `every hour at minute ${+mi}`;
  if (/^\*\/\d+$/.test(mi) && h === '*') return `every ${mi.slice(2)} minutes`;
  if (mi === '0' && /^\*\/\d+$/.test(h)) return `every ${h.slice(2)} hours, on the hour`;
  return '';
}
export const cronWords = (expr: string, now = new Date()) => cronPhrase(expr, now) || expr;

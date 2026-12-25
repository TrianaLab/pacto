import { localTime } from './kit.ts';

// A backup schedule (a cron expression, run in UTC) in words: the daily, weekly and hourly ones a backup offering takes;
// any other stays as it is. ponytail: three shapes; word more when an offering schedules others.
const DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
const pad = (n: string) => n.padStart(2, '0');
// cold test 16 C7: a schedule runs in UTC but reads on the reader's clock, as its runs do (localTime), with UTC beside it;
// a weekly one names the reader's day. The one rule the data page, the builder and the form say a schedule with.
export function cronAt(h: number, m: number, dow = -1): { day: string; at: string } {
  const base = new Date(Date.UTC(2026, 10, 1)), d = new Date(Date.UTC(2026, 10, 1 + (dow < 0 ? 0 : (dow - base.getUTCDay() + 7) % 7), h, m));
  const utc = `${pad(String(h))}:${pad(String(m))} UTC`;
  const off = d.getTimezoneOffset();
  return { day: dow < 0 ? '' : DAYS[new Date(+d - off * 6e4).getUTCDay()], at: off === 0 ? `at ${utc}` : `at ${localTime(+d)} your time (${utc})` };
}
export function cronWords(expr: string): string {
  const [m, h, dom, mon, dow, ...rest] = expr.trim().split(/\s+/);
  const num = (x?: string) => !!x && /^\d+$/.test(x);
  if (rest.length || dom !== '*' || mon !== '*' || !num(m)) return expr;
  if (h === '*' && dow === '*') return `every hour at minute ${+m}`;
  if (!num(h)) return expr;
  if (dow === '*') return `every day ${cronAt(+h, +m).at}`;
  if (!num(dow) || +dow >= 7) return expr;
  const w = cronAt(+h, +m, +dow);
  return `every ${w.day} ${w.at}`;
}

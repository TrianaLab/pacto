// A backup schedule (a cron expression, run in UTC) in words: the daily, weekly and hourly ones a backup offering takes;
// any other stays as it is. ponytail: three shapes; word more when an offering schedules others.
const DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
const pad = (n: string) => n.padStart(2, '0');
export function cronWords(expr: string): string {
  const [m, h, dom, mon, dow, ...rest] = expr.trim().split(/\s+/);
  const num = (x?: string) => !!x && /^\d+$/.test(x);
  if (rest.length || dom !== '*' || mon !== '*' || !num(m)) return expr;
  if (h === '*' && dow === '*') return `every hour at minute ${+m}`;
  if (!num(h)) return expr;
  const at = `at ${pad(h)}:${pad(m)} UTC`;
  if (dow === '*') return `every day ${at}`;
  return num(dow) && +dow < 7 ? `every ${DAYS[+dow]} ${at}` : expr;
}

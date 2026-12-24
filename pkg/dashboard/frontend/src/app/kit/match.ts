// The one search rule every search box reads (W20, R4-21, RC15): how a query splits into words and where a word matches.
// The palette (palette.ts), the map's find box (map/rank.ts) and Settings' Find a setting (data/api/settings.ts setMatch)
// all match through here, so 'break-glass', 'break glass' and 'breakGlass' find the same thing everywhere.
// a hyphen joins words ('break-glass', 'payments-service'): both sides read it as a space, so either spelling finds it
export const norm = (s: string) => s.toLowerCase().replace(/(?<=\w)-(?=\w)/g, ' ').replace(/\s+/g, ' ').trim();
// words that say nothing on their own ('add a cache', 'the payments team'), so they never empty a search
export const FILLER = new Set(['a', 'an', 'the', 'to', 'for', 'my', 'of', 'please', 'i', 'want', 'how', 'do']);
// the words of a query, filler dropped unless the query is only filler. R5-19: a hyphenated word is one phrase
// ('obs-platform' finds obs-platform, never "platform" anywhere and "obs" inside another word)
export const queryWords = (q: string): string[] => { const ts = q.toLowerCase().split(/\s+/).map(norm).filter(Boolean); const ws = ts.filter((w) => !FILLER.has(w)); return ws.length ? ws : ts; };
// R5-19 (RC15): the aliases people type for what Pacto names otherwise ('pg' is postgresql, 'urgent' is the to-do); a word
// matches where any of its forms does, in every search box that reads this rule
export const ALIASES: Record<string, string[]> = {
  pg: ['postgres', 'postgresql'], postgres: ['postgresql'], db: ['database'], k8s: ['kubernetes'], prod: ['production'], production: ['prod'],
  todo: ['to do'], urgent: ['to do', 'attention'], attention: ['to do'], inbox: ['decide', 'waiting'], emergency: ['break glass'], cve: ['vulnerability', 'advisory'],
  claim: ['take ownership', 'owner'], owner: ['team'], env: ['environment'], cert: ['certificate'], tls: ['certificate'], mq: ['queue', 'messaging'],
};
export const forms = (w: string): string[] => [w, ...(ALIASES[w] ?? [])];
// What a typed word matches (cold test minor 7): never inside an address (a URL, a registry path or a digest); in a name,
// anywhere (inName); in what a result says about itself or its keywords, only where a word starts (atWord).
export const noAddr = (s: string) => norm(s).replace(/\S*(?::\/\/|\/|@sha256:)\S*/g, ' ');
const esc = (w: string) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
export const atWord = (s: string, w: string) => { const t = noAddr(s); return forms(w).some((f) => new RegExp(`(^|[^a-z0-9])${esc(f)}`).test(t)); };
export const inName = (s: string, w: string) => { const t = noAddr(s); return forms(w).some((f) => t.includes(f)); };
// every word of the query starts a word of the text (multi-word, any order)
export const matchesAll = (text: string, q: string) => queryWords(q).every((w) => atWord(text, w));
// R10-19 (RC15): a name one slip away from what was typed ('orders-servise' for orders-service) is a near match: the edit
// distance (insert, delete, change one character) of the two names, at most 1 for a short name and 2 from 8 characters on.
// Every search box that finds nothing offers its near matches as "Did you mean", never an empty answer.
export function editDistance(a: string, b: string, max = Infinity): number {
  if (Math.abs(a.length - b.length) > max) return max + 1;
  let prev = Array.from({ length: b.length + 1 }, (_, j) => j);
  for (let i = 1; i <= a.length; i++) {
    const cur = [i];
    for (let j = 1; j <= b.length; j++) cur[j] = Math.min(prev[j] + 1, cur[j - 1] + 1, prev[j - 1] + (a[i - 1] === b[j - 1] ? 0 : 1));
    prev = cur;
  }
  return prev[b.length];
}
export const nearName = (typed: string, name: string): boolean => {
  const a = norm(typed), b = norm(name), max = Math.min(a.length, b.length) >= 8 ? 2 : 1;
  return a.length > 2 && a !== b && editDistance(a, b, max) <= max;
};

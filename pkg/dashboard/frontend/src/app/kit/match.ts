// The one search rule every search box reads (W20, R4-21, RC15): how a query splits into words and where a word matches.
// The palette (palette.ts), the map's find box (map/rank.ts) and Settings' Find a setting (data/api/settings.ts setMatch)
// all match through here, so 'break-glass', 'break glass' and 'breakGlass' find the same thing everywhere.
// a hyphen joins words ('break-glass', 'payments-service'): both sides read it as a space, so either spelling finds it
export const norm = (s: string) => s.toLowerCase().replace(/(?<=\w)-(?=\w)/g, ' ').replace(/\s+/g, ' ').trim();
// words that say nothing on their own ('add a cache', 'the payments team'), so they never empty a search
export const FILLER = new Set(['a', 'an', 'the', 'to', 'for', 'my', 'of', 'please', 'i', 'want', 'how', 'do']);
// the words of a query, filler dropped unless the query is only filler
export const queryWords = (q: string): string[] => { const s = norm(q); if (!s) return []; const ws = s.split(' ').filter((w) => !FILLER.has(w)); return ws.length ? ws : s.split(' '); };
// What a typed word matches (cold test minor 7): never inside an address (a URL, a registry path or a digest); in a name,
// anywhere (inName); in what a result says about itself or its keywords, only where a word starts (atWord).
export const noAddr = (s: string) => norm(s).replace(/\S*(?::\/\/|\/|@sha256:)\S*/g, ' ');
const esc = (w: string) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
export const atWord = (s: string, w: string) => new RegExp(`(^|[^a-z0-9])${esc(w)}`).test(noAddr(s));
export const inName = (s: string, w: string) => noAddr(s).includes(w);
// every word of the query starts a word of the text (multi-word, any order)
export const matchesAll = (text: string, q: string) => queryWords(q).every((w) => atWord(text, w));

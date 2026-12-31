import POSITIONING from '../../lib/generated/positioning.json' with { type: 'json' };
import { glyphOf, toneOf, wordOf } from '../data/states.ts';
// The kit logic (#600, phase M2): the vocabulary, number formats, hash links and layout math its
// builders share. Same names and bodies, typed; markup lives in the kit's components.
import { TEXT_BUDGET } from './textBudget.ts';
import { teamHref } from '../data/shell/identity.ts';
import { teamKey, teamSaid, uniqueTeams } from '../../lib/team.ts';
import { pathOf, nav } from '../ui.svelte.ts';
import { HOST_KEYS, seg } from '../data/urlParams.ts';
import { LEXICON, ALIASES, BUILD_LEVELS } from './vocab.ts';
import { builderHref, DOOR_TITLE } from './doors.ts';
import { when as answer, type May } from './acting.ts';
import { personName, zoneName, samePerson, sinceText } from '../../lib/format.ts';
import { noteShown } from '../../lib/live.svelte.ts';

export { pathOf };
export type State = 'err' | 'warn' | 'unknown' | 'ok' | 'reference' | 'inferred' | 'external';
export type Counts = Partial<Record<State, number>>;

// Pacto's promise, Home's purpose line, and the two doors every entry point offers: pkg/positioning, mirrored by
// TestPositioningMirror (product review #706, section 2)
export const TAGLINE = POSITIONING.tagline;
export const DOORS: readonly { label: string; href: string }[] = POSITIONING.doors.map((d) => ({ label: d.label, href: d.url }));
export const fmt = (x: number) => x.toLocaleString('en-US');
// addDataHref is the one way to add a database, a cache or a bucket to a service: its builder, the palette filtered
// (the Data section, the data box page and search all open it, cold test 5 C1)
export const addDataHref = (svc: string) => builderHref({ svc, find: 'database' });
// domainName is how every screen names a service's domain, and the one wording when it declares none (cold test 5 C6)
// a business domain reads 'domain <name>' beside a gateway's 'base domain <host>' (cold test 11 C14), never 'domain group'
// R17-18 (RC42): what belongs to no domain reads No domain, the map's word, never 'no domain group'
export const domainName = (d?: string | null) => d || 'No domain';
import { plural } from '../../lib/format.ts';
export { plural };
// a list in words, without a serial comma: 'a, b and c'
// cold test 15 M7: a person named in a line (who asked, who decides): you when it is the person signed in, else the name
// cold test 16 (r14 M7 done safely): the name comes from the one user formatter (personName, the people directory), never
// capitalised from the identity, so two people who share a login before the @ never read as one
export const personWord = (id = '', me = '') => (!id ? '' : samePerson(id, me) ? 'you' : personName(id));
export const andList = (xs: string[]) => (xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} and ${xs.at(-1)}`);
// orList: the same list as alternatives, 'retire, deprecate or remove'
export const orList = (xs: string[]) => (xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} or ${xs.at(-1)}`);
const NUM_WORDS = ['No', 'One', 'Two', 'Three', 'Four', 'Five', 'Six', 'Seven', 'Eight', 'Nine'];
// an ownership conflict in plain words: 'Two teams say they own this offering:', then each team as a link to its page (OwnerLine, flow audit M10). A claim
// that is no team (a DRI key, a contacts-only owner) makes them owners.
export const isTeamClaim = (c: string) => !c.includes(':') && !c.includes('@');
export const claimHead = (claims: string[], what = 'it') => `${NUM_WORDS[claims.length] ?? fmt(claims.length)} ${claims.every(isTeamClaim) ? 'teams' : 'owners'} say they own ${what}:`;
// the team that decides its changes until the claimants agree (cold test 12 C19: one ownership story, the one every
// control and the propose rule read), with why it is that team (cold test 13 C28); said after 'Ask them to agree.'
// why: the reason that team decides (unified audit round 1, U43: one resolved owner; a fallback never claims a contract names it)
export const deciderSaid = (decider = '', why = 'its published contract names that team as owner') => (decider ? ` Until they do, ${teamSaid(decider)} decides its changes: ${why}.` : '');
// the owner line of a person who may not change it: what they change goes to the owner (kit/propose.ts), never 'view only'
// V03 RC02: drafts are promised only where a draft control is on the page (drafts: an Ask that sends one); with none, the
// line says who changes it and nothing it cannot keep
export const ownerOnlySaid = (team: string, drafts = true) => { const t = teamSaid(team); return drafts ? `Owned by ${t}. Your changes go to them as drafts they review.` : `Owned by ${t}. Only they change it.`; };
// the verdict sentence of a page over services (a team, a domain, a cluster): the worst state first; no error and no
// warning is said as that, never as healthy, since an unknown service is neither
export const problemsSaid = (e: number, w: number) => (e ? `${plural(e, 'service')} ${e === 1 ? 'has' : 'have'} an error.` : w ? `${plural(w, 'service')} ${w === 1 ? 'has' : 'have'} a warning.` : 'No service reports an error or a warning.');
// The kind a producer or source id names (crossplane-<kube-system UID> reads crossplane): the UID is an identity, never copy.
export const srcKind = (id: string) => id.replace(/-[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i, '');
// A server reason names the diff classification enum (the change is NON_BREAKING); the dashboard reads it in words.
// Each classification's words are the server's (pkg/facts States change.classification, RC06).
export const classWords = (s: string) => s.replace(/\b(?:NON_BREAKING|POTENTIAL_BREAKING|BREAKING)\b/g, (m) => wordOf('change.classification', m, m));
// The one time formatter (flow audit C5): every page writes a time as the reader's clock reads it, "YYYY-MM-DD HH:MM" on
// 24 hours (cold test 5 B3, M10): the header's as-of, the Timeline, the builder and Delivery. What is no time comes back
// as it is. A relative time ("5 min ago") is never used on its own: it moves on every reload.
// the reader's time zone, named once beside a list of times (cold test 11 C9): every time the dashboard writes is on the
// reader's clock (localStamp), so one label names the zone of them all
// R6-33 (RC34): one name for the zone wherever a time sits (lib/format.ts zoneName), never Europe/Madrid on one page and
// GMT+1 on the next
export const tzLabel = () => zoneName();
// hh:mm on the reader's clock
// a time in milliseconds as localStamp writes it; a time that is no number (a record with no valid time) writes nothing,
// never a thrown RangeError that blanks the page
export const localStampAt = (t: number) => (Number.isFinite(t) ? localStamp(new Date(t).toISOString()) : '');
export const localTime = (t: number) => localStampAt(t).slice(11, 16);
// the day of a time on the reader's clock, "YYYY-MM-DD", as localStamp writes it
export const localDay = (t: number) => localStampAt(t).slice(0, 10);
// (cold test 17 C2: each time it writes is a record the page shows, which its as-of never trails: noteShown)
export const localStamp = (iso?: string) => { const t = Date.parse(iso ?? ''); if (!Number.isNaN(t)) noteShown(t); return stampOf(iso); };
// the same text, noting nothing: the as-of itself is no record
const stampOf = (iso?: string) => { const t = Date.parse(iso ?? ''); return Number.isNaN(t) ? (iso ?? '') : new Date(t - new Date(t).getTimezoneOffset() * 6e4).toISOString().slice(0, 16).replace('T', ' '); };
export const when = localStamp;
// localClock: a time of day a server writes in UTC inside a sentence ("every day at 02:00 UTC") reads on the reader's clock,
// as every other time does (unified audit round 1, U39, RC34): "every day at 03:00"; the zone label names it once
export const localClock = (text: string, at = new Date()) => text.replace(/\b([01]?\d|2[0-3]):([0-5]\d) ?UTC\b/g, (_, h: string, m: string) => {
  const d = new Date(Date.UTC(at.getUTCFullYear(), at.getUTCMonth(), at.getUTCDate(), +h, +m));
  // R13-17 (RC34): the converted time names its zone, so a cause's time never sits zoneless beside the page's own times
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')} ${zoneName(d)}`;
});
// isoStamp: a time in an export (a CSV, a copied command): ISO 8601 on the reader's clock with its offset, so the file
// states its zone (2026-11-23T03:00:00+01:00)
export const isoStamp = (iso?: string) => {
  const t = Date.parse(iso ?? ''); if (Number.isNaN(t)) return iso ?? '';
  const off = -new Date(t).getTimezoneOffset(), sign = off < 0 ? '-' : '+', a = Math.abs(off);
  return `${new Date(t + off * 6e4).toISOString().slice(0, 19)}${sign}${String(Math.floor(a / 60)).padStart(2, '0')}:${String(a % 60).padStart(2, '0')}`;
};
// dateOnly: a date a form field and a command both show, written one way (2026-11-23), never the browser's own format
export const dateOnly = (iso?: string) => localStamp(iso).slice(0, 10);
// a date field reads YYYY-MM-DD as typed, the way a command writes it (placeholder YYYY-MM-DD): a native date field draws
// the browser's own format (23/11/2026) beside the command's 2026-11-23 (U39). time.test.ts fails a native date field.
// durText (W38 RC34): the one duration formatter. A Go duration (1h0m0s, 168h, 90m, 30s) or a number of seconds reads in
// the largest whole units, at most two: "1 hour", "7 days", "1 hour 30 minutes". Anything else comes back as it is.
const GO_DUR = /^(?:(\d+)h)?(?:(\d+)m(?!s))?(?:(\d+(?:\.\d+)?)s)?$/;
export const durSecs = (d: string | number): number | null => {
  if (typeof d === 'number') return Number.isFinite(d) ? d : null;
  const m = d.trim().match(GO_DUR);
  return m && d.trim() && (m[1] || m[2] || m[3]) ? +(m[1] ?? 0) * 3600 + +(m[2] ?? 0) * 60 + +(m[3] ?? 0) : null;
};
export const durText = (d: string | number): string => {
  const s = durSecs(d);
  if (s == null) return String(d);
  if (s < 60) return plural(Math.round(s), 'second');
  const U: [number, string][] = [[86400, 'day'], [3600, 'hour'], [60, 'minute']];
  const out: string[] = []; let r = Math.round(s);
  for (const [n, u] of U) { if (out.length === 2) break; const q = Math.floor(r / n); if (q) { out.push(plural(q, u)); r -= q * n; } else if (out.length) break; }
  return out.join(' ');
};
// R12-37 (RC34): the one duration input in days over the Go duration a setting stores ('168h' is 7 days)
export const durDays = (v: unknown): number | null => { const d = typeof v === 'string' && v ? durSecs(v) : null; return d == null ? null : Math.round(d / 86400); };
export const daysDur = (n: string): string => (n ? `${Math.max(1, Math.round(+n)) * 24}h` : '');
// asOfText for a server asOf: the same format; no asOf, no text.
// a time read as a person reads it at a glance ("7 weeks ago", text diet 2026-12-29); its stamp is kit/Ago's tooltip and
// stampText's, for a title or a history table
export const asOfText = (iso?: string) => (iso ? sinceText(iso) : '');
export const stampText = (iso?: string) => (iso ? stampOf(iso) : '');
// money is an amount in its currency code, cents only under 10 (the reader's locale)
export const money = (v: number, cur: string) => new Intl.NumberFormat(undefined, { style: 'currency', currency: cur, currencyDisplay: 'code', maximumFractionDigits: v < 10 ? 2 : 0 }).format(v);
export const compact = (n: number) => (n > 999 ? (n / 1000).toFixed(1).replace(/\.0$/, '') + 'K' : String(n));
// a digest is never cut short as text: kit/Identifier draws it, shortened in its middle by the layout, and a sentence
// names the revision (kit/human.ts digest) (maintainer finding 2026-12-29)
// a limitation code in words: CLUSTERS_UNREAD reads "Clusters not read", EXTERNAL_CATALOG_MISMATCH "External catalog does
// not match" (cold test minor 5); the code itself stays behind Details for whoever looks it up
const LIMIT_TAIL: [RegExp, string][] = [[/_UNREADABLE$/, ' cannot be read'], [/_UNREAD$/, ' not read'], [/_TRUNCATED$/, ' cut short'], [/_PARTIAL(_COVERAGE)?$/, ' partly read'], [/_MISMATCH$/, ' does not match'], [/_STALE$/, ' out of date'], [/_MISSING$/, ' missing'], [/_UNKNOWN$/, ' unknown']];
export function limitWords(code: string): string {
  const hit = LIMIT_TAIL.find(([re]) => re.test(code));
  const w = (hit ? code.replace(hit[0], '') : code).toLowerCase().replace(/_/g, ' ') + (hit?.[1] ?? '');
  return w ? w[0].toUpperCase() + w.slice(1) : code;
}

// decisionHref: one decision's page. Two environments can hold operations of the same name (test and prod each propose
// payments-webhooks-promote-…), so the address names the namespace too and never turns into the other one (cold test 4 C2).
export const decisionHref = (ns: string, name: string) => `#/delivery/decisions/${ns ? encodeURIComponent(ns) + '/' : ''}${encodeURIComponent(name)}`;
// cold test 14 C5: the one status-to-icon rule of a status tone (ok, warn, err, wait): Ready is green, a missing backup warns
// and only what is still on its way is hollow. Every row, header and dialog that draws a tone glyph reads this; the glyphs
// are the server's (pkg/facts States tone.glyph, RC06: wait a step a change waits at, pending one still ahead of it, run a
// change on its way, never the unknown '?').
export const toneGlyph = (t: string) => glyphOf(t === 'wait' ? 'pending' : t) || glyphOf('unknown');
export const ORDER = ['err', 'warn', 'unknown', 'ok', 'reference', 'inferred'] as const;
// The compliance statuses the API returns: the tone a glyph takes and the word a reader sees, the server's (pkg/facts States
// compliance.status, RC06). NotEvaluated and Reference are not judged, so they never read compliant; anything else reads unknown.
export const complianceTone = (s?: string | null): State => toneOf('compliance.status', s) as State;
export const complianceWord = (s?: string | null) => wordOf('compliance.status', s, 'unknown');
// sw() tones: the status words a glyph can take, the server's (pkg/facts States status.word); anything else reads unknown.
export const swTone = (s: string) => toneOf('status.word', s);
export const PV: Record<string, [string, string]> = { declared: ['decl', 'D'], observed: ['obs', 'O'], inferred: ['', 'I'], external: ['ext', 'E'], contributed: ['', 'C'], linked: ['obs', 'L'] };

// The hash query of the current route.
// read through nav.hash, so a page that derives from the query (a pager, an open fold) follows a new query on the same page
export const q = () => { void nav.hash; const i = location.hash.indexOf('?'); return new URLSearchParams(i < 0 ? '' : location.hash.slice(i + 1)); };
// Links carry the current query only within the same view; a link to another view starts clean. Every href starts with '#'.
export const withQ = (base: string, params: Record<string, string | number | null | undefined>) => {
  const b = base.startsWith('#') ? base.slice(1) : base; const i = b.indexOf('?'); const bp = i < 0 ? b : b.slice(0, i);
  const p = bp === pathOf() ? q() : new URLSearchParams(i < 0 ? '' : b.slice(i + 1));
  if (bp === pathOf() && i >= 0) for (const [k, v] of new URLSearchParams(b.slice(i + 1))) p.set(k, v);
  // a page never writes a host key (W05, RC52): it would change who the tab acts as, the scale or a demo switch
  for (const [k, v] of Object.entries(params)) { if (HOST_KEYS.includes(k)) { console.error(`withQ: ${k} is a host key no page writes`); continue; } if (v === '' || v == null) p.delete(k); else p.set(k, String(v)); }
  const s = p.toString(); return '#' + bp + (s ? '?' + s : '');
};
// U28, W3 P3 (#706 4.2), the one step down: every builder box opens how it is made, one level at a time, each level its
// own screen in Build (2 the offering's How it is built, 3 its interface, 4 its adapters, one adapter when named, 5 its
// producer and scope), carrying the way back (back: the builder's address, from: the service it edits), which that
// screen's breadcrumb draws (never the current page's query: a level carries only its own keys, not an open dialog's ?bind=)
export const LEVEL_PATH = ['', '', '', 'interface', 'adapter', 'producer'] as const;
export const stepDownHref = (offering: string, back: string, from: string, lv = 2, adapter = '') => {
  const n = Math.min(Math.max(Math.floor(lv) || 2, 2), 5), p = new URLSearchParams(n === 2 ? { tab: 'built' } : {});
  if (back) p.set('back', back); if (from) p.set('from', from);
  const tail = n === 2 ? '' : `/${LEVEL_PATH[n]}${n === 4 && adapter ? `/${encodeURIComponent(adapter)}` : ''}`;
  return `#/build/offer/${encodeURIComponent(offering)}${tail}${p.size ? `?${p}` : ''}`;
};
// a level's name as a trail part: Interface, Adapter, Producer and scope
export const levelName = (n: number) => { const w = BUILD_LEVELS[n - 1]?.[0] ?? ''; return w.charAt(0).toUpperCase() + w.slice(1); };
// the level a Build screen of an offering shows, from its address alone: 2 (the offering) to 5, and the adapter it names
export const levelOfPath = (path: string): { lv: number; adapter: string } => {
  const [build, offer, name, lvSeg = '', adapter = '', ...rest] = path.split('/').filter(Boolean);
  const lv = LEVEL_PATH.indexOf(lvSeg as (typeof LEVEL_PATH)[number]);
  const ok = build === 'build' && offer === 'offer' && !!name && lv >= 3 && !rest.length && (lv === 4 || !adapter);
  return ok ? { lv, adapter: adapter ? decodeURIComponent(adapter) : '' } : { lv: 2, adapter: '' };
};
// the trail to the level shown: the service it was stepped down from (else the catalog), the offering, then one part per
// level below it down to the one shown, each part a link to its own screen (the current one has none)
export const stepDownCrumb = (q: URLSearchParams, offering = '', lv = 2, adapter = ''): [string, string][] => {
  const back = q.get('back') ?? '', from = q.get('from') ?? '';
  // R5-26 (RC26): the trail is the path taken: a service's Edit (its page, then Edit), or the new service's builder
  const svcEdit = /^#\/services\/[^/?]+\?/.test(back);
  const head: [string, string][] = back.startsWith('#/') && from ? (svcEdit ? [[from, `#/services/${encodeURIComponent(from)}`], ['Edit', back]] : [[from, back]]) : [[DOOR_TITLE.catalog, '#/build/catalog']];
  if (!offering) return head;
  const to = (n: number) => stepDownHref(offering, back.startsWith('#/') ? back : '', back.startsWith('#/') ? from : '', n);
  return [...head, ...Array.from({ length: lv - 1 }, (_, i): [string, string] => [i ? (i + 2 === 4 && adapter ? adapter : levelName(i + 2)) : offering, i + 2 < lv ? to(i + 2) : ''])];
};
// pageParam is the page ?key asks for, a whole number clamped to 1..pages: a missing, non-numeric or out-of-range page
// reads the nearest page there is, never NaN
export const clampPage = (v: number, pages: number) => Math.min(Math.max(1, pages), Math.max(1, Math.floor(v) || 1));
// (from: the query a route or a load reads, the address by default)
export const pageParam = (key: string, pages = Infinity, from: URLSearchParams = q()) => clampPage(+(from.get(key) ?? ''), pages);
export const navTo = (h: unknown) => { const s = h == null ? '' : String(h); if (!s || s === '#' || /^#?\/?(undefined|null)$/.test(s)) return false; location.hash = s; return true; };

// The detail page of an entity, by its selection kind (svc, team, dom, off, ext, cl, src, stage).
export const detailHref = (k: string, n: string) => (k === 'team' && (!n || n === '(no owner)') ? '#/?group=team&lens=unowned' : null) || ({
  svc: `#/services/${seg(n)}`, team: teamHref(n), dom: `#/domains/${seg(n)}`,
  off: `#/offerings/${seg(n)}`, gp: `#/golden-paths/${seg(n)}`, iface: `#/interfaces/${seg(n)}`, adp: `#/adapters/${seg(n)}`, ext: `#/externals/${seg(n)}`, cl: `#/clusters/${seg(n)}`,
  src: `#/sources/${seg(n)}`, stage: `#/stages/${String(n).split('/').map((x) => seg(x.replace(/^production \((.*)\)$/, 'production'))).join('/')}`,
} as Record<string, string>)[k] || '#/';

// Copy budget: a figure's answer of at most twelve words shows under its question; a longer one moves behind "How to read it".
// a figure's answer is short when it fits the caption budget (kit/textBudget.ts): a longer one moves behind How to read it
export const figShort = (a: string) => (a || '').split(/\s+/).filter(Boolean).length <= TEXT_BUDGET.caption;


// Squarified treemap in a 1000 x 560 box; positions become percentages so the drawing is fluid.
export type Box = { x: number; y: number; w: number; h: number };
export function squarify<T extends { v: number }>(items: T[], X = 0, Y = 0, W = 1000, H = 560): (T & Box)[] {
  const out: (T & Box)[] = []; const rest = items.filter((i) => i.v > 0).sort((a, b) => b.v - a.v); const total = rest.reduce((a, b) => a + b.v, 0); if (!total) return out;
  const scale = (W * H) / total; let row: T[] = []; let x = X, y = Y, w = W, h = H;
  const worst = (r: T[], len: number) => { const s = r.reduce((a, b) => a + b.v * scale, 0); const mx = Math.max(...r.map((i) => i.v * scale)), mn = Math.min(...r.map((i) => i.v * scale)); return Math.max((len * len * mx) / (s * s), (s * s) / (len * len * mn)); };
  const lay = () => { if (!row.length) return; const s = row.reduce((a, b) => a + b.v * scale, 0);
    if (w >= h) { const cw = s / h; let cy = y; for (const r of row) { const rh = (r.v * scale) / cw; out.push(Object.assign({}, r, { x, y: cy, w: cw, h: rh })); cy += rh; } x += cw; w -= cw; }
    else { const rh = s / w; let cx = x; for (const r of row) { const rw = (r.v * scale) / rh; out.push(Object.assign({}, r, { x: cx, y, w: rw, h: rh })); cx += rw; } y += rh; h -= rh; }
    row = []; };
  while (rest.length) { const len = Math.min(w, h); const c = rest[0]; if (!row.length || worst(row.concat(c), len) <= worst(row, len)) { row.push(c); rest.shift(); } else lay(); }
  lay(); return out;
}
// A treemap tile's size class.
export const tileSize = (t: Box) => (t.w > 150 && t.h > 90 ? 'big' : t.w > 84 && t.h > 52 ? 'mid' : 'tiny');

// One listbox for every filter: its selected values live in the URL as one comma-separated parameter.
export const lbxSel = (key: string) => (new URLSearchParams(location.hash.split('?')[1] || '').get(key) || '').split(',').filter(Boolean);
export const lbxSummary = (names: string[], all = 'Everything') => (!names.length ? all : names.length <= 2 ? names.join(', ') : `${names.slice(0, 2).join(', ')} and more`);
export function lbxGo(key: string, vals: string[]) { location.hash = withQ(pathOf(), { [key]: vals.join(','), page: '', ap: '', focus: '' }); }

// The glossary: one sentence per term, in context (Term) and on its own page.
export const GLOSS: Record<string, [string, string]> = {
  stage: ['Stage', 'An environment a service promotes through, such as staging or production, with its own gate.'],
  offering: ['Offering', 'Something a platform team publishes for other teams to request, such as a database, with closed parameters.'],
  inferred: ['Inferred', 'Read from a running workload or a catalog instead of a contract. Shown muted, it never clears a gate.'],
  attested: ['Attested', 'Reported in a signed record by the tool that checked it, such as a backup producer.'],
  completeness: ['Completeness', 'How many of the eight contract sections a service declares.'],
  match: ['Declared ↔ observed match', 'The share of dependencies that are both declared in contracts and seen running. Unknown never counts as matched.'],
  // R4-24: the map's word is lens (its buttons, Leave the Security lens and ?lens=), so the glossary says it too
  filter: ['Lens', 'A way of looking at the map, such as Security or services with no owner: it narrows what the figure and lists show without changing the data.'],
  explain: ['Why? / Show impact', 'Opens the story behind a problem: where it comes from, or what it reaches.'],
  placement: ['Placement', 'Which clusters a Stage applies a version to.'],
  step: ['Step', 'A step on the path to autonomy, from manual promotion to fully automatic.'],
  reference: ['Not judged', 'A service listed for reference: Pacto shows it but does not check it.'],
  target: ['Target', 'A running workload in a cluster, such as a Deployment, checked against its contract.'],
  // R5-21: one state has one entry: Unknown is the lexicon's Can't tell (vocab.ts ALIASES unknown → cantTell)
  ociops: ['OCIOps', 'Running the platform from an OCI registry: changes are signed publishes through the gate, history is the signed artifact history and rollback promotes a previous digest. Pacto never needs Git write.'],
  oci: ['OCI artifact', 'A versioned, content-addressed package in a container registry. Pacto stores contracts, blocks, records and evidence this way.'],
  referrer: ['Referrer', 'An artifact attached to another one in the registry, such as a signature, an approval or a promotion record.'],
  digest: ['Digest', 'The sha256 content address of an artifact. The same digest means the same bytes; promoting a digest is how you roll back.'],
  wrap: ['Wrap as an offering', 'Turn a Helm release or a group of Kubernetes objects that already runs into an offering teams request as a claim. Pacto proposes an XRD and a Composition with provider-helm or provider-kubernetes, adopts in Observe only and manages once there is no diff.'],
  home: ['Home', 'The start page. Showing your team, it lists what needs you (decide, fix, review) beside the map of your services; Showing Everything, it shows the whole organization, your platform and what Pacto did for you.'],
  group: ['Group by', 'The Home map groups the fleet by domain, team or environment, each environment with its clusters inside. Search finds a service, team or domain; the List fold is a paged table for fine search. Open any group for its own page.'],
  canvas: ['Canvas', 'The drafting surface in Build: drag or add blocks, connect them, switch to Code to edit the same draft as YAML. Nothing applies until you preview the impact and publish.'],
  code: ['Code view', 'The exact declarations Pacto generates or reconciles, one click away on every page that has them: copy, download, diff against what runs, and the OCI reference they were published as.'],
  block: ['Block', 'The internal name for anything you define in Pacto; the CLI and the agent tools name it too. An offering is one kind of block; so are golden paths, environments, ladders, gates, agent access, data sources and settings. People see the concrete kind: Create ▾ in Build lists them, or with Ctrl K: start from what Pacto found, from the starter catalog or from scratch. Every block is published to OCI and shown as code.'],
  builder: ['Platform builder', 'Build in the navigation: where the platform team composes blocks (environments, offerings, golden paths, gates, agent access and integrations) that teams and agents consume. The same builder runs in this dashboard and in the agent tools; publishing needs the authoring scope and records who published.'],
  prompt: ['Agent prompt', 'Connect your agent to Pacto once (Connect an agent in your menu: the MCP configuration, signed in as the agent itself, no token). Then any Agent prompt gives a task to paste into it: the goal, the evidence, the next command and what it must not do. A person still takes approvals.'],
  exact: ['Exact match', 'The running image digest is the one the revision published.'],
  claim: ['Request', 'What a team asks of an offering for a service, such as a database. The platform provisions it from the offering and the service uses it. The CLI and the agent tools call it a claim.'],
  schema: ['Schema', 'The shape a contract follows: its fields, their types and which ones are required.'],
  // one term per concept (#600 M15l D9, D14): a producer is the installed package, a provider the service a dependency
  // resolves to, a binding says which one it is, and the owner is a team while the signer is who signed it
  producer: ['Producer', 'A package Pacto installs that creates the resources behind an offering. Its type says what it is, such as the Crossplane provider provider-aws. It runs on a cluster with its own cloud identity.'],
  provider: ['Provider', 'The service a dependency or a claim resolves to: the one that provides what it asks for.'],
  binding: ['Binding', 'An adapter binding picks the adapter an offering uses in an environment. An identity binding ties a producer to a cloud identity on a cluster.'],
  owner: ['Owner (team)', 'The team that owns a service or a block. Who signed a version is shown apart, as signed by.'],
  render: ['Render', 'Turn a request into the resources that run: a claim for postgresql becomes a database instance, with only what the offering allows.'],
  xrd: ['XRD', 'Composite resource definition: the Crossplane type an offering is published as.'],
  // the words testers met unexplained (unified audit round 1, U48)
  trust: ['Trust', 'Whether Pacto accepts who signed something: a trusted publisher or signer is one a person on team platform added in Settings.'],
  member: ['Member cluster', 'A cluster that joined this installation: Pacto reads it and its Stages can place versions on it.'],
  reapprove: ['Re-approve', 'Approve a change again after what it depends on moved, such as a newer scan or a new version of the gate.'],
  seen: ['Reported by', 'The data source that showed Pacto something, such as Argo CD or a cluster: where the fact comes from.'],
  door: ['Start', 'How a new service, offering or golden path begins in Build: from scratch, from a golden path or from something already running.'],
  // the words round 4 met unexplained (R4-24, RC42)
  child: ['Child installation', 'Another Pacto installation this one reads, read-only: its services show here as of its last read.'],
  floor: ['Approval floor', 'The fewest people who must approve a change, set by the ladder or the owner policy; Pacto never asks fewer.'],
  ownerClaim: ['Owner claim', 'A team saying it owns something. When two teams claim the same thing they disagree until one gives it up or the owner policy decides.'],
  // the words round 5 met unexplained (R5-21, RC42)
  installation: ['Installation', 'One Pacto running in one place, with its own registry, settings and people; it can read other installations.'],
  drift: ['Drift', 'What runs differs from what its contract declares, confirmed by a check: the check that fails names what differs.'],
  keyless: ['Keyless signing', 'Signing with a short-lived certificate tied to who signed (a CI job or a person), so no signing key is kept anywhere.'],
  brownfield: ['Already running', 'A service or resource that ran before Pacto knew it; Pacto reads it, then a contract describes it.'],
  operationalTarget: ['Operational target', 'One running copy of a service in one cluster and environment, such as a Deployment, that Pacto checks against its contract.'],
  // the words round 12 met unexplained (R12-22, RC42)
  sbom: ['SBOM', 'A software bill of materials: the signed list of every package an image carries, which the vulnerability check reads. An image with none is Unknown, never safe.'],
  memberChannel: ['Member channel', 'The connection a member cluster keeps to the hub: Stages and checks reach the member through it, and its snapshot says what runs there.'],
  progressive: ['Progressive rollout', 'A gate that moves a version through an environment in waves, a share of its targets at a time, and stops when the error budget runs low.'],
  // each gate kind under its one name (GATE_NAMES), so every gate a step draws is explained (R12-22)
  contractCheck: ['Contract check', 'A gate that stops a version whose contract does not validate.'],
  readinessMin: ['Readiness minimum', 'A gate that stops a version whose service scores below the readiness minimum its contract declares.'],
  policyGate: ['Policy', 'A gate that stops a version a policy of the platform team refuses, such as one that forbids a privileged container.'],
  impactCheck: ['Impact check', 'A gate that stops a version which breaks a service that calls it.'],
  approval: ['Approval', 'A gate where a person of the owning team, or of the team the ladder names, approves the version before it moves on.'],
  vulnCheck: ['Vulnerability check', 'A gate that stops a version carrying a known vulnerability at or above the threshold, judged from its signed SBOM and a fresh scan.'],
  verification: ['Verification', 'A gate that waits until checks after the deploy say the version runs well.'],
  soak: ['Soak time', 'A gate that keeps a version in an environment for a set time before it may move on.'],
  changeWindow: ['Change window', 'A gate that lets a version move only during the hours the window allows.'],
  externalCheck: ['External check', 'A gate that asks another system for its verdict before the version moves on.'],
  runtimeMatch: ['Runtime match', 'A gate that stops a version when what runs does not match its contract.'],
  podSpec: ['Pod spec', 'The part of a Kubernetes workload that says which containers run, with which image, ports and settings.'],
};

// The Glossary dialog's entries: the lexicon first (its words are the visible ones), then every other term of GLOSS
// whose word the lexicon does not already explain. aka is the words that also find it (the lexicon's ALIASES).
export type GlossEntry = { k: string; t: string; d: string; aka: string[] };
// R13-19 (RC42): the other words that find a GLOSS entry: a gate's type (vuln, person, waves) finds its one name's entry,
// and the CLI's claim finds Request
const GLOSS_AKA: Record<string, string[]> = { claim: ['claim', 'claims'], contractCheck: ['check', 'check gate'], impactCheck: ['impact'], approval: ['person', 'approval gate'], vulnCheck: ['vuln', 'vulnerabilities'], progressive: ['waves', 'budget', 'error budget', 'rollout'], verification: ['verify'], changeWindow: ['window'], policyGate: ['policy'], externalCheck: ['external'], runtimeMatch: ['runtime'] };
// TERMS (R4-24, RC42): the one record every Term, tooltip and the glossary read: the lexicon's line wins over an older
// GLOSS line for the same key (a Stage is one service in one environment everywhere, never two definitions)
export const TERMS: Record<string, [string, string]> = { ...Object.fromEntries(Object.entries(ALIASES).map(([a, k]) => [a, LEXICON[k] as unknown as [string, string]])), ...GLOSS, ...Object.fromEntries(Object.entries(LEXICON).map(([k, [t, d]]) => [k, [t[0].toUpperCase() + t.slice(1), d]])) };
export const GLOSSARY: GlossEntry[] = (() => {
  const out: GlossEntry[] = Object.entries(LEXICON).map(([k, [t, d]]) => ({ k, t: t[0].toUpperCase() + t.slice(1), d, aka: Object.keys(ALIASES).filter((a) => ALIASES[a] === k) }));
  const seen = new Set(out.map((e) => e.t.toLowerCase()));
  for (const [k, [t, d]] of Object.entries(GLOSS)) if (!seen.has(t.toLowerCase())) out.push({ k, t, d, aka: GLOSS_AKA[k] ?? [] });
  return out;
})();
// The entry a word names: its own word, an alias or its key; undefined when none does.
export const glossaryEntry = (w: string): GlossEntry | undefined => {
  const n = w.trim().toLowerCase();
  return GLOSSARY.find((e) => e.k.toLowerCase() === n || e.t.toLowerCase() === n || e.aka.includes(n));
};

// One contact point a contract declares (owner.contacts: type, value, purpose) as a ContactLinks link. Only https, slack
// and mailto addresses become links; an e-mail address becomes a mailto link; anything else stays text.
const CONTACT: Record<string, string> = { slack: 'Slack', pagerduty: 'On-call', oncall: 'On-call', 'on-call': 'On-call', docs: 'Docs', url: 'Docs', wiki: 'Docs' };
const PAGE = new Set(['docs', 'url', 'wiki']);
export function contactLink(c: { type?: string; value?: string; purpose?: string }): { href?: string; label: string; title?: string } {
  const v = c.value ?? '', t = (c.type ?? '').toLowerCase();
  const href = /^(https:|slack:|mailto:)/i.test(v) ? v : t === 'email' || /^[^@\s/]+@[^@\s/]+$/.test(v) ? 'mailto:' + v : undefined;
  if (href?.startsWith('mailto:')) return { href, label: v.replace(/^mailto:/i, '') };
  // a page (docs, wiki, a URL) is named by its kind, as the Docs chip
  if (href && PAGE.has(t)) return { href, label: CONTACT[t] };
  return { href, label: [CONTACT[t] ?? c.type ?? 'Contact', c.purpose || (href ? '' : v)].filter(Boolean).join(' ') };
}
// contactLine(): a team's one contact line (#600 M16 phase 11), its label and value apart ('Chat: #payments'): chat first,
// then email, then on-call, then anything else; null when the team declares none
const LINE: Record<string, string> = { chat: 'Chat', slack: 'Chat', email: 'Email', pagerduty: 'On-call', oncall: 'On-call', 'on-call': 'On-call', docs: 'Docs', url: 'Docs', wiki: 'Docs' };
export function contactLine(cs: { type?: string; value?: string; purpose?: string }[]): { label: string; value: string; href?: string } | null {
  const rank = (c: { type?: string; value?: string }) => { const t = (c.type ?? '').toLowerCase(); return t === 'chat' || t === 'slack' ? 0 : t === 'email' || /@/.test(c.value ?? '') ? 1 : LINE[t] === 'On-call' ? 2 : 3; };
  const c = cs.filter((x) => x.value).sort((a, b) => rank(a) - rank(b))[0];
  if (!c) return null;
  const t = (c.type ?? '').toLowerCase(), l = contactLink(c);
  return { label: LINE[t] ?? (/@/.test(c.value ?? '') ? 'Email' : 'Contact'), value: (c.value ?? '').replace(/^(mailto:|slack:\/\/)/i, ''), href: l.href };
}
// an environment's one address (#600 M15l): the Delivery map zoomed on it, which opens its panel
export const envHref = (id: string) => withQ('#/delivery', { focus: 'env:' + id });

// offWhy is the first reason an action cannot run, or '' when it can: each rule is [blocks, why]. kit/Act shows it.
export const offWhy = (...rules: [unknown, string][]): string => rules.find(([b]) => b)?.[1] ?? '';

// capture keeps a drag's pointer on el; a pointer already gone (a lifted finger, a synthetic event) has nothing to capture
export const capture = (el: Element | undefined | null, id: number) => { try { el?.setPointerCapture?.(id); } catch { /* NotFoundError: no active pointer */ } };

// A service list row's owner label names a team, unless its owners disagree ('2 owners claim it') or only contacts are
// declared: those labels are no team to open or message.
// U04, the one owner rule every owner field reads: pick from the teams Pacto knows (teams: null when unread, so the field
// takes a team name by its pattern) and warn when the pick takes away the person's own right to change it (from: the owner
// it has now, '' for a new one; may: whether the person may change what a team owns, session canChange)
export const ownerChoices = (teams: readonly string[] | null, cur = ''): string[] | null => (teams ? uniqueTeams([...teams, ...(cur ? [cur] : [])]).sort() : null);
// may: the permission answer for a team (RC85): only a refusal for to and an answer that lets the person act for from lose
// a right; while either loads, nothing is said
export const ownerLossWords = (what: string, from: string, to: string, may: (team: string) => May) =>
  to && to !== from && answer(may(to), { loading: false, allowed: false, refused: true }) && (!from || answer(may(from), { loading: false, allowed: true, refused: false })) ? `Handing ${what} to ${to} takes away your right to change it: once it is published, only people of ${to} change it, and you can only propose changes to them.` : '';
export const isTeamLabel = (l: string | undefined): l is string => !!l && !/^\d+ owners claim it$|^declared by contacts only$/.test(l);
// askedToFix (V16, RC21): who is asked to fix a finding, the one sentence the drill, the to-do list and the service page
// say. An owner label that is no team ('2 owners claim it', contacts only) never reads as 'the 2 owners claim it team'.
export function askedToFix(who: string | undefined): string {
  if (!who) return 'Its contract names no owner yet, so anyone who may change it can fix it.';
  if (isTeamLabel(who)) return `The ${who} team is asked to fix it.`;
  const n = (who as string).match(/^(\d+) owners claim it$/)?.[1];
  return n ? `${n} teams claim it and disagree, so any of them can fix it; settling the owner comes first.` : 'Only contacts are named, no team, so anyone who may change it can fix it.';
}

// pointAt: a notice's pointer to a control (Discard above) moves the focus to it, or, while it cannot run (kit/Act draws it
// disabled with its reason named by aria-describedby), to that reason's way forward (WhoCan's ask) or the reason itself,
// never to nothing: a pointer at a refused Discard focused the row it stood in and did nothing (path-graph 34)
export function pointAt(b: HTMLElement | null | undefined): boolean {
  if (!b) return false;
  if (!(b as HTMLButtonElement).disabled) { b.focus(); return true; }
  const why = document.getElementById(b.getAttribute('aria-describedby') ?? '');
  if (!why) return false;
  const go = why.querySelector<HTMLElement>('a[href], button:not([disabled])');
  if (go) go.focus(); else { why.tabIndex = -1; why.focus(); }
  return true;
}

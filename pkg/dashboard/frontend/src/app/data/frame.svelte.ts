// The frame's figures (#600, phase M3): what the top bar and the sidebar show, read from the generated SDK. Each figure
// the host does not answer stays null and the frame leaves it out; nothing is invented. The attention count, the data
// sources fraction and the asOf the Agent prompts cite come from the fleet overview the poll reads (data/live.svelte.ts).
import { api, type ProductOverview, type Session, type MeAnswer } from '../../lib/api.ts';
import type { components } from '../../lib/generated/schema';
import { scope } from '../kit/scope.ts';
import { namedOf } from '../kit/marks.ts';
import { bootParam } from './bootParam.ts';
import { is } from './states.ts';
import { promptCtx } from '../kit/promptCtx.ts';
import { session as auth } from '../../lib/session.svelte.ts';
import { isViewOnly } from './flows/perm.ts';

type Caps = components['schemas']['CapabilitiesOutputBody'];

export const frame = $state<{
  version: string;
  // the docs release every docs link opens, the server's (health docs, R15-fields): the version of a release, else latest
  docs: string;
  // undefined until the session answers (the top bar's placeholder), null when nobody is signed in
  user: { email: string; name: string } | null | undefined;
  level: string;
  portal: { name: string; host: string } | null;
  // down: the sources that did not answer, the only thing that puts a dot on Data sources
  // affects: what the sources that did not answer read, in each kind's words (r4 M1)
  // names: the sources that did not answer, named wherever the tally is said (a silent source is always listed)
  sources: { current: number; total: number; down: number; affects?: string[]; names?: string[] } | null;
  caps: Caps | null;
  // the last overview answer failed: the page says it cannot reach Pacto instead of showing stale figures as current
  unreachable: boolean;
}>({ version: '', docs: 'latest', user: undefined, level: '', portal: null, sources: null, caps: null, unreachable: false });

// The person the dashboard reads as: the ID token's email, else the API server's username. Nobody signed in: no one.
export function userOf(s: Session | null, me: MeAnswer | null): { email: string; name: string } | null {
  if (!s?.signedIn) return null;
  const email = me?.identity?.email || s.user || '';
  if (!email) return null;
  return { email, name: s.name || email };
}

// keepPerson/keptPerson (R11-35, RC74): the person this tab last read, kept for this tab, so a failed read of the session
// (the error state, an engine still starting) keeps who is looking in the top bar instead of drawing nobody. undefined
// when this tab never read one: the top bar's neutral placeholder.
const PERSON_SEEN = 'pacto-person-seen';
export function keepPerson(u: { email: string; name: string } | null) { try { if (u) sessionStorage.setItem(PERSON_SEEN, JSON.stringify(u)); else sessionStorage.removeItem(PERSON_SEEN); } catch { /* storage off */ } return u; }
export function keptPerson(): { email: string; name: string } | undefined { try { const v = JSON.parse(sessionStorage.getItem(PERSON_SEEN) || 'null'); return v?.email ? v : undefined; } catch { return undefined; } }

// The frame draws "v" before the version; the host may already send one ("v4.6.1"), so it is stripped once here.
export const versionOf = (v: string | undefined | null) => (v ?? '').replace(/^v/i, '');

// The portal entity pages link to, by its host; a template that is no URL names no host, so the frame leaves it out.
export function portalOf(c: Caps | null): { name: string; host: string } | null {
  if (!c?.portal?.name || !c.portal.entityURL) return null;
  try {
    return { name: c.portal.name, host: new URL(c.portal.entityURL).host };
  } catch {
    return null;
  }
}

// The installation level (observe, govern or platform) from the chart profile a person declared, by the rule of
// block.LevelOf: platform (idp until the rename) is platform, hardened is observe, any other profile govern. Unknown
// (no line) when the host has not read the profile (metrics-19).
// LEVEL_SAID: what each Pacto mode does, beside its name wherever the mode shows (U02: "Pacto mode: govern" unexplained)
export const LEVEL_SAID: Record<string, string> = { observe: 'Pacto reads and checks', govern: 'Pacto also gates promotions and checks conformance', platform: 'Pacto also serves offerings and installs producers' };
export function levelOf(c: Caps | null) {
  const p = c?.installation?.profile?.value;
  if (!p?.length) return '';
  return p.some((v) => v === 'platform' || v === 'idp') ? 'platform' : p.includes('hardened') ? 'observe' : 'govern';
}

// sharedMode (R9 M-S1): a host where several people sign in (Switch person and Sign out show there); one rule for the frame
// and the sign-in gate
export const sharedMode = (d?: { mode?: string } | null) => is('session.mode', d?.mode, 'shared');

// Home's tally of the data sources: how many did not answer and what Pacto may miss because of it (r4 M1)
export const srcTally = (s: { total: number; down: number; affects?: string[]; names?: string[] }) =>
  s.down ? `${s.down} of ${s.total} data sources did not answer${s.names?.length ? ` (${namedOf(s.names, s.down)})` : ''}${s.affects?.length ? `, so Pacto may miss ${s.affects.length > 1 ? `${s.affects.slice(0, -1).join('; ')} and ${s.affects.at(-1)}` : s.affects[0]}` : ''}` : `all ${s.total} data sources answer`;

// fromOverview takes one poll's overview: the sources that answered. The Home count is the attention model's
// (data/attention.svelte.ts), which the poll reads after it.
export function fromOverview(o: ProductOverview) {
  frame.unreachable = false;
  const sc = o.meta?.sourceCounts;
  frame.sources = sc && sc.total ? { current: sc.available, total: sc.total, down: sc.total - sc.available } : null;
  // R8-01 (RC12): the counts are the snapshot's sourceCounts (the served sources.fleet and sources.connected count the
  // same rows); the sources read adds only the names of the ones that did not answer and what they read
  // R14-02 (RC12): the names are the served sources.down rows, the same answer as its count, so "4 of 32" names all 4
  // (a partial or stale source included); what they read is the sources read's words for each kind
  void Promise.all([import('./api/ops.ts'), import('./sources.ts'), import('./fact.svelte.ts'), import('./factRows.ts')]).then(async ([o, S, F, R]) => {
    const [d, f] = await Promise.all([F.factNow('sources.down'), o.readSources().then(S.sourcesDownOf)]);
    if (frame.sources && d.state === 'known') frame.sources = { ...frame.sources, down: d.total, affects: f.affects, names: d.rows.map(R.rowText) };
  }).catch(() => {});
  promptCtx.asOf = o.meta?.asOf ?? '';
  promptCtx.completeness = o.meta?.completeness ?? '';
}

// scopeReady settles once the session's teams are read (or the read failed): a page that scopes waits for it, so Home
// opens on your team rather than on the whole fleet it would show while /api/me has not answered yet.
export let scopeReady: Promise<void> = Promise.resolve();

// The one person store (flow audit B7): a host that signs people in itself (the browser demo) acts as the person last
// picked, across reloads. An address that names a person (?as=) and a running story pick their own and are not saved.
type PersonHost = { __pactoPeople?: [string, string, string][]; __pactoAs?: string; __pactoSetPersona?: (n: string, fresh: boolean) => Promise<string> };
export const PERSON_KEY = 'pacto-person';
// ?as= pins the person only when it names one (RC52): a page's own ?as= (Argo CD's Read as) is never an identity
export const asPerson = (people = (window as unknown as PersonHost).__pactoPeople ?? []): string => { const a = bootParam('as') ?? ''; return people.some((p) => p[0] === a) ? a : ''; };
const pinned = () => !!asPerson() || document.documentElement.hasAttribute('data-story');
let restored = false;
export async function restorePerson() {
  if (restored) return;
  restored = true;
  const w = window as unknown as PersonHost, saved = localStorage.getItem(PERSON_KEY);
  if (!w.__pactoSetPersona || !saved || pinned() || saved === w.__pactoAs || !w.__pactoPeople?.some((p) => p[0] === saved)) return;
  await w.__pactoSetPersona(saved, false).catch(() => '');
}
addEventListener('pacto:identity', () => { const as = (window as unknown as PersonHost).__pactoAs; if (as && !pinned()) localStorage.setItem(PERSON_KEY, as); });

// loadFrame reads the frame's figures once at boot; a failed read leaves its figure out.
export async function loadFrame() {
  await restorePerson();
  // a first read can fail while the engine starts (the browser demo) or the network blinks: the teams decide Home's whole
  // layout, so the read is tried again before Home settles on the fleet's (a person with no team, or no answer at all)
  const meRead = (async () => { for (let i = 0; ; i++) { try { return await api.me(); } catch { if (i === 2) return null; await new Promise((r) => setTimeout(r, 400 * (i + 1))); } } })();
  // R12-01 (RC85): a re-read (pacto:identity, pacto:recovered) that fails keeps the last known teams and session, so an open
  // draft and its Review panel never vanish and nobody reads as view-only for a blink; only an answer replaces them
  scopeReady = meRead.then((me) => {
    if (!me && scope.mine.length) return;
    scope.mine = (me?.teams ?? []).filter((t) => t.label).map((t) => ({ label: t.label, key: t.ownerKey }));
  });
  // the person shows in the top bar as soon as the session names them, before the slower reads (cold test 5 M9)
  // R11-35 (RC74): a session read that failed is no answer: the person stays the one this tab last read (personKept), never
  // "Menu" for nobody, in the error state and while the engine starts
  let sessionFailed = false;
  const sessionRead = api.session().catch(() => { sessionFailed = true; return null; });
  void sessionRead.then((s) => { if (sessionFailed) { frame.user = keptPerson(); return; } auth.data = s ?? auth.data; auth.loaded = true; const u = userOf(s, null); if (u || !s?.signedIn) frame.user = keepPerson(u); });
  const [health, session, me, caps] = await Promise.all([
    api.health().catch(() => null),
    sessionRead,
    meRead,
    api.capabilities().catch(() => null),
  ]);
  frame.version = versionOf(health?.version);
  frame.docs = health?.docs || 'latest';
  // the sign-in gate (Root) and the Sign out control read the shared session store
  if (!sessionFailed) { auth.data = session ?? auth.data; auth.loaded = true; }
  frame.user = sessionFailed ? frame.user ?? keptPerson() : keepPerson(userOf(auth.data, me));
  frame.caps = caps;
  frame.level = levelOf(caps);
  frame.portal = portalOf(caps);
  promptCtx.actor = frame.user?.email ?? '';
  // who delivery classifies the caller as (an agent sees the Acting as badge and no control it may not use)
  if (caps?.delivery === true) void api.deliveryCaller().then((c) => { auth.caller = c; }, () => {});
  else if (caps) auth.caller = null;
}

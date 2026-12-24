// The frame's figures (#600, phase M3): what the top bar and the sidebar show, read from the generated SDK. Each figure
// the host does not answer stays null and the frame leaves it out; nothing is invented. The attention count, the data
// sources fraction and the asOf the Agent prompts cite come from the fleet overview the poll reads (data/live.svelte.ts).
import { api, type ProductOverview, type Session, type MeAnswer } from '../../lib/api.ts';
import type { components } from '../../lib/generated/schema';
import { scope } from '../kit/scope.ts';
import { bootParam } from './bootParam.ts';
import { promptCtx } from '../kit/prompts.ts';
import { session as auth, viewOnly } from '../../lib/session.svelte.ts';

type Caps = components['schemas']['CapabilitiesOutputBody'];

export const frame = $state<{
  version: string;
  // undefined until the session answers (the top bar's placeholder), null when nobody is signed in
  user: { email: string; name: string } | null | undefined;
  level: string;
  portal: { name: string; host: string } | null;
  inbox: number | null;
  // down: the sources that did not answer, the only thing that puts a dot on Data sources
  // affects: what the sources that did not answer read, in each kind's words (r4 M1)
  // names: the sources that did not answer, named wherever the tally is said (a silent source is always listed)
  sources: { current: number; total: number; down: number; affects?: string[]; names?: string[] } | null;
  caps: Caps | null;
  // the last overview answer failed: the page says it cannot reach Pacto instead of showing stale figures as current
  unreachable: boolean;
}>({ version: '', user: undefined, level: '', portal: null, inbox: null, sources: null, caps: null, unreachable: false });

// The person the dashboard reads as: the ID token's email, else the API server's username. Nobody signed in: no one.
export function userOf(s: Session | null, me: MeAnswer | null): { email: string; name: string } | null {
  if (!s?.signedIn) return null;
  const email = me?.identity?.email || s.user || '';
  if (!email) return null;
  return { email, name: s.name || email };
}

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
export const sharedMode = (d?: { mode?: string } | null) => d?.mode === 'shared';

// Home's tally of the data sources: how many did not answer and what Pacto may miss because of it (r4 M1)
export const srcTally = (s: { total: number; down: number; affects?: string[]; names?: string[] }) =>
  s.down ? `${s.down} of ${s.total} data sources did not answer${s.names?.length ? ` (${s.names.join(', ')})` : ''}${s.affects?.length ? `, so Pacto may miss ${s.affects.length > 1 ? `${s.affects.slice(0, -1).join('; ')} and ${s.affects.at(-1)}` : s.affects[0]}` : ''}` : `all ${s.total} data sources answer`;

// fromOverview takes one poll's overview: the sources that answered. The Home count is the attention model's
// (data/attention.svelte.ts), which the poll reads after it.
export function fromOverview(o: ProductOverview) {
  frame.unreachable = false;
  const sc = o.meta?.sourceCounts;
  frame.sources = sc && sc.total ? { current: sc.available, total: sc.total, down: sc.total - sc.available } : null;
  // R8-01 (RC12): the count the Data sources page draws, once its read answers, from the one selector (data/sources.ts):
  // source instances on both, never kinds over instances ("3 of 12" beside the tab's "Sources 10")
  void Promise.all([import('./api/ops.ts'), import('./sources.ts')]).then(async ([o, S]) => { const f = S.sourceFigsOf(await o.readSources()); frame.sources = { current: f.connected, total: f.total, down: f.down.length, affects: f.affects, names: f.down }; }).catch(() => {});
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

// R11-35 (RC74): the person in the top bar is kept in every state: a session read that fails (an error page, the engine
// dropping) shows the person the tab last read, or the one the host signs in (the browser demo's Switch person), never
// "Menu" as if nobody were signed in. A session that answers replaces it, and one that names nobody clears it.
const USER_KEY = 'pacto-user';
type User = { email: string; name: string };
function keptUser(): User | null {
  try { const u = JSON.parse(sessionStorage.getItem(USER_KEY) ?? 'null') as User | null; if (u?.name) return u; } catch { /* opaque */ }
  const w = window as unknown as { __pactoPeople?: string[][]; __pactoAs?: string };
  const p = w.__pactoPeople?.find((x) => x[0] === w.__pactoAs);
  return p ? { name: p[1], email: p[3] ?? '' } : null;
}
export function keepUser(read: unknown, u: User | null | undefined): User | null | undefined {
  if (read == null) return keptUser();
  try { if (u) sessionStorage.setItem(USER_KEY, JSON.stringify(u)); else sessionStorage.removeItem(USER_KEY); } catch { /* opaque */ }
  return u;
}

// loadFrame reads the frame's figures once at boot; a failed read leaves its figure out.
export async function loadFrame() {
  await restorePerson();
  // a first read can fail while the engine starts (the browser demo) or the network blinks: the teams decide Home's whole
  // layout, so the read is tried again before Home settles on the fleet's (a person with no team, or no answer at all)
  const meRead = (async () => { for (let i = 0; ; i++) { try { return await api.me(); } catch { if (i === 2) return null; await new Promise((r) => setTimeout(r, 400 * (i + 1))); } } })();
  scopeReady = meRead.then((me) => {
    const mine = (me?.teams ?? []).filter((t) => t.label);
    scope.teams = mine.map((t) => t.label);
    scope.keys = mine.map((t) => t.ownerKey);
  });
  // the person shows in the top bar as soon as the session names them, before the slower reads (cold test 5 M9)
  const sessionRead = api.session().catch(() => null);
  void sessionRead.then((s) => { auth.data = s; auth.loaded = true; const u = userOf(s, null); if (u || !s?.signedIn) frame.user = keepUser(s, u); });
  const [health, session, me, caps] = await Promise.all([
    api.health().catch(() => null),
    sessionRead,
    meRead,
    api.capabilities().catch(() => null),
  ]);
  frame.version = versionOf(health?.version);
  // the sign-in gate (Root) and the Sign out control read the shared session store
  auth.data = session; auth.loaded = true;
  frame.user = keepUser(session, userOf(session, me));
  frame.caps = caps;
  frame.level = levelOf(caps);
  frame.portal = portalOf(caps);
  promptCtx.actor = frame.user?.email ?? '';
  // who delivery classifies the caller as (an agent sees the Acting as badge and no control it may not use)
  auth.caller = null;
  if (caps?.delivery === true) void api.deliveryCaller().then((c) => { auth.caller = c; }, () => {});
  await loadInbox();
}

// The Delivery count: decisions waiting for this person, over every page. Not served, or not readable: no count.
export async function loadInbox() {
  // a view-only person decides nothing, so nothing waits for them (U02)
  if (frame.caps?.delivery !== true || viewOnly()) {
    frame.inbox = null;
    return;
  }
  // and the agent drafts waiting for a person to review (Needs you lists them last); an unread list adds none
  const [inbox, drafts] = await Promise.all([api.deliveryInbox({ limit: 1 }).catch(() => null), api.blockDrafts({}).catch(() => null)]);
  // the held decisions, plus the installation ladder's proposal when this person may confirm it (Delivery's Needs you lists both)
  const lad = inbox?.ladder; const proposal = lad?.canConfirm && lad.proposal?.length && !lad.unread ? 1 : 0;
  // and the held changes it lists after them: errored operations and frozen Stages of this person's services
  const held = (inbox?.erroredPage?.total ?? inbox?.errored?.length ?? 0) + (inbox?.frozenPage?.total ?? inbox?.frozen?.length ?? 0);
  frame.inbox = inbox ? (inbox.heldPage?.total ?? inbox.held?.length ?? 0) + proposal + held + (drafts?.drafts?.length ?? 0) : null;
}

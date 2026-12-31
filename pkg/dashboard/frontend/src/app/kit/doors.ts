import { withArticle } from './words.ts';
// the Build doors' titles and lines are the task registry's (pkg/tasks Doors, mirrored in doors.json by TestTasksMirror)
import DOORS from '../../lib/generated/doors.json' with { type: 'json' };
// DOOR_TITLE (#706 B4): each Build door's one title, the task registry's (pkg/tasks Doors, held to the glossary's dashboard
// labels by TestDoorTitlesAreGlossaryNames). Every trail, back link and origin that names a door reads it here;
// kit/tasks.test.ts fails a door title written by hand beside an address.
export const DOOR_TITLE: Record<'service' | 'platform' | 'catalog', string> = DOORS;
// RC25 (audit r3 W33, B1), the builder door registry: every link or navigation into the service builder is built here,
// from the intent it opens with and the origin it was opened from, so the builder always opens on that intent, keeps the
// shell as the person left it, names the origin in its trail and returns there on Done and after a removal. views/arrives/doors.test.ts
// greps every source file for a builder address written by hand and fails on one.
// intent: svc edits that service in place on its page (?edit=1); every other key is passed as it is (add, find, gp,
// adopt, declare, through, try, preview, env, focus, field, upgrade, cve); an empty value is left out
// origin: where the person opened it from, said in the trail and the way back (from=<origin>). R6-24 (RC25): Build is
// written too (from=build), so a door on Build marks Build in the sidebar and its trail, and the sidebar's New service (no
// origin) marks New service; only a service's own page is never written for an edit of it. R5-27: an edit keeps the origin too, so the sidebar and the trail still name where the person
// came from once a service is picked (Offerings › payments › Add cache to payments)
export const BUILDER_ORIGINS = {
  build: ['Build', '#/build'],
  offerings: ['Offerings', '#/offerings?tab=start'],
  catalog: [DOOR_TITLE.catalog, '#/build/catalog'],
  home: ['Home', '#/'],
  delivery: ['Delivery', '#/delivery'],
  vulnerabilities: ['Vulnerabilities', '#/?show=all&lens=security'],
  services: ['Services', '#/?group=domain'],
} as const satisfies Record<string, readonly [string, string]>;
// (service:<name>: that service's page, the declare door of a service nobody declared)
export type BuilderOrigin = keyof typeof BUILDER_ORIGINS | `service:${string}`;
export type BuilderIntent = { svc?: string } & Record<string, string | undefined>;
export function builderHref(intent: BuilderIntent = {}, origin?: BuilderOrigin): string {
  const { svc, ...rest } = intent;
  const q = new URLSearchParams(svc ? { edit: '1' } : {});
  for (const [k, v] of Object.entries(rest)) if (v) q.set(k, v);
  if (origin && origin !== `service:${svc}`) q.set('from', origin);
  // R9-13 (RC25): a door opened on its origin's own page carries that page's exact address (its tab, filter and search),
  // so the way back returns there, never to the section's first tab (from=offerings came back to Start, filter lost)
  const here = globalThis.location?.hash ?? '';
  if (origin && origin in BUILDER_ORIGINS && here !== BUILDER_ORIGINS[origin as keyof typeof BUILDER_ORIGINS][1] && pathPart(here) === pathPart(BUILDER_ORIGINS[origin as keyof typeof BUILDER_ORIGINS][1])) q.set('back', here);
  // R16-11 (RC52): a builder door opened from a builder address of the same origin (the picker's Enter on a service name)
  // carries that address's way back, so the trail still returns to the origin's exact page, never its first tab
  else if (origin && isBuilderHash(here)) { const cur = new URLSearchParams(here.split('?')[1] ?? ''); if (cur.get('from') === origin && cur.get('back')) q.set('back', cur.get('back')!); }
  return (svc ? `#/services/${encodeURIComponent(svc)}` : '#/build/service') + (q.size ? '?' + q : '');
}
// DOOR_ONCE (R7-18, RC25): the intents the builder consumes from its address once acted on, because acting again on a
// reload would do it twice (add a block, start from a golden path, adopt or declare a workload, route through a gateway,
// open a temporary environment the builder keeps by itself). Every other intent stays in the address, so a reload keeps
// the door's title, trail and focus (Try a change stays Try a change). doors.test.ts fails a drop the list does not name.
export const DOOR_ONCE = new Set(['add', 'gp', 'adopt', 'declare', 'name', 'through', 'preview']);
// DOOR_UNTIL_DONE (R8-21, RC25): the intents a reload keeps until the person does what they ask (Add a database's search
// stays until a block is placed from it), then the builder takes them off the address, so the trail never names a purpose
// that is gone
// R10-08: draft names the new service a door started; it stays until that draft is published or discarded, then goes
// #706 W3 P4: combine is the Combine mode; it stays through reloads until the person cancels it
export const DOOR_UNTIL_DONE = new Set(['find', 'draft', 'combine']);
// doorSaid (R5-27, RC25): what the builder is doing, from the door's intent alone, the last part of its trail. scope: the
// service it edits ('' before one is picked); inPlace: the trail already names that service (an edit on its page)
// R6-24 (RC25): the New service door's own words, the sidebar entry's: the plain door's title and the last part of its trail
export const NEW_SERVICE_DOOR = 'New service';
// fresh: the service it edits is a new one, started here and not published yet (never "Change <a name nobody published>")
export function doorSaid(q: URLSearchParams, scope = '', inPlace = false, fresh = false): string {
  const to = scope ? (inPlace ? '' : ` to ${scope}`) : ' to a service', inS = scope && !inPlace ? ` in ${scope}` : '';
  const g = (k: string) => q.get(k) ?? '';
  // R9-13 (RC25): the declare door keeps naming its workload once the builder consumed adopt and name from the address:
  // its origin (from=service:<name>) still names it, so the heading and the trail never fall back to a generic line
  const of = g('name') || g('adopt') || (g('from').startsWith('service:') ? g('from').slice(8) : '');
  // R16-11 (RC25): a door that starts a new service (a golden path, a declare) names the page only until that service is
  // published; then the trail reads as the heading does (doorTitle: Editing <service>), never "Start from" under it
  const starting = !scope || fresh;
  if (starting && g('declare') && of) return `Describe ${of.split('/').pop()} in a contract`;
  if (starting && g('declare')) return 'Describe a running workload in a contract';
  if (starting && g('gp')) return `Start from ${g('gp')}`;
  if (g('add')) return `Add ${g('add')}${to}`;
  if (g('find')) return `Add ${withArticle(g('find'))}${to}`;
  if (g('through')) return `Route ${scope || 'a service'} through ${g('through')}`;
  if (g('upgrade')) return `Upgrade ${g('upgrade').split('@')[0]}${inS}`;
  if (g('preview') || g('try')) return `Try a change${inS}`;
  if (g('focus')) return `Change ${g('focus')}${inS}`;
  if (scope && fresh) return `${NEW_SERVICE_DOOR} ${scope}`;
  return scope ? (inPlace ? 'Edit' : `Change ${scope}`) : NEW_SERVICE_DOOR;
}
// doorTitle (R6-24, RC25): the builder's heading, from the door alone like its trail: Editing <service> for a published
// service it edits, else what the door is doing (Add cache to a service, Describe … in a contract, New service), so the
// heading, the trail and the sidebar never name three different things. shown: the service as the heading writes it.
export function doorTitle(q: URLSearchParams, scope = '', fresh = false, shown = scope): string {
  if (scope && !fresh) return `Editing ${shown}`;
  return doorSaid(q, scope, false, fresh);
}
// declareDoor (RC09): the one declare door, a found service's or workload's Describe it in a contract: the builder's
// declare mode seeded with its proposed contract (router adoptHref, kit/Declare for a service and every page link here)
export const declareDoor = (service: string, rest: Record<string, string> = {}) => builderHref({ adopt: service, ...rest, declare: '1' }, `service:${rest.name || service}`);
// builderOrigin: the origin a builder address names, as [label, href]; a service's Edit returns to the service page
// back: the origin page's exact address the door carried (builderHref), used when it is that origin's page
export function builderOrigin(from: string | null | undefined, svc = '', back = ''): readonly [string, string] {
  const s = svc || (from?.startsWith('service:') ? from.slice(8) : '');
  if (s) return [s, `#/services/${encodeURIComponent(s)}`];
  const o = BUILDER_ORIGINS[(from ?? '') as keyof typeof BUILDER_ORIGINS] ?? BUILDER_ORIGINS.build;
  return back && /^#\/[\w/?=&%.:+,-]*$/.test(back) && pathPart(back) === pathPart(o[1]) ? [o[0], back] : o;
}
const pathPart = (h: string) => h.replace(/^#\/?/, '').split('?')[0];
// isBuilderHash: a new service's builder address or a service's Edit
export const isBuilderHash = (hash: string): boolean => /^#\/build\/service\/?(\?|$)/.test(hash) || /^#\/services\/[^/?]+\?(.*&)?edit=1(&|$)/.test(hash);
// the page a builder address's sidebar section is read from: its origin's, '' for the New service door itself
// R4-29/R4-34 (RC25): a create flow (#/build/new) opened from another section (back=#/settings/agents: the agent access
// wizard, whose one home is Settings › Agents) keeps that section marked, as its trail names it; else Build
export const builderNavPath = (hash: string): string => {
  const q = new URLSearchParams(hash.split('?')[1] ?? '');
  if (/^#?\/?build\/new\/?(\?|$)/.test(hash)) { const b = q.get('back') ?? ''; return b.startsWith('#/') ? b.slice(2).split('?')[0] || 'build' : 'build'; }
  const f = q.get('from') ?? '', svc = hash.match(/^#?\/?services\/([^/?]+)/)?.[1];
  if (svc) return f && !f.startsWith('service:') ? builderOrigin(f)[1].slice(1).split('?')[0] : `/services/${svc}`;
  return f ? builderOrigin(f)[1].slice(1).split('?')[0] : '';
};

// RC56 (audit r3 W37, B7) and R13-28 (RC94), the one version-diff view per object: what changed between two revisions of a
// service is read on its Changes tab (AggDiff over the pair, then who the change breaks), with its own From and To pickers.
// Every door that compares revisions (the contract page's history and its old ?compare= address, a decision, the old
// Check a change address) opens it with compareHref. views/changes/compare.test.ts fails on a second renderer of a
// revision diff and on a compare address written by hand.
export const COMPARE_VIEW = 'Compare two revisions';
export const compareHref = (svc: string, a = '', b = '') => `#/services/${encodeURIComponent(svc)}/changes${a && b ? `?compare=${encodeURIComponent(a)}..${encodeURIComponent(b)}` : ''}`;
// The one declare door (unified audit round 2, V15, RC09): the builder opened on the declare intent with the workload it
// adopts and its name; the builder reads the full proposed contract once (data/api/build.ts declareSeed: the owner a source
// proposes, every dependency Pacto saw, the environments it runs in), never a copy of it carried in the address. Every
// page that knows the inferred service links here; a page that knows only its name opens the inferred page, whose door this is.
export function declareHref(m: { name: string; key: string }): string {
  const k = m.key.startsWith('k8s:') ? decodeURIComponent(m.key.slice(4)).split('/') : [];
  const workload = k.length >= 4 ? `${k[1]}/${k[2]}/${k.slice(3).join('/')}` : ''; // k8s:<cluster>/<ns>/<kind>/<name>, as workloadOf reads it
  return declareDoor(workload || m.name, workload ? { name: m.name } : {});
}
// R18-16 (RC101): a member cluster's join, its approval included, has one home: its join tracker on Add a cluster. Every
// other place (the cluster page, the Data sources card, Home's platform list, a found cluster, the signed approval's next
// step) links here in its current state, so no page offers the approval of its own and no link loops back to the page
// it is on. joins.arch.test.ts fails a join address built anywhere else.
export const clusterJoinHref = (name = ''): string => '#/sources/add-cluster' + (name ? '?cl=' + encodeURIComponent(name) : '');

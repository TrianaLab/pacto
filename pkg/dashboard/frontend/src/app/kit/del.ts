// What a person can remove or retire (frontend-06): one DelItem for every page, and the builders of the service, golden
// path and offering lifecycles. kit/DelMenu.svelte opens and plans them.
import type { BlockChangeBody } from '../../lib/api.ts';
import { localStamp } from './kit.ts';
import { VERB, W } from './words.ts';
import { PLATFORM } from '../../lib/session.svelte.ts';
import { factSaid, type Fact } from '../data/fact.svelte.ts';
import { may, mayWithdraw, type May, type ObjRef } from './acting.ts';

// change is the kernel change the dialog plans (POST /api/block/plan, the same call pacto_block_plan makes) and publishes
// through the one Review and publish (kit/ChangeFlow); an item with none offers only its owner line and agent path.
// short: a list row's button text (the row names what it removes; aria names both). heading: the dialog's title when the
// label alone does not name the item. what: the deletion in words for the agent path ("remove eu-prod from the fleet").
// sensitive: a second person approves it. stateful: deletionPolicy Orphan keeps its data. cli: the person's own command,
// the second way the dialog shows under Or run it yourself (as Approve does).
export type DelItem = {
  key: string; label: string; verb: string; kind: string; name: string; uses: string[]; usesLabel: string;
  change?: BlockChangeBody;
  short?: string; heading?: string; what?: string; sensitive?: boolean; stateful?: boolean; cli?: string;
  // ask: what Ask for this change names when the label already names the object (a request names its offering)
  ask?: string;
  // note: what the removal takes away that its label does not say, said before the person confirms (cold test 4, B4)
  note?: string;
  // away: where the person lands once the removal took the page's subject away (Remove service lands on Home)
  away?: string;
  // by: a draft's withdrawal names who proposed the draft (agent:<name> for an agent), and ref the object the draft
  // changes: the one author rule decides it (mayDel), never remove on the owner
  by?: string; ref?: ObjRef;
};

// delOwner: the team that may remove these items (owner, a service's team); unset, items a service's team removes
// (SERVICE) remove freely ('') and every other one (an offering, a gate, a cluster, settings) is team platform's.
const SERVICE = new Set(['contract version', 'service', 'offering request', 'temporary environment', 'declaration draft']);
export const delOwner = (l: DelItem[], owner?: string) => owner ?? (l.length && l.every((i) => SERVICE.has(i.kind)) ? '' : PLATFORM);
// mayDel: whether the reader may take item i away, owned by owner (delOwner): a draft's withdrawal by the one author rule
// (kit/acting mayWithdraw: its author, or for a draft an agent proposed the team that owns its target), anything else by
// remove on its owner. Every removal surface (DelMenu, PageHeader's More) asks this one answer.
export const mayDel = (i: DelItem, owner: string): May => (i.by !== undefined ? mayWithdraw({ ref: i.ref, owner }, i.by, `the draft ${i.name}`) : may({ owner, verb: 'remove' }));
// asksOf: what a person without the right asks for instead, one ask per item the kernel can plan
export const askLabel = (i: DelItem) => i.ask ?? `${i.label} ${i.name}`;
export const asksOf = (l: DelItem[]) => l.filter((i) => i.change).map((i) => ({ label: askLabel(i), change: i.change! }));

// removal is the kernel change that retires (a version) or deletes a block of a kind ("golden path" is golden-path).
export const removal = (kind: string, name: string, verb: string, version = ''): BlockChangeBody => {
  const retire = /retire/i.test(verb);
  return { kind: kind.replace(/ /g, '-'), name, action: retire ? 'retire' : 'delete', ...(retire && version ? { version } : {}) };
};

// delItems for a service page and its contract: retire the current version, deprecate the service (its next
// version sets service.lifecycle.deprecated), remove each offering request (its next version drops the dependency).
// Pacto cannot tell which offering is stateful, so a request's impact names the default deletionPolicy Orphan.
// revisions: how many versions are published; with one, its retire is Remove service and says what goes (cold test 4, B4)
// consumers: its served callers, null when Pacto cannot tell (said so, never 0)
export function svcDelItems(name: string, version: string, consumers: number | null, claims: { offering: string; dep: string }[], today = new Date().toISOString().slice(0, 10), revisions = 0): DelItem[] {
  const it: DelItem[] = [];
  // what uses a version is the kernel's answer (VersionInUse names the consumers whose range accepts no other running
  // version), never a count of every consumer
  const gone = `it leaves the fleet, search and the builder. The Audit log keeps its records.`;
  if (version && revisions === 1) it.push({ key: `retire:${name}@${version}`, label: `${VERB.remove} service`, verb: VERB.remove, kind: 'service', name, uses: [], usesLabel: 'Consumers', away: '#/', change: { kind: 'service', name, action: 'retire', version }, note: `${version} is the only version of ${name}, so this retires it and removes the service ${name}: ${gone}` });
  else if (version) it.push({ key: `retire:${name}@${version}`, label: `${VERB.retire} version ${version}`, verb: VERB.retire, kind: 'contract version', name: `${name} ${version}`, uses: [], usesLabel: 'Consumers', change: { kind: 'service', name, action: 'retire', version }, note: `When ${version} is the only version of ${name}, retiring it removes the service ${name}: ${gone}` });
  it.push({ key: `deprecate:${name}`, label: `${VERB.deprecate} service`, verb: VERB.deprecate, kind: 'service', name, uses: [`${consumers == null ? 'every consumer (Pacto cannot tell how many) sees' : consumers === 1 ? '1 consumer sees' : consumers + ' consumers see'} a deprecation warning`, 'history and records stay; nothing is hard-deleted'], usesLabel: 'Impact', change: { kind: 'service', name, edit: { 'service.lifecycle.deprecated': today } } });
  // two requests of one offering (a configuration and a dependency on postgresql) are two items, keyed apart by the request
  // the same request listed twice is one item
  claims = claims.filter((c, i) => claims.findIndex((x) => x.offering === c.offering && x.dep === c.dep) === i);
  // an offering claimed twice is named by its configuration too
  const twice = (o: string) => claims.some((c, i) => c.offering === o && claims.findIndex((d) => d.offering === o) !== i);
  for (const { offering: o, dep } of claims) it.push({ key: `claim:${name}:${o}${twice(o) ? ':' + dep : ''}`, label: `${W.removeRequest} ${o}${twice(o) ? ` (${dep})` : ''}`, ask: `${W.removeRequest} ${o}${twice(o) ? ` (${dep})` : ''} of ${name}`, heading: `${W.removeRequest} ${o}${twice(o) ? ` (${dep})` : ''} of ${name}`, verb: VERB.remove, kind: 'offering request', name: `${o} of ${name}`, uses: ['the request leaves the contract', 'deletionPolicy: Orphan (default): a stateful resource keeps its data'], usesLabel: 'Impact', sensitive: true, change: { kind: 'service', name, edit: { [`dependencies.${dep}`]: null } } });
  return it;
}

// A golden path's Retire and Delete (its page and Create service), with the services created from it as the impact.
// created: the served golden.services of it (pkg/facts), never a count of the preview list kids
export const gpDel = (name: string, kids: string[], created: Fact, version = ''): DelItem[] => [
  { key: 'retire-mgp:' + name, label: 'Retire golden path', verb: 'Retire', kind: 'golden path', name, uses: kids.slice(0, 40), usesLabel: 'Services created from it (they keep running)', change: removal('golden path', name, 'Retire', version) },
  { key: 'mgp:' + name, label: 'Delete golden path', verb: 'Delete', kind: 'golden path', name, uses: created.state !== 'known' ? [created.state === 'loading' ? 'Reading the services created from it…' : 'Pacto cannot tell which services were created from it'] : created.total ? [`${factSaid(created)} created from it`] : [], usesLabel: 'Services created from it', change: removal('golden path', name, 'Delete') },
];

// An offering's Retire and Delete: a retired offering takes no new request, and a delete names the services that request it.
export const offeringDelItems = (name: string, version: string, consumers: string[]): DelItem[] => [
  { key: `retire-off:${name}`, label: 'Retire offering', verb: 'Retire', kind: 'offering', name, uses: ['teams can no longer start new requests', 'existing requests keep running and stay supported'], usesLabel: 'Impact', change: removal('offering', name, 'Retire', version) },
  { key: `offering:${name}`, label: 'Delete offering', verb: 'Delete', kind: 'offering', name, uses: consumers, usesLabel: 'Services that request it', change: removal('offering', name, 'Delete') },
];

// A temporary environment's Renew, Expire and Delete (#600 M15p): each is an edit of the owning service's contract that
// the kernel plans as its next version (pacto_edit's set_environment_expires, or remove_environments), so a person
// reviews and publishes it here like any other; a delete whose provision would lose data asks a person
// (DestructiveNeedsPerson). Renew moves the expiry days from now.
export function tempEnvItems(svc: string, env: string, now = new Date(), days = 7): DelItem[] {
  const at = (d: Date) => d.toISOString().replace(/\.\d+Z$/, 'Z'), words = (x: string) => localStamp(x); // the reader's clock, as every time reads (cold test 12 M4)
  const name = `${env} of ${svc}`, later = at(new Date(now.getTime() + days * 864e5));
  const move = (verb: string, when: string, uses: string[]): DelItem => ({ key: `${verb.toLowerCase()}:${svc}:${env}`, label: verb, short: verb, verb, kind: 'temporary environment', name, uses, usesLabel: 'Impact',
    what: `${verb.toLowerCase()} the temporary environment ${env} of ${svc}`, change: { kind: 'service', name: svc, edit: { set_environment_expires: [{ name: env, expires: when }] } } });
  return [
    move('Renew', later, [`it expires ${words(later)} instead`, `${svc} gets a new version with that expiry`]),
    move('Expire', at(now), ['it expires now, and Pacto removes what runs in it', `${svc} gets a new version with that expiry`]),
    { key: `delete:${svc}:${env}`, label: 'Delete', short: 'Delete', verb: 'Delete', kind: 'temporary environment', name, usesLabel: 'Impact', what: `delete the temporary environment ${env} of ${svc}`,
      uses: ['the entry and its values file leave the contract', 'Pacto removes what runs there', 'a provision that would lose data waits for a person'], change: { kind: 'service', name: svc, edit: { remove_environments: [env] } } },
  ];
}

// The same change as pacto block plan takes it (--action, --version, --set path=value with null dropping a path and a
// list or an object read as JSON).
export const cliOf = (c: BlockChangeBody) => c.values ? `pacto block plan ${c.kind} --values ${c.kind}.yaml` : `pacto block plan ${c.kind}/${c.name}${c.action && c.action !== 'edit' ? ` --action ${c.action}` : ''}${c.version ? ` --version ${c.version}` : ''}${Object.entries(c.edit ?? {}).map(([k, v]) => ` --set ${k}=${v === null ? 'null' : typeof v === 'object' ? `'${JSON.stringify(v)}'` : String(v)}`).join('')}`;
// delTitle is the dialog's title: its heading when it names the item, else the heading or the label with the name; the
// name always once (flow audit M7: Remove ap-dev from the fleet, Delete producer cloudnative-pg)
export const namesItself = (x: Pick<DelItem, 'heading' | 'name'>) => !!x.heading?.includes(x.name);
export const delTitle = (x: Pick<DelItem, 'heading' | 'label' | 'name'>) => namesItself(x) ? x.heading! : `${x.heading ?? x.label} ${x.name}`;

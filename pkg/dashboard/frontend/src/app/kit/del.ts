// What a person can remove or retire (frontend-06): one DelItem for every page, and the builders of the service, golden
// path and offering lifecycles. kit/DelMenu.svelte opens and plans them.
import type { BlockChangeBody } from '../../lib/api.ts';
import { plural } from './kit.ts';
import { VERB, W } from './words.ts';

// change is the kernel change the dialog plans (POST /api/block/plan, the same call pacto_block_plan makes); an item with
// none removes through its own call (act). then is planned and published once change is published, for a removal the
// kernel only takes after it (a gate block once the platform map no longer names it).
// short: a list row's button text (the row names what it removes; aria names both). heading: the dialog's title when the
// label alone does not name the item. what: the deletion in words for the agent path ("remove eu-prod from the fleet").
// sensitive: a second person approves it. stateful: deletionPolicy Orphan keeps its data.
export type DelItem = {
  key: string; label: string; verb: string; kind: string; name: string; uses: string[]; usesLabel: string;
  change?: BlockChangeBody; act?: () => Promise<string>; then?: BlockChangeBody;
  short?: string; heading?: string; what?: string; sensitive?: boolean; stateful?: boolean;
};

// removal is the kernel change that retires (a version) or deletes a block of a kind ("golden path" is golden-path).
export const removal = (kind: string, name: string, verb: string, version = ''): BlockChangeBody => {
  const retire = /retire/i.test(verb);
  return { kind: kind.replace(/ /g, '-'), name, action: retire ? 'retire' : 'delete', ...(retire && version ? { version } : {}) };
};

// delItems for a service page and its contract: retire the current version, deprecate the service (its next
// version sets service.lifecycle.deprecated), remove each offering request (its next version drops the dependency).
// Pacto cannot tell which offering is stateful, so a request's impact names the default deletionPolicy Orphan.
export function svcDelItems(name: string, version: string, consumers: number, claims: { offering: string; dep: string }[], today = new Date().toISOString().slice(0, 10)): DelItem[] {
  const it: DelItem[] = [];
  // what uses a version is the kernel's answer (VersionInUse names the consumers whose range accepts no other running
  // version), never a count of every consumer
  if (version) it.push({ key: `retire:${name}@${version}`, label: `${VERB.retire} version ${version}`, verb: VERB.retire, kind: 'contract version', name: `${name} ${version}`, uses: [], usesLabel: 'Consumers', change: { kind: 'service', name, action: 'retire', version } });
  it.push({ key: `deprecate:${name}`, label: `${VERB.deprecate} service`, verb: VERB.deprecate, kind: 'service', name, uses: [`${consumers === 1 ? '1 consumer sees' : consumers + ' consumers see'} a deprecation warning`, 'history and records stay; nothing is hard-deleted'], usesLabel: 'Impact', change: { kind: 'service', name, edit: { 'service.lifecycle.deprecated': today } } });
  for (const { offering: o, dep } of claims) it.push({ key: `claim:${name}:${o}`, label: `${W.removeRequest} ${o}`, verb: VERB.remove, kind: 'offering request', name: `${o} of ${name}`, uses: ['the request leaves the contract', 'deletionPolicy: Orphan (default): a stateful resource keeps its data'], usesLabel: 'Impact', sensitive: true, change: { kind: 'service', name, edit: { [`dependencies.${dep}`]: null } } });
  return it;
}

// A golden path's Retire and Delete (its page and Create service), with the services created from it as the impact.
export const gpDel = (name: string, kids: string[], total = kids.length, version = ''): DelItem[] => [
  { key: 'retire-mgp:' + name, label: 'Retire golden path', verb: 'Retire', kind: 'golden path', name, uses: kids.slice(0, 40), usesLabel: 'Services created from it (they keep running)', change: removal('golden path', name, 'Retire', version) },
  { key: 'mgp:' + name, label: 'Delete golden path', verb: 'Delete', kind: 'golden path', name, uses: total ? [`${plural(total, 'service')} were created from it`] : [], usesLabel: 'Services created from it', change: removal('golden path', name, 'Delete') },
];

// An offering's Retire and Delete: a retired offering takes no new request, and a delete names the services that request it.
export const offeringDelItems = (name: string, version: string, consumers: string[]): DelItem[] => [
  { key: `retire-off:${name}`, label: 'Retire offering', verb: 'Retire', kind: 'offering', name, uses: ['teams can no longer start new requests', 'existing requests keep running and stay supported'], usesLabel: 'Impact', change: removal('offering', name, 'Retire', version) },
  { key: `offering:${name}`, label: 'Delete offering', verb: 'Delete', kind: 'offering', name, uses: consumers, usesLabel: 'Services that request it', change: removal('offering', name, 'Delete') },
];

// The same change as pacto block plan takes it (--action, --version, --set path=value with null dropping a path).
export const cliOf = (c: BlockChangeBody) => c.values ? `pacto block plan ${c.kind} --values ${c.kind}.yaml` : `pacto block plan ${c.kind}/${c.name}${c.action && c.action !== 'edit' ? ` --action ${c.action}` : ''}${c.version ? ` --version ${c.version}` : ''}${Object.entries(c.edit ?? {}).map(([k, v]) => ` --set ${k}=${v === null ? 'null' : String(v)}`).join('')}`;

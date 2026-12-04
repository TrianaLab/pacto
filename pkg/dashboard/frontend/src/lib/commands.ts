/** Pure command-list builder for the ⌘K palette. No runes — unit-testable. */
import {
  serviceUrl, ownerUrl, graphUrl, ownersUrl, readinessUrl, compareDiffUrl,
  fleetOverviewUrl, fleetServicesUrl, fleetUrl, fleetTeamsUrl, fleetSourcesUrl, fleetDomainsUrl, fleetOfferingsUrl, fleetExternalsUrl, fleetGoldenPathsUrl,
  fleetAttentionUrl, fleetChangesUrl, fleetEntityListUrl, fleetFeedUrl, buildUrl, glossaryUrl,
  deliveryInboxUrl, deliveryEnvironmentsUrl, deliveryAutonomyUrl, deliveryHistoryUrl, deliveryPublishUrl, settingsUrl,
} from './router';
import { ownerKey, ownerKeyLabel, ownerKeyKind, ownerMatchesFilter } from './owners';
import { metricsNavItem } from './nav';

export type CommandKind = 'view' | 'service' | 'owner' | 'action' | 'entity';

export interface Command {
  kind: CommandKind;
  label: string;
  hint?: string;       // right-aligned meta (version, service count)
  href?: string;       // router hash for view/service/owner
  action?: string;     // action id for action commands
  query?: string;      // the text an entity search starts from
  keywords?: string[]; // searchable synonyms; never rendered
  glyph?: string;      // the entity kind whose glyph leads the row
}

export interface CommandGroup {
  label: string;
  items: Command[];
}

// On a Fleet-capable host the palette offers the PRODUCT destinations (never the legacy
// routes), so the command palette can't be a back door to a superseded UI (Part 1); a
// non-Fleet host keeps the legacy destinations, which are its only UI.
//
// The palette AGREES with the primary nav (SPEC 20): the sidebar's destinations come
// first, in sidebar order, and the pages Home hosts follow -- so every page stays one
// keystroke away.
//
// "Readiness" resolves to the contract revision inventory, where the whole assessed
// population lives, never to the Needs-attention readiness category (a triage cut of it).
const HOME = 'Home';
const FLEET_HEAD: Command[] = [
  { kind: 'view', label: 'Home', href: fleetOverviewUrl(), keywords: ['overview', 'my work', 'fleet map'] },
  { kind: 'view', label: 'Build', href: buildUrl(), keywords: ['building block', 'platform'] },
  { kind: 'view', label: 'Offerings', href: fleetOfferingsUrl(), keywords: ['offering', 'platform', 'provider'] },
];
// Where delivery is served, its views are destinations like any other, in the sidebar's place.
const DELIVERY_VIEWS: Command[] = [
  { kind: 'view', label: 'Delivery inbox', hint: 'Delivery', href: deliveryInboxUrl(), keywords: ['delivery', 'held', 'waiting'] },
  { kind: 'view', label: 'Delivery Stages', hint: 'Delivery', href: deliveryEnvironmentsUrl(), keywords: ['delivery', 'promote'] },
  { kind: 'view', label: 'Delivery autonomy', hint: 'Delivery', href: deliveryAutonomyUrl(), keywords: ['delivery', 'level'] },
  { kind: 'view', label: 'Delivery history', hint: 'Delivery', href: deliveryHistoryUrl(), keywords: ['delivery', 'records', 'audit'] },
  { kind: 'view', label: 'Delivery published', hint: 'Delivery', href: deliveryPublishUrl(), keywords: ['delivery', 'versions'] },
];
// Metrics follows Delivery, with or without it; its label and href come from the nav
// item so the sidebar and the palette never disagree.
const METRICS: Command = {
  kind: 'view', label: metricsNavItem().label, href: metricsNavItem().href,
  keywords: ['stats', 'statistics', 'trends', 'outcomes', 'breaking changes caught', 'lead time'],
};
const FLEET_TAIL: Command[] = [
  { kind: 'view', label: 'Data sources', href: fleetSourcesUrl() },
  { kind: 'view', label: 'Services', hint: HOME, href: fleetServicesUrl() },
  { kind: 'view', label: 'Teams', hint: HOME, href: fleetTeamsUrl(), keywords: ['team', 'owners'] },
  { kind: 'view', label: 'Domains', hint: HOME, href: fleetDomainsUrl(), keywords: ['business domain'] },
  { kind: 'view', label: 'Golden paths', hint: 'Offerings', href: fleetGoldenPathsUrl(), keywords: ['template', 'golden path', 'create'] },
  { kind: 'view', label: 'Fleet map, full screen', hint: HOME, href: fleetUrl(), keywords: ['operational graph', 'graph'] },
  { kind: 'view', label: 'External systems', hint: HOME, href: fleetExternalsUrl(), keywords: ['external', 'vendor', 'third party'] },
  { kind: 'view', label: 'Readiness', href: fleetEntityListUrl('revision'), keywords: ['contract revisions', 'assessment'] },
  // The list beside the map on Home; no sidebar item of its own.
  { kind: 'view', label: 'Needs attention', hint: HOME, href: fleetAttentionUrl(), keywords: ['attention', 'problems'] },
  { kind: 'view', label: 'Glossary', href: glossaryUrl(), keywords: ['words', 'terms', 'help'] },
];

// What a person comes to do (amendment 2026-11-25o): each opens the page that starts it.
// "Compare revisions" is the action Check a change performs, so it stays a synonym.
const START: Command[] = [
  { kind: 'action', label: 'Check a change', hint: HOME, href: fleetChangesUrl(), keywords: ['change analysis', 'compare', 'compare revisions', 'diff', 'impact'] },
  { kind: 'action', label: 'Use an offering', hint: 'Offerings', href: fleetOfferingsUrl(), keywords: ['consume', 'request', 'claim an offering'] },
  { kind: 'action', label: 'Create a building block', hint: 'Build', href: buildUrl(), keywords: ['new block', 'offering', 'golden path'] },
];

// Settings sits after Data sources, as in the sidebar: one route, one view (511-S9's settings page).
const SETTINGS: Command = { kind: 'view', label: 'Settings', href: settingsUrl(), keywords: ['installation', 'chart values', 'configuration', 'profile', 'level'] };

const LEGACY_VIEWS: Command[] = [
  { kind: 'view', label: 'Services', href: '#/' },
  { kind: 'view', label: 'Graph', href: graphUrl() },
  { kind: 'view', label: 'Owners', href: ownersUrl() },
  { kind: 'view', label: 'Readiness', href: readinessUrl() },
  { kind: 'view', label: 'Compare', href: compareDiffUrl() },
];

// The approved mockup's palette actions a Fleet host serves (#600 P37a): Home's two
// scopes, the change feed and Agents on this page.
const FLEET_ACTIONS: Command[] = [
  { kind: 'action', label: 'Show my teams on Home', href: fleetOverviewUrl(), keywords: ['my work', 'scope', 'waiting for you'] },
  { kind: 'action', label: 'Show everything on Home', href: `${fleetOverviewUrl()}?showing=all`, keywords: ['fleet', 'scope', 'overview'] },
  { kind: 'action', label: 'Go to the change feed', href: fleetFeedUrl(), keywords: ['feed', 'what changed', 'recent changes'] },
  { kind: 'action', label: 'Agents: what an agent can do here, and connect one', action: 'agents', keywords: ['agent prompt', 'mcp', 'connect an agent'] },
];

const ACTIONS: Command[] = [
  { kind: 'action', label: 'Switch theme', action: 'theme', keywords: ['dark', 'light'] },
  { kind: 'action', label: 'Refresh data', action: 'refresh' },
  { kind: 'action', label: 'Pause or resume live updates', action: 'autoreload', keywords: ['auto-reload', 'live'] },
  { kind: 'action', label: 'Keyboard shortcuts', action: 'help', keywords: ['keys', '?'] },
];

/**
 * Ordered, grouped command list for the palette. Empty query → Views + Actions
 * (a useful default). Non-empty query → every group filtered; empty groups drop.
 */
// The entity rows the palette found itself (Fleet hosts): the reader's own first (scope),
// then the ones they opened lately, then a search across every kind.
export interface PaletteEntities {
  mine?: Command[];
  recents?: Command[];
  found?: Command[];
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function buildCommands(query: string, services: any[], fleet = false, delivery = false, ents: PaletteEntities = {}, blocks = false): CommandGroup[] {
  const q = query.trim().toLowerCase();
  const match = (s: string) => !q || s.toLowerCase().includes(q);
  const groups: CommandGroup[] = [];

  const hit = (c: Command) => match(c.label) || match(c.hint || '') || (c.keywords || []).some(match);

  // On a Fleet host entities are found through the product search, first, so "/" then
  // Enter opens it and typed text is always one Enter away from it.
  if (fleet) {
    groups.push({ label: 'Search', items: [q
      ? { kind: 'action', label: `Search entities for "${query.trim()}"`, action: 'search', query: query.trim() }
      : { kind: 'action', label: 'Search services, revisions and targets', action: 'search', query: '' }] });
  }

  if (fleet) {
    if (ents.mine?.length) groups.push({ label: 'Yours', items: ents.mine });
    const recents = (ents.recents ?? []).filter(hit);
    if (recents.length) groups.push({ label: 'Recent', items: recents });
    if (ents.found?.length) groups.push({ label: 'Found', items: ents.found });
  }

  const views = (fleet ? [...FLEET_HEAD, ...(delivery ? DELIVERY_VIEWS : []), METRICS, FLEET_TAIL[0], SETTINGS, ...FLEET_TAIL.slice(1)] : LEGACY_VIEWS).filter(hit);
  if (views.length) groups.push({ label: 'Views', items: views });

  // The legacy service/owner search links to legacy detail routes, which are superseded
  // on a Fleet host (the visible EntitySearch / '/' discovers entities through the
  // product API there). Offer it only on a non-Fleet host, so the palette never links to
  // a superseded service/owner screen.
  if (q && !fleet) {
    const svc: Command[] = (services || [])
      .filter((s) => s.name.toLowerCase().includes(q) || ownerMatchesFilter(s.owner, q))
      .slice(0, 6)
      .map((s) => ({ kind: 'service', label: s.name, hint: s.version || '', href: serviceUrl(s.name) }));
    if (svc.length) groups.push({ label: 'Services', items: svc });

    // Matched on the owner's NAME and shown by it: the `team:`/`dri:` namespace is
    // how the link is addressed, not something a reader types or reads. It still
    // decides identity, so two owners of one name are two entries — told apart by
    // the hint rather than merged into whichever came first.
    const seen = new Set<string>();
    const owners: Command[] = [];
    for (const s of services || []) {
      const key = ownerKey(s.owner);
      if (!key || seen.has(key)) continue;
      const label = ownerKeyLabel(key);
      if (!label.toLowerCase().includes(q)) continue;
      seen.add(key);
      owners.push({ kind: 'owner', label, hint: ownerKeyKind(key), href: ownerUrl(key) });
      if (owners.length >= 4) break;
    }
    if (owners.length) groups.push({ label: 'Owners', items: owners });
  }

  const start = fleet ? START.filter(hit) : [];
  if (start.length) groups.push({ label: 'Start', items: start });

  const actions = [...(fleet ? FLEET_ACTIONS : []), ...ACTIONS].filter(hit);
  if (actions.length) groups.push({ label: 'Actions', items: actions });

  return groups;
}

/** Flatten groups to a single ordered list for keyboard index selection. */
export function flattenCommands(groups: CommandGroup[]): Command[] {
  return groups.flatMap((g) => g.items);
}

/**
 * versionQuery splits a contract-version search ("payments-api@3", "payments-api@1.3.9")
 * into the service name and the version prefix; a plain search has no version.
 */
export function versionQuery(q: string): { text: string; version: string } {
  const m = /^([^@\s]+)@(\S*)$/.exec(q.trim());
  return m ? { text: m[1], version: m[2] } : { text: q.trim(), version: '' };
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
type Ref = { kind: string; key: string; label?: string; name?: string; version?: string; href?: string };

/**
 * entityCommands turns entity refs into palette rows, at most perKind of each kind, keeping
 * only the revisions whose version starts with a version search's prefix. An external system the reader may
 * claim gains a "Claim <name>" row (its page opens the claim).
 */
export function entityCommands(refs: Ref[], href: (r: Ref) => string, version = '', limit = 12, perKind = 3): Command[] {
  const out: Command[] = [];
  const seen = new Map<string, number>();
  for (const r of refs) {
    if (version && (r.kind !== 'revision' || !(r.version ?? '').startsWith(version))) continue;
    // A few of each kind, so one kind's many matches never hide another's.
    const n = seen.get(r.kind) ?? 0;
    if (!version && n >= perKind) continue;
    seen.set(r.kind, n + 1);
    const label = r.label || r.name || r.key;
    out.push({ kind: 'entity', label: r.kind === 'revision' && r.version && !label.includes(r.version) ? `${label} ${r.version}` : label, hint: r.kind, href: href(r), glyph: r.kind });
    if (r.kind === 'external') out.push({ kind: 'action', label: `Claim ${label}`, hint: 'External system', href: `${href(r)}?declare=1` });
    if (out.length >= limit) break;
  }
  return out;
}

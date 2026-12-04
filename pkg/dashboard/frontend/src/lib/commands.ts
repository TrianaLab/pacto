/** Pure command-list builder for the ⌘K palette. No runes — unit-testable. */
import {
  serviceUrl, ownerUrl, graphUrl, ownersUrl, readinessUrl, compareDiffUrl,
  fleetOverviewUrl, fleetServicesUrl, fleetUrl, fleetOwnersUrl, fleetSourcesUrl, fleetDomainsUrl, fleetOfferingsUrl, fleetExternalsUrl, fleetGoldenPathsUrl,
  fleetAttentionUrl, fleetChangesUrl, fleetEntityListUrl,
  deliveryInboxUrl, deliveryEnvironmentsUrl, deliveryAutonomyUrl, deliveryHistoryUrl, deliveryPublishUrl, settingsUrl,
} from './router';
import { ownerKey, ownerKeyLabel, ownerKeyKind, ownerMatchesFilter } from './owners';
import { metricsNavItem } from './nav';

export type CommandKind = 'view' | 'service' | 'owner' | 'action';

export interface Command {
  kind: CommandKind;
  label: string;
  hint?: string;       // right-aligned meta (version, service count)
  href?: string;       // router hash for view/service/owner
  action?: string;     // action id for action commands
  query?: string;      // the text an entity search starts from
  keywords?: string[]; // searchable synonyms; never rendered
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
// first, in sidebar order with their group as the hint, and the workspaces the sidebar
// does not carry follow -- so every workspace stays one keystroke away.
//
// "Readiness" resolves to the contract revision inventory, where the whole assessed
// population lives. It used to resolve to the Needs-attention readiness category, which
// is a triage cut of that population and structurally cannot contain a passing revision:
// a user typing "readiness" was shown the failures and told that was readiness.
const ORG = 'Organization';
const CHANGE = 'Change and delivery';
const SYSTEM = 'System';
const FLEET_HEAD: Command[] = [
  { kind: 'view', label: 'Overview', href: fleetOverviewUrl() },
  { kind: 'view', label: 'Services', hint: ORG, href: fleetServicesUrl() },
  { kind: 'view', label: 'Owners', hint: ORG, href: fleetOwnersUrl() },
  { kind: 'view', label: 'Domains', hint: ORG, href: fleetDomainsUrl(), keywords: ['business domain'] },
  { kind: 'view', label: 'Offerings', hint: ORG, href: fleetOfferingsUrl(), keywords: ['offering', 'platform', 'provider'] },
  { kind: 'view', label: 'Golden paths', hint: ORG, href: fleetGoldenPathsUrl(), keywords: ['template', 'golden path', 'create'] },
  // "Compare revisions" is the ACTION this workspace performs, not a second place to go:
  // as its own row it listed the identical href twice, which is the same "two buttons,
  // one screen" confusion the entity pages had. It stays fully searchable as a synonym.
  { kind: 'view', label: 'Change analysis', hint: CHANGE, href: fleetChangesUrl(), keywords: ['compare', 'compare revisions', 'diff'] },
];
// Where delivery is served, its five views are destinations like any other, in the
// sidebar's Change and delivery group.
const DELIVERY_VIEWS: Command[] = [
  { kind: 'view', label: 'Delivery inbox', hint: CHANGE, href: deliveryInboxUrl(), keywords: ['delivery', 'held', 'waiting'] },
  { kind: 'view', label: 'Delivery Stages', hint: CHANGE, href: deliveryEnvironmentsUrl(), keywords: ['delivery', 'promote'] },
  { kind: 'view', label: 'Delivery autonomy', hint: CHANGE, href: deliveryAutonomyUrl(), keywords: ['delivery', 'level'] },
  { kind: 'view', label: 'Delivery history', hint: CHANGE, href: deliveryHistoryUrl(), keywords: ['delivery', 'records', 'audit'] },
  { kind: 'view', label: 'Delivery published', hint: CHANGE, href: deliveryPublishUrl(), keywords: ['delivery', 'versions'] },
];
// Metrics closes the Change and delivery group, with or without delivery; its label and
// href come from the nav item so the sidebar and the palette never disagree.
const METRICS: Command = {
  kind: 'view', label: metricsNavItem().label, hint: CHANGE, href: metricsNavItem().href,
  keywords: ['stats', 'statistics', 'trends', 'outcomes', 'breaking changes caught', 'lead time'],
};
const FLEET_TAIL: Command[] = [
  { kind: 'view', label: 'Operational graph', hint: SYSTEM, href: fleetUrl() },
  { kind: 'view', label: 'Data sources', hint: SYSTEM, href: fleetSourcesUrl() },
  // No sidebar item of its own (Services hosts it), so it follows the sidebar's destinations.
  { kind: 'view', label: 'External systems', hint: ORG, href: fleetExternalsUrl(), keywords: ['external', 'vendor', 'third party'] },
  { kind: 'view', label: 'Readiness', href: fleetEntityListUrl('revision'), keywords: ['contract revisions', 'assessment'] },
  // The list beside the Overview's map; no sidebar item of its own.
  { kind: 'view', label: 'Needs attention (Overview)', href: fleetAttentionUrl(), keywords: ['attention', 'problems'] },
];

// Settings has no sidebar item: the palette reaches it where the host serves the block routes.
const SETTINGS: Command = { kind: 'view', label: 'Settings', hint: SYSTEM, href: settingsUrl(), keywords: ['installation', 'chart values', 'configuration', 'profile', 'level'] };

const LEGACY_VIEWS: Command[] = [
  { kind: 'view', label: 'Services', href: '#/' },
  { kind: 'view', label: 'Graph', href: graphUrl() },
  { kind: 'view', label: 'Owners', href: ownersUrl() },
  { kind: 'view', label: 'Readiness', href: readinessUrl() },
  { kind: 'view', label: 'Compare', href: compareDiffUrl() },
];

const ACTIONS: Command[] = [
  { kind: 'action', label: 'Toggle theme', action: 'theme' },
  { kind: 'action', label: 'Refresh data', action: 'refresh' },
  { kind: 'action', label: 'Toggle auto-reload', action: 'autoreload' },
];

/**
 * Ordered, grouped command list for the palette. Empty query → Views + Actions
 * (a useful default). Non-empty query → every group filtered; empty groups drop.
 */
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function buildCommands(query: string, services: any[], fleet = false, delivery = false, blocks = false): CommandGroup[] {
  const q = query.trim().toLowerCase();
  const match = (s: string) => !q || s.toLowerCase().includes(q);
  const groups: CommandGroup[] = [];

  const views = (fleet ? [...FLEET_HEAD, ...(delivery ? DELIVERY_VIEWS : []), METRICS, ...FLEET_TAIL, ...(blocks ? [SETTINGS] : [])] : LEGACY_VIEWS)
    .filter((v) => match(v.label) || match(v.hint || '') || (v.keywords || []).some(match));
  if (views.length) groups.push({ label: 'Views', items: views });

  // On a Fleet host entities are found through the product search, so typed text is
  // always one Enter away from it rather than a dead "No results".
  if (q && fleet) {
    groups.push({ label: 'Search', items: [{ kind: 'action', label: `Search entities for "${query.trim()}"`, action: 'search', query: query.trim() }] });
  }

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

  const actions = ACTIONS.filter((a) => match(a.label));
  if (actions.length) groups.push({ label: 'Actions', items: actions });

  return groups;
}

/** Flatten groups to a single ordered list for keyboard index selection. */
export function flattenCommands(groups: CommandGroup[]): Command[] {
  return groups.flatMap((g) => g.items);
}
